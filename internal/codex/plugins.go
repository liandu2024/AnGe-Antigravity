package codex

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// PluginMarketplaceSummary summarizes a plugin marketplace returned by Codex app-server.
type PluginMarketplaceSummary struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Path        string `json:"path,omitempty"`
	PluginCount int    `json:"pluginCount"`
}

// PluginMarketplaceItem represents an available or installed Codex plugin surfaced in the Plugins view.
type PluginMarketplaceItem struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	DisplayName           string   `json:"displayName"`
	ShortDescription      string   `json:"shortDescription,omitempty"`
	LongDescription       string   `json:"longDescription,omitempty"`
	Category              string   `json:"category,omitempty"`
	DeveloperName         string   `json:"developerName,omitempty"`
	Capabilities          []string `json:"capabilities,omitempty"`
	DefaultPrompt         []string `json:"defaultPrompt,omitempty"`
	LogoURL               string   `json:"logoUrl,omitempty"`
	Marketplace           string   `json:"marketplace,omitempty"`
	MarketplaceDisplay    string   `json:"marketplaceDisplayName,omitempty"`
	MarketplacePath       string   `json:"marketplacePath,omitempty"`
	RemoteMarketplaceName string   `json:"remoteMarketplaceName,omitempty"`
	Installed             bool     `json:"installed"`
	Enabled               bool     `json:"enabled"`
	Featured              bool     `json:"featured"`
	InstallPolicy         string   `json:"installPolicy,omitempty"`
	Availability          string   `json:"availability,omitempty"`
	Version               string   `json:"version,omitempty"`
}

// SkillManageItem represents a Codex skill (enabled or disabled) surfaced in the Plugins > Skills tab.
type SkillManageItem struct {
	Name          string `json:"name"`
	DisplayName   string `json:"displayName"`
	Description   string `json:"description,omitempty"`
	Path          string `json:"path"`
	Scope         string `json:"scope,omitempty"`
	PluginID      string `json:"pluginId,omitempty"`
	DefaultPrompt string `json:"defaultPrompt,omitempty"`
	Enabled       bool   `json:"enabled"`
}

// CodexAppSummary represents a connected or discoverable ChatGPT App surfaced via `app/list`.
type CodexAppSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Developer   string `json:"developer,omitempty"`
	Installed   bool   `json:"installed"`
	InstallURL  string `json:"installUrl,omitempty"`
}

// CodexPluginsHubResponse aggregates Codex native plugins, skills, MCP servers, and apps.
type CodexPluginsHubResponse struct {
	Connected    bool                       `json:"connected"`
	Cwd          string                     `json:"cwd,omitempty"`
	Marketplaces []PluginMarketplaceSummary `json:"marketplaces"`
	Plugins      []PluginMarketplaceItem    `json:"plugins"`
	Skills       []SkillManageItem          `json:"skills"`
	MCPServers   []CatalogMCPServer         `json:"mcpServers"`
	Apps         []CodexAppSummary          `json:"apps"`
	UpdatedAtMs  int64                      `json:"updatedAtMs"`
}

// PluginInstallRequest requests installing a plugin via `plugin/install`.
type PluginInstallRequest struct {
	PluginName            string `json:"pluginName"`
	MarketplacePath       string `json:"marketplacePath,omitempty"`
	RemoteMarketplaceName string `json:"remoteMarketplaceName,omitempty"`
}

// PluginUninstallRequest requests uninstalling a plugin via `plugin/uninstall`.
type PluginUninstallRequest struct {
	PluginID string `json:"pluginId"`
}

// PluginToggleRequest toggles a plugin, skill, or MCP server enabled state.
type PluginToggleRequest struct {
	Kind    string `json:"kind"` // "plugin" | "skill" | "mcp"
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Path    string `json:"path,omitempty"`
	Enabled bool   `json:"enabled"`
}

func sanitizeRemoteLogoURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	return u.String()
}

var (
	pluginsHubCacheMu sync.Mutex
	pluginsHubCache   = make(map[string]pluginsHubCacheEntry)
)

type pluginsHubCacheEntry struct {
	resp      *CodexPluginsHubResponse
	fetchedAt time.Time
}

const pluginsHubCacheTTL = 30 * time.Second

func invalidatePluginsHubCache() {
	pluginsHubCacheMu.Lock()
	pluginsHubCache = make(map[string]pluginsHubCacheEntry)
	pluginsHubCacheMu.Unlock()
}

