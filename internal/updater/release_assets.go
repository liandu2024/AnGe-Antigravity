package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	releaseMetaTimeout = 6 * time.Second
	releaseMetaTTL     = 10 * time.Minute
	maxAPKSizeBytes    = 256 * 1024 * 1024 // 256 MiB safety cap
)

// ReleaseAssetInfo describes release-level metadata and Android APK download coordinates for a tag.
type ReleaseAssetInfo struct {
	Tag               string
	PublishedAt       string // YYYY-MM-DD when available
	AndroidAPKName    string
	AndroidAPKURL     string
	AndroidAPKSize    int64
	AndroidAPKSHA256  string
	AndroidAPKMirrors []string
}

type releaseMetaCacheEntry struct {
	info      *ReleaseAssetInfo
	fetchedAt time.Time
}

var (
	releaseMetaMu    sync.Mutex
	releaseMetaCache = make(map[string]releaseMetaCacheEntry)
)

// FetchReleaseAssetInfo fetches release date and Android APK asset metadata for a specific tag.
// Results are cached in memory for 10 minutes unless force is true.
func FetchReleaseAssetInfo(ctx context.Context, tag string, force bool, opts Options) (*ReleaseAssetInfo, error) {
	o := opts.withDefaults()
	normTag, err := EnsureTag(tag)
	if err != nil {
		return nil, err
	}

	cacheKey := o.APIBaseURL + "|" + o.Repo + "|" + normTag
	if !force {
		releaseMetaMu.Lock()
		if ent, ok := releaseMetaCache[cacheKey]; ok && time.Since(ent.fetchedAt) < releaseMetaTTL && ent.info != nil {
			cp := *ent.info
			cp.AndroidAPKMirrors = append([]string(nil), ent.info.AndroidAPKMirrors...)
			releaseMetaMu.Unlock()
			return &cp, nil
		}
		releaseMetaMu.Unlock()
	}

	info, fetchErr := fetchReleaseAssetInfoFromAPI(ctx, o, normTag)
	if fetchErr != nil || info == nil {
		// Fallback to deterministic asset URL so Android updates still work even when GitHub API is rate-limited.
		fallbackName := fmt.Sprintf("AnGe-Gravity-%s-android.apk", normTag)
		fallbackURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", o.GitHubBaseURL, o.Repo, url.PathEscape(normTag), url.PathEscape(fallbackName))
		info = &ReleaseAssetInfo{
			Tag:               normTag,
			AndroidAPKName:    fallbackName,
			AndroidAPKURL:     fallbackURL,
			AndroidAPKMirrors: buildMirrorOnlyURLs(fallbackURL, o.MirrorPrefixes),
		}
		return info, fetchErr
	}

	// Best-effort checksum lookup if the GitHub API asset did not include an inline SHA-256 digest.
	if info.AndroidAPKName != "" && info.AndroidAPKSHA256 == "" {
		sumCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		if sums, ok, _ := FetchChecksums(sumCtx, normTag, o); ok && len(sums) > 0 {
			if digest, exists := sums[info.AndroidAPKName]; exists {
				info.AndroidAPKSHA256 = digest
			}
		}
		cancel()
	}

	releaseMetaMu.Lock()
	cp := *info
	cp.AndroidAPKMirrors = append([]string(nil), info.AndroidAPKMirrors...)
	releaseMetaCache[cacheKey] = releaseMetaCacheEntry{
		info:      &cp,
		fetchedAt: time.Now(),
	}
	releaseMetaMu.Unlock()

	return info, nil
}

func buildMirrorOnlyURLs(officialURL string, prefixes []string) []string {
	if strings.TrimSpace(officialURL) == "" {
		return nil
	}
	out := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p+officialURL)
		}
	}
	return out
}

