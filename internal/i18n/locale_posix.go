//go:build !windows

package i18n

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// macOSLocaleReader can be overridden in unit tests to avoid reading host defaults.
var macOSLocaleReader = readMacOSLocale

// DetectSystemLanguage detects the system UI language on POSIX systems (macOS, Linux).
// It checks standard POSIX locale variables in order: LC_ALL -> LC_MESSAGES -> LANG -> LANGUAGE.
// Neutral POSIX placeholders (e.g. C, POSIX, C.UTF-8, UTF-8) are deferred so macOS can still
// resolve the real desktop UI language via AppleLanguages (important under VS Code / tmux / LaunchAgent);
// on Linux/minimal POSIX environments where no OS UI language is available, they fall back to English.
func DetectSystemLanguage() string {
	return detectSystemLanguagePosix(runtime.GOOS == "darwin", macOSLocaleReader)
}

// DetectSystemNativeLocale detects the real system BCP-47 locale (e.g. "fr-FR", "ko-KR", "zh-TW", "ja-JP", "tr-TR")
// without collapsing unsupported UI languages to "en".
func DetectSystemNativeLocale() string {
	return detectSystemNativeLocalePosix(runtime.GOOS == "darwin", macOSLocaleReader)
}

// detectSystemNativeLocaleRaw distinguishes a genuinely detected OS/environment locale
// from an unresolved fallback (such as macOS LaunchAgent cold-start before preferences respond).
func detectSystemNativeLocaleRaw() (string, bool) {
	return detectSystemNativeLocaleRawPosix(runtime.GOOS == "darwin", macOSLocaleReader)
}

func detectSystemNativeLocaleRawPosix(isDarwin bool, macReader func() string) (string, bool) {
	if native, sawPosixFallback := detectEnvNativeLocale(); native != "" {
		return native, true
	} else {
		if isDarwin && macReader != nil {
			if macLocale := cleanNativeLocaleTag(macReader()); macLocale != "" {
				return macLocale, true
			}
			// On macOS, empty macReader means preference lookup failed (not a confirmed English locale).
			return "", false
		}
		if sawPosixFallback {
			return LangEn, true
		}
	}
	return "", false
}

func detectSystemNativeLocalePosix(isDarwin bool, macReader func() string) string {
	if native, ok := detectSystemNativeLocaleRawPosix(isDarwin, macReader); ok && native != "" {
		return native
	}
	return LangEn
}

func detectSystemLanguagePosix(isDarwin bool, macReader func() string) string {
	if lang, sawPosixFallback := detectEnvLocale(); lang != "" {
		return lang
	} else {
		if isDarwin && macReader != nil {
			if macLocale := strings.TrimSpace(macReader()); macLocale != "" {
				if norm := normalizeLang(macLocale); norm != "" {
					return norm
				}
				return LangEn
			}
		}
		if sawPosixFallback {
			return LangEn
		}
	}
	// When nothing is set in the environment and no OS UI language is available, default to English.
	return LangEn
}

func readMacOSLocale() string {
	// 1. Fast, zero-XPC path: read ~/Library/Preferences/.GlobalPreferences.plist directly.
	// During LaunchAgent boot (RunAtLoad + ProcessType=Background), cfprefsd / `defaults`
	// frequently stalls past 1s; direct plist reading succeeds immediately from disk.
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		plistPath := filepath.Join(home, "Library", "Preferences", ".GlobalPreferences.plist")
		if loc := readMacOSGlobalPreferencesFile(plistPath); loc != "" {
			return loc
		}
	}

	// 2. Fallback to `defaults` with independent per-command timeouts so a slow first
	// command never exhausts the deadline of the fallback command.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 3*time.Second)
	out, err := exec.CommandContext(ctx1, "defaults", "read", "-g", "AppleLanguages").Output()
	cancel1()
	if err == nil {
		if first := parseMacOSDefaultsList(string(out)); first != "" {
			return first
		}
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	out, err = exec.CommandContext(ctx2, "defaults", "read", "-g", "AppleLocale").Output()
	cancel2()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func parseMacOSDefaultsList(out string) string {
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.Trim(strings.TrimSpace(line), "\",()")
		if trimmed == "" {
			continue
		}
		return trimmed
	}
	return ""
}