// GetPluginsHub fetches Codex marketplace plugins (`plugin/list`), skills (`skills/list`),
// MCP servers (`mcpServerStatus/list`), and apps (`app/list`) concurrently with bounded per-RPC timeouts,
// falling back gracefully to `~/.codex`.
func (s *Service) GetPluginsHub(ctx context.Context, cwd string, forceRefetch bool) (*CodexPluginsHubResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cleanCwd := strings.TrimSpace(cwd)
	if IsNoProjectCwd(cleanCwd) {
		cleanCwd = ""
	}
	cacheKey := s.codexHome() + "|" + cleanCwd
	if !forceRefetch {
		pluginsHubCacheMu.Lock()
		if ent, ok := pluginsHubCache[cacheKey]; ok && ent.resp != nil && time.Since(ent.fetchedAt) < pluginsHubCacheTTL {
			cp := *ent.resp
			pluginsHubCacheMu.Unlock()
			return &cp, nil
		}
		pluginsHubCacheMu.Unlock()
	}

	out := &CodexPluginsHubResponse{
		Cwd:          cleanCwd,
		Marketplaces: []PluginMarketplaceSummary{},
		Plugins:      []PluginMarketplaceItem{},
		Skills:       []SkillManageItem{},
		MCPServers:   []CatalogMCPServer{},
		Apps:         []CodexAppSummary{},
		UpdatedAtMs:  time.Now().UnixMilli(),
	}

	seenPlugin := make(map[string]int)
	seenSkill := make(map[string]bool)
	seenMCP := make(map[string]bool)
	seenApp := make(map[string]bool)

	if conn, err := s.activeConn(); err == nil && conn != nil {
		out.Connected = true

		type pluginListPayload struct {
			FeaturedPluginIDs []string `json:"featuredPluginIds"`
			Marketplaces      []struct {
				Name      string `json:"name"`
				Path      string `json:"path"`
				Interface *struct {
					DisplayName string `json:"displayName"`
				} `json:"interface"`
				Plugins []struct {
					ID            string `json:"id"`
					Name          string `json:"name"`
					Installed     bool   `json:"installed"`
					Enabled       bool   `json:"enabled"`
					InstallPolicy string `json:"installPolicy"`
					Availability  string `json:"availability"`
					Version       string `json:"version"`
					LocalVersion  string `json:"localVersion"`
					Interface     *struct {
						DisplayName      string   `json:"displayName"`
						ShortDescription string   `json:"shortDescription"`
						LongDescription  string   `json:"longDescription"`
						Category         string   `json:"category"`
						DeveloperName    string   `json:"developerName"`
						Capabilities     []string `json:"capabilities"`
						DefaultPrompt    []string `json:"defaultPrompt"`
						LogoURL          string   `json:"logoUrl"`
						ComposerIconURL  string   `json:"composerIconUrl"`
					} `json:"interface"`
				} `json:"plugins"`
			} `json:"marketplaces"`
		}
		type pluginInstalledPayload struct {
			Marketplaces []struct {
				Name    string `json:"name"`
				Path    string `json:"path"`
				Plugins []struct {
					ID        string `json:"id"`
					Name      string `json:"name"`
					Installed bool   `json:"installed"`
					Enabled   bool   `json:"enabled"`
					Interface *struct {
						DisplayName      string   `json:"displayName"`
						ShortDescription string   `json:"shortDescription"`
						LongDescription  string   `json:"longDescription"`
						Category         string   `json:"category"`
						DeveloperName    string   `json:"developerName"`
						Capabilities     []string `json:"capabilities"`
						DefaultPrompt    []string `json:"defaultPrompt"`
						LogoURL          string   `json:"logoUrl"`
					} `json:"interface"`
				} `json:"plugins"`
			} `json:"marketplaces"`
		}
		type skillsListPayload struct {
			Data []struct {
				Cwd    string `json:"cwd"`
				Skills []struct {
					Name             string `json:"name"`
					Description      string `json:"description"`
					ShortDescription string `json:"shortDescription"`
					Path             string `json:"path"`
					Scope            string `json:"scope"`
					Enabled          bool   `json:"enabled"`
					PluginID         string `json:"pluginId"`
					Interface        *struct {
						DisplayName      string `json:"displayName"`
						ShortDescription string `json:"shortDescription"`
						DefaultPrompt    string `json:"defaultPrompt"`
					} `json:"interface"`
				} `json:"skills"`
			} `json:"data"`
		}
		type mcpListPayload struct {
			Data []struct {
				Name          string                     `json:"name"`
				RuntimeStatus string                     `json:"runtimeStatus"`
				AuthStatus    string                     `json:"authStatus"`
				PluginID      string                     `json:"pluginId"`
				HTTPOrigin    string                     `json:"httpOrigin"`
				HTTPURL       string                     `json:"httpUrl"`
				Tools         map[string]json.RawMessage `json:"tools"`
			} `json:"data"`
		}
		type appsListPayload struct {
			Data []struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Description string `json:"description"`
				InstallURL  string `json:"installUrl"`
				IsEnabled   bool   `json:"isEnabled"`
				Branding    *struct {
					Category  string `json:"category"`
					Developer string `json:"developer"`
				} `json:"branding"`
			} `json:"data"`
		}

		var (
			listRes      pluginListPayload
			gotList      bool
			installedRes pluginInstalledPayload
			gotInstalled bool
			skillsRes    skillsListPayload
			gotSkills    bool
			mcpRes       mcpListPayload
			gotMCP       bool
			appsRes      appsListPayload
			gotApps      bool
			wg           sync.WaitGroup
		)

		wg.Add(5)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
			defer cancel()
			p := map[string]any{}
			if cleanCwd != "" {
				p["cwds"] = []string{cleanCwd}
			}
			if forceRefetch {
				p["forceRefetch"] = true
			}
			if conn.Call(c, "plugin/list", p, &listRes) == nil {
				gotList = true
			}
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			defer cancel()
			if conn.Call(c, "plugin/installed", map[string]any{}, &installedRes) == nil {
				gotInstalled = true
			}
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			defer cancel()
			p := map[string]any{}
			if cleanCwd != "" {
				p["cwds"] = []string{cleanCwd}
			}
			if forceRefetch {
				p["forceReload"] = true
			}
			if conn.Call(c, "skills/list", p, &skillsRes) == nil {
				gotSkills = true
			}
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			defer cancel()
			if conn.Call(c, "mcpServerStatus/list", map[string]any{"limit": 100}, &mcpRes) == nil {
				gotMCP = true
			}
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			defer cancel()
			if conn.Call(c, "app/list", map[string]any{"limit": 100}, &appsRes) == nil {
				gotApps = true
			}
		}()
		wg.Wait()

		featuredSet := make(map[string]bool)
		if gotList {
			for _, fid := range listRes.FeaturedPluginIDs {
				if clean := strings.ToLower(strings.TrimSpace(fid)); clean != "" {
					featuredSet[clean] = true
				}
			}
			for _, mp := range listRes.Marketplaces {
				mpName := strings.TrimSpace(mp.Name)
				mpPath := strings.TrimSpace(mp.Path)
				mpDisp := mpName
				if mp.Interface != nil && strings.TrimSpace(mp.Interface.DisplayName) != "" {
					mpDisp = strings.TrimSpace(mp.Interface.DisplayName)
				}
				if mpName != "" || mpPath != "" {
					out.Marketplaces = append(out.Marketplaces, PluginMarketplaceSummary{
						Name:        mpName,
						DisplayName: mpDisp,
						Path:        mpPath,
						PluginCount: len(mp.Plugins),
					})
				}
				for _, pl := range mp.Plugins {
					id := strings.TrimSpace(firstNonEmptyStr(pl.ID, pl.Name))
					if id == "" {
						continue
					}
					key := strings.ToLower(id)
					if _, exists := seenPlugin[key]; exists {
						continue
					}
					name := strings.TrimSpace(firstNonEmptyStr(pl.Name, id))
					disp := name
					shortDesc := ""
					longDesc := ""
					category := ""
					devName := ""
					var caps []string
					var defPrompts []string
					logoURL := ""
					if pl.Interface != nil {
						if d := strings.TrimSpace(pl.Interface.DisplayName); d != "" {
							disp = d
						}
						shortDesc = strings.TrimSpace(pl.Interface.ShortDescription)
						longDesc = strings.TrimSpace(pl.Interface.LongDescription)
						category = strings.TrimSpace(pl.Interface.Category)
						devName = strings.TrimSpace(pl.Interface.DeveloperName)
						if len(pl.Interface.Capabilities) > 0 {
							caps = append([]string(nil), pl.Interface.Capabilities...)
						}
						if len(pl.Interface.DefaultPrompt) > 0 {
							defPrompts = append([]string(nil), pl.Interface.DefaultPrompt...)
						}
						logoURL = sanitizeRemoteLogoURL(firstNonEmptyStr(pl.Interface.LogoURL, pl.Interface.ComposerIconURL))
					}
					remoteMp := ""
					if mpPath == "" && mpName != "" {
						remoteMp = mpName
					}
					item := PluginMarketplaceItem{
						ID:                    id,
						Name:                  name,
						DisplayName:           disp,
						ShortDescription:      shortDesc,
						LongDescription:       longDesc,
						Category:              category,
						DeveloperName:         devName,
						Capabilities:          caps,
						DefaultPrompt:         defPrompts,
						LogoURL:               logoURL,
						Marketplace:           mpName,
						MarketplaceDisplay:    mpDisp,
						MarketplacePath:       mpPath,
						RemoteMarketplaceName: remoteMp,
						Installed:             pl.Installed,
						Enabled:               pl.Enabled,
						Featured:              featuredSet[key] || featuredSet[strings.ToLower(name)],
						InstallPolicy:         strings.TrimSpace(pl.InstallPolicy),
						Availability:          strings.TrimSpace(pl.Availability),
						Version:               strings.TrimSpace(firstNonEmptyStr(pl.LocalVersion, pl.Version)),
					}
					seenPlugin[key] = len(out.Plugins)
					out.Plugins = append(out.Plugins, item)
				}
			}
		}

		if gotInstalled {
			for _, mp := range installedRes.Marketplaces {
				for _, pl := range mp.Plugins {
					id := strings.TrimSpace(firstNonEmptyStr(pl.ID, pl.Name))
					if id == "" {
						continue
					}
					key := strings.ToLower(id)
					if idx, exists := seenPlugin[key]; exists {
						if pl.Installed {
							out.Plugins[idx].Installed = true
							out.Plugins[idx].Enabled = pl.Enabled
						}
						continue
					}
					name := strings.TrimSpace(firstNonEmptyStr(pl.Name, id))
					disp := name
					shortDesc := ""
					longDesc := ""
					category := ""
					devName := ""
					var caps []string
					var defPrompts []string
					logoURL := ""
					if pl.Interface != nil {
						if d := strings.TrimSpace(pl.Interface.DisplayName); d != "" {
							disp = d
						}
						shortDesc = strings.TrimSpace(pl.Interface.ShortDescription)
						longDesc = strings.TrimSpace(pl.Interface.LongDescription)
						category = strings.TrimSpace(pl.Interface.Category)
						devName = strings.TrimSpace(pl.Interface.DeveloperName)
						if len(pl.Interface.Capabilities) > 0 {
							caps = append([]string(nil), pl.Interface.Capabilities...)
						}
						if len(pl.Interface.DefaultPrompt) > 0 {
							defPrompts = append([]string(nil), pl.Interface.DefaultPrompt...)
						}
						logoURL = sanitizeRemoteLogoURL(pl.Interface.LogoURL)
					}
					seenPlugin[key] = len(out.Plugins)
					out.Plugins = append(out.Plugins, PluginMarketplaceItem{
						ID:               id,
						Name:             name,
						DisplayName:      disp,
						ShortDescription: shortDesc,
						LongDescription:  longDesc,
						Category:         category,
						DeveloperName:    devName,
						Capabilities:     caps,
						DefaultPrompt:    defPrompts,
						LogoURL:          logoURL,
						Marketplace:      strings.TrimSpace(mp.Name),
						MarketplacePath:  strings.TrimSpace(mp.Path),
						Installed:        pl.Installed,
						Enabled:          pl.Enabled,
					})
				}
			}
		}

		if gotSkills {
			for _, entry := range skillsRes.Data {
				for _, sk := range entry.Skills {
					name := strings.TrimSpace(sk.Name)
					skPath := strings.TrimSpace(sk.Path)
					if name == "" {
						continue
					}
					key := strings.ToLower(name) + "|" + skPath
					if seenSkill[key] {
						continue
					}
					seenSkill[key] = true
					disp := name
					desc := strings.TrimSpace(firstNonEmptyStr(sk.ShortDescription, sk.Description))
					defPrompt := ""
					if sk.Interface != nil {
						if d := strings.TrimSpace(sk.Interface.DisplayName); d != "" {
							disp = d
						}
						if sd := strings.TrimSpace(sk.Interface.ShortDescription); sd != "" {
							desc = sd
						}
						defPrompt = strings.TrimSpace(sk.Interface.DefaultPrompt)
					}
					out.Skills = append(out.Skills, SkillManageItem{
						Name:          name,
						DisplayName:   disp,
						Description:   desc,
						Path:          skPath,
						Scope:         strings.TrimSpace(sk.Scope),
						PluginID:      strings.TrimSpace(sk.PluginID),
						DefaultPrompt: defPrompt,
						Enabled:       sk.Enabled,
					})
				}
			}
		}

		if gotMCP {
			for _, srv := range mcpRes.Data {
				name := strings.TrimSpace(srv.Name)
				if name == "" {
					continue
				}
				key := strings.ToLower(name)
				if seenMCP[key] {
					continue
				}
				seenMCP[key] = true
				transport := "stdio"
				if strings.TrimSpace(srv.HTTPOrigin) != "" || strings.TrimSpace(srv.HTTPURL) != "" {
					transport = "http"
				}
				status := strings.TrimSpace(srv.RuntimeStatus)
				out.MCPServers = append(out.MCPServers, CatalogMCPServer{
					Name:       name,
					Status:     status,
					AuthStatus: strings.TrimSpace(srv.AuthStatus),
					Transport:  transport,
					ToolCount:  len(srv.Tools),
					PluginID:   strings.TrimSpace(srv.PluginID),
					Enabled:    !strings.EqualFold(status, "disabled"),
				})
			}
		}

		if gotApps {
			for _, ap := range appsRes.Data {
				id := strings.TrimSpace(ap.ID)
				name := strings.TrimSpace(firstNonEmptyStr(ap.Name, id))
				if name == "" {
					continue
				}
				key := strings.ToLower(firstNonEmptyStr(id, name))
				if seenApp[key] {
					continue
				}
				seenApp[key] = true
				cat := ""
				dev := ""
				if ap.Branding != nil {
					cat = strings.TrimSpace(ap.Branding.Category)
					dev = strings.TrimSpace(ap.Branding.Developer)
				}
				out.Apps = append(out.Apps, CodexAppSummary{
					ID:          id,
					Name:        name,
					Description: strings.TrimSpace(ap.Description),
					Category:    cat,
					Developer:   dev,
					Installed:   ap.IsEnabled,
					InstallURL:  sanitizeRemoteLogoURL(ap.InstallURL),
				})
			}
		}
	}

	// Merge local ~/.codex settings fallback so installed plugins, local skills, and MCP servers appear even offline.
	if snap, err := s.GetCodexSettings(); err == nil {
		home := s.codexHome()
		for _, pl := range snap.Extensions.Plugins {
			id := strings.TrimSpace(pl.ID)
			if id == "" {
				continue
			}
			key := strings.ToLower(id)
			if idx, exists := seenPlugin[key]; exists {
				if !out.Plugins[idx].Installed {
					out.Plugins[idx].Installed = true
				}
				out.Plugins[idx].Enabled = pl.Enabled
				continue
			}
			name := id
			marketplace := ""
			if at := strings.Index(id, "@"); at > 0 {
				name = id[:at]
				marketplace = id[at+1:]
			}
			seenPlugin[key] = len(out.Plugins)
			out.Plugins = append(out.Plugins, PluginMarketplaceItem{
				ID:          id,
				Name:        name,
				DisplayName: name,
				Marketplace: marketplace,
				Installed:   true,
				Enabled:     pl.Enabled,
			})
		}
		for _, sk := range snap.Extensions.Skills {
			name := strings.TrimSpace(sk.Name)
			dir := strings.TrimSpace(sk.Dir)
			if name == "" || dir == "" {
				continue
			}
			skillPath := dir
			if !filepath.IsAbs(skillPath) && home != "" {
				skillPath = filepath.Join(home, "skills", skillPath)
			}
			if !strings.HasSuffix(strings.ToLower(skillPath), "skill.md") {
				cand := filepath.Join(skillPath, "SKILL.md")
				if _, statErr := os.Stat(cand); statErr == nil {
					skillPath = cand
				}
			}
			key := strings.ToLower(name) + "|" + skillPath
			if seenSkill[key] {
				continue
			}
			alreadyByName := false
			for _, cur := range out.Skills {
				if strings.EqualFold(cur.Name, name) {
					alreadyByName = true
					break
				}
			}
			if alreadyByName {
				continue
			}
			seenSkill[key] = true
			out.Skills = append(out.Skills, SkillManageItem{
				Name:        name,
				DisplayName: name,
				Description: strings.TrimSpace(sk.Description),
				Path:        skillPath,
				Scope:       "user",
				Enabled:     true,
			})
		}
		for _, srv := range snap.Extensions.MCPServers {
			name := strings.TrimSpace(srv.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if seenMCP[key] {
				continue
			}
			seenMCP[key] = true
			status := "configured"
			if !srv.Enabled {
				status = "disabled"
			}
			out.MCPServers = append(out.MCPServers, CatalogMCPServer{
				Name:      name,
				Status:    status,
				Transport: strings.TrimSpace(srv.Transport),
				Enabled:   srv.Enabled,
			})
		}
	}

	sort.Slice(out.Plugins, func(i, j int) bool {
		if out.Plugins[i].Installed != out.Plugins[j].Installed {
			return out.Plugins[i].Installed
		}
		if out.Plugins[i].Featured != out.Plugins[j].Featured {
			return out.Plugins[i].Featured
		}
		return strings.ToLower(out.Plugins[i].DisplayName) < strings.ToLower(out.Plugins[j].DisplayName)
	})
	sort.Slice(out.Skills, func(i, j int) bool {
		if out.Skills[i].Enabled != out.Skills[j].Enabled {
			return out.Skills[i].Enabled
		}
		return strings.ToLower(out.Skills[i].DisplayName) < strings.ToLower(out.Skills[j].DisplayName)
	})
	sort.Slice(out.MCPServers, func(i, j int) bool {
		return strings.ToLower(out.MCPServers[i].Name) < strings.ToLower(out.MCPServers[j].Name)
	})
	pluginsHubCacheMu.Lock()
	cp := *out
	pluginsHubCache[cacheKey] = pluginsHubCacheEntry{resp: &cp, fetchedAt: time.Now()}
	pluginsHubCacheMu.Unlock()
	return out, nil
}