func fetchReleaseAssetInfoFromAPI(ctx context.Context, o Options, normTag string) (*ReleaseAssetInfo, error) {
	apiURL := fmt.Sprintf("%s/repos/%s/releases/tags/%s", o.APIBaseURL, o.Repo, url.PathEscape(normTag))
	reqCtx, cancel := context.WithTimeout(ctx, releaseMetaTimeout)
	defer cancel()

	client := o.newHTTPClient(apiURL, releaseMetaTimeout)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName     string `json:"tag_name"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Digest             string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}

	info := &ReleaseAssetInfo{
		Tag: normTag,
	}
	if len(payload.PublishedAt) >= 10 {
		info.PublishedAt = payload.PublishedAt[:10]
	}

	bestScore := -1
	for _, a := range payload.Assets {
		name := filepath.Base(strings.TrimSpace(a.Name))
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".apk") || strings.TrimSpace(a.BrowserDownloadURL) == "" {
			continue
		}
		score := 1
		if strings.HasPrefix(lower, "ange-gravity-") {
			score = 3
		} else if strings.HasPrefix(lower, "multigravity-") {
			score = 2
		}
		if strings.Contains(lower, "debug") || strings.Contains(lower, "unsigned") {
			score = 0
		}
		if score > bestScore {
			bestScore = score
			info.AndroidAPKName = name
			info.AndroidAPKURL = strings.TrimSpace(a.BrowserDownloadURL)
			info.AndroidAPKSize = a.Size
			info.AndroidAPKSHA256 = parseGitHubAssetSHA256(a.Digest)
			info.AndroidAPKMirrors = buildMirrorOnlyURLs(info.AndroidAPKURL, o.MirrorPrefixes)
		}
	}

	return info, nil
}

func parseGitHubAssetSHA256(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(s), "sha256:") {
		s = strings.TrimSpace(s[7:])
	}
	s = strings.ToLower(s)
	if sha256HexRe.MatchString(s) {
		return s
	}
	return ""
}

// OpenAndroidAPKStream opens the best reachable release APK stream for a tag,
// preferring official GitHub (via TUN / local proxy / direct) and failing over fast to mirrors.
func OpenAndroidAPKStream(ctx context.Context, tag string, opts Options) (io.ReadCloser, *ReleaseAssetInfo, int64, error) {
	o := opts.withDefaults()
	info, _ := FetchReleaseAssetInfo(ctx, tag, false, o)
	if info == nil || strings.TrimSpace(info.AndroidAPKURL) == "" {
		return nil, nil, 0, fmt.Errorf("no Android APK asset available for %s", tag)
	}

	// Build ordered candidate URLs: official GitHub first, then mirrors, then fallback asset name.
	candidates := make([]string, 0, len(info.AndroidAPKMirrors)+3)
	candidates = append(candidates, info.AndroidAPKURL)
	candidates = append(candidates, info.AndroidAPKMirrors...)
	altName := fmt.Sprintf("Multigravity-%s.apk", info.Tag)
	if !strings.EqualFold(info.AndroidAPKName, altName) {
		altURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", o.GitHubBaseURL, o.Repo, url.PathEscape(info.Tag), url.PathEscape(altName))
		candidates = append(candidates, altURL)
		candidates = append(candidates, buildMirrorOnlyURLs(altURL, o.MirrorPrefixes)...)
	}

	var lastErr error
	for _, rawURL := range candidates {
		if ctx.Err() != nil {
			return nil, nil, 0, ctx.Err()
		}
		client := o.newHTTPClient(rawURL, 5*time.Minute)
		if tr, ok := client.Transport.(*http.Transport); ok && tr != nil {
			tr.ResponseHeaderTimeout = 8 * time.Second
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
			continue
		}
		if resp.ContentLength > maxAPKSizeBytes {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("APK exceeds safety size limit (%d bytes)", resp.ContentLength)
			continue
		}
		return resp.Body, info, resp.ContentLength, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("no download sources succeeded")
	}
	return nil, info, 0, wrapNetworkError(lastErr)
}