// InstallPlugin installs a marketplace plugin via Codex app-server `plugin/install`.
func (s *Service) InstallPlugin(ctx context.Context, req PluginInstallRequest) (map[string]any, error) {
	name := strings.TrimSpace(req.PluginName)
	if name == "" {
		return nil, errors.New("pluginName 不能为空")
	}
	conn, err := s.activeConn()
	if err != nil || conn == nil {
		return nil, ErrServiceUnavailable
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	params := map[string]any{
		"pluginName": name,
	}
	if mp := strings.TrimSpace(req.MarketplacePath); mp != "" {
		params["marketplacePath"] = mp
	}
	if rmp := strings.TrimSpace(req.RemoteMarketplaceName); rmp != "" {
		params["remoteMarketplaceName"] = rmp
	}
	var resp map[string]any
	if err := conn.Call(rpcCtx, "plugin/install", params, &resp); err != nil {
		return nil, err
	}
	if resp == nil {
		resp = map[string]any{}
	}
	resp["ok"] = true
	invalidatePluginsHubCache()
	return resp, nil
}

// UninstallPlugin removes an installed plugin via Codex app-server `plugin/uninstall`.
func (s *Service) UninstallPlugin(ctx context.Context, pluginID string) error {
	id := strings.TrimSpace(pluginID)
	if id == "" {
		return errors.New("pluginId 不能为空")
	}
	conn, err := s.activeConn()
	if err != nil || conn == nil {
		return ErrServiceUnavailable
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var resp map[string]any
	err = conn.Call(rpcCtx, "plugin/uninstall", map[string]any{"pluginId": id}, &resp)
	if err == nil {
		invalidatePluginsHubCache()
	}
	return err
}

// TogglePluginOrExtension enables or disables a plugin, skill, or MCP server.
func (s *Service) TogglePluginOrExtension(ctx context.Context, req PluginToggleRequest) error {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	switch kind {
	case "plugin":
		id := strings.TrimSpace(firstNonEmptyStr(req.ID, req.Name))
		if id == "" {
			return errors.New("plugin id 不能为空")
		}
		_, err := s.UpdateCodexSettings(CodexSettingsPatch{
			Extensions: &CodexExtensionsSettingsPatch{
				PluginEnabled: map[string]bool{id: req.Enabled},
			},
		})
		if err == nil {
			invalidatePluginsHubCache()
			return nil
		}
		// Fallback to app-server config/value/write for remote plugins not yet materialized in config.toml
		conn, cErr := s.activeConn()
		if cErr != nil || conn == nil {
			return err
		}
		rpcCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		var writeRes map[string]any
		wErr := conn.Call(rpcCtx, "config/value/write", map[string]any{
			"keyPath":       `plugins."` + strings.ReplaceAll(id, `"`, `\"`) + `".enabled`,
			"value":         req.Enabled,
			"mergeStrategy": "replace",
		}, &writeRes)
		if wErr == nil {
			invalidatePluginsHubCache()
		}
		return wErr

	case "skill":
		name := strings.TrimSpace(firstNonEmptyStr(req.Name, req.ID))
		skPath := strings.TrimSpace(req.Path)
		if name == "" && skPath == "" {
			return errors.New("skill name 或 path 不能为空")
		}
		conn, err := s.activeConn()
		if err != nil || conn == nil {
			return ErrServiceUnavailable
		}
		rpcCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		params := map[string]any{"enabled": req.Enabled}
		if name != "" {
			params["name"] = name
		}
		if skPath != "" {
			params["path"] = skPath
		}
		var resp map[string]any
		sErr := conn.Call(rpcCtx, "skills/config/write", params, &resp)
		if sErr == nil {
			invalidatePluginsHubCache()
		}
		return sErr

	case "mcp":
		name := strings.TrimSpace(firstNonEmptyStr(req.Name, req.ID))
		if name == "" {
			return errors.New("mcp server name 不能为空")
		}
		_, err := s.UpdateCodexSettings(CodexSettingsPatch{
			Extensions: &CodexExtensionsSettingsPatch{
				MCPServerEnabled: map[string]bool{name: req.Enabled},
			},
		})
		if err != nil {
			return err
		}
		if conn, cErr := s.activeConn(); cErr == nil && conn != nil {
			rpcCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var reloadResp map[string]any
			_ = conn.Call(rpcCtx, "config/mcpServer/reload", map[string]any{}, &reloadResp)
		}
		invalidatePluginsHubCache()
		return nil

	default:
		return errors.New("unsupported kind: must be plugin, skill, or mcp")
	}
}

// ReloadMCPServers invokes `config/mcpServer/reload` on the live Codex app-server.
func (s *Service) ReloadMCPServers(ctx context.Context) error {
	conn, err := s.activeConn()
	if err != nil || conn == nil {
		return ErrServiceUnavailable
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var resp map[string]any
	err = conn.Call(rpcCtx, "config/mcpServer/reload", map[string]any{}, &resp)
	if err == nil {
		invalidatePluginsHubCache()
	}
	return err
}

func (h *Handler) handlePlugins(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/gateway/codex/plugins":
		if r.Method != http.MethodGet {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		cwd := strings.TrimSpace(r.URL.Query().Get("cwd"))
		refresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")
		res, err := h.svc.GetPluginsHub(r.Context(), cwd, refresh)
		if err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, res)

	case path == "/gateway/codex/plugins/install":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权安装插件")
			return
		}
		var req PluginInstallRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		res, err := h.svc.InstallPlugin(r.Context(), req)
		if err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, res)

	case path == "/gateway/codex/plugins/uninstall":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权卸载插件")
			return
		}
		var req PluginUninstallRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		if err := h.svc.UninstallPlugin(r.Context(), req.PluginID); err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "pluginId": strings.TrimSpace(req.PluginID)})

	case path == "/gateway/codex/plugins/toggle":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权切换插件或技能开关")
			return
		}
		var req PluginToggleRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		if err := h.svc.TogglePluginOrExtension(r.Context(), req); err != nil {
			if errors.Is(err, ErrInvalidCodexSettings) {
				writeCodexError(w, http.StatusBadRequest, ErrInvalidCodexSettings.Error(), err.Error())
				return
			}
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true})

	case path == "/gateway/codex/plugins/mcp-reload":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权重载 MCP 服务")
			return
		}
		if err := h.svc.ReloadMCPServers(r.Context()); err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		http.NotFound(w, r)
	}
}
