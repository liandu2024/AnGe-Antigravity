//go:build !windows

package i18n

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestDetectSystemLanguagePosixNeutralFallback(t *testing.T) {
	clearLocaleEnv := func(t *testing.T) {
		t.Helper()
		for _, k := range []string{"MGY_LANG", "MULTIGRAVITY_LANG", "LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
			t.Setenv(k, "")
		}
	}

	tests := []struct {
		name      string
		env       map[string]string
		isDarwin  bool
		macLocale string
		want      string
	}{
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hans",
			want:      LangZh,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hant-TW AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hant-TW",
			want:      LangZhHant,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hant-HK AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hant-HK",
			want:      LangZhHant,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to ja-JP AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "ja-JP",
			want:      LangJa,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to tr-TR AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "tr-TR",
			want:      LangTr,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to en-US AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "en-US",
			want:      LangEn,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to non-zh/ja AppleLanguages as en",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "fr-FR",
			want:      LangEn,
		},
		{
			name:      "macOS LANG=POSIX defers to zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "POSIX"},
			isDarwin:  true,
			macLocale: "zh-Hans-CN",
			want:      LangZh,
		},
		{
			name:      "macOS LANG=C.UTF-8 falls back to en when AppleLanguages unavailable",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "",
			want:      LangEn,
		},
		{
			name:      "macOS explicit LANG=en_US.UTF-8 overrides zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "en_US.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hans",
			want:      LangEn,
		},
		{
			name:      "macOS empty env with fr-FR AppleLanguages returns en",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "fr-FR",
			want:      LangEn,
		},
		{
			name:     "Linux LANG=C.UTF-8 falls back to en",
			env:      map[string]string{"LANG": "C.UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=C falls back to en",
			env:      map[string]string{"LANG": "C"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=POSIX.UTF-8 falls back to en",
			env:      map[string]string{"LANG": "POSIX.UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=zh_CN:zh",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "zh_CN:zh"},
			isDarwin: false,
			want:     LangZh,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=zh_TW:zh",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "zh_TW:zh"},
			isDarwin: false,
			want:     LangZhHant,
		},
		{
			name:     "Linux LANGUAGE skips neutral C prefix",
			env:      map[string]string{"LANGUAGE": "C.UTF-8:ja_JP:en"},
			isDarwin: false,
			want:     LangJa,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=tr_TR:tr",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "tr_TR:tr"},
			isDarwin: false,
			want:     LangTr,
		},
		{
			name:     "Linux empty locale env defaults to en",
			env:      map[string]string{},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=UTF-8 only defaults to en",
			env:      map[string]string{"LANG": "UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearLocaleEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			got := detectSystemLanguagePosix(tc.isDarwin, func() string { return tc.macLocale })
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseMacOSDefaultsList(t *testing.T) {
	raw := "(\n    \"zh-Hans-CN\",\n    \"en-US\"\n)\n"
	if got := parseMacOSDefaultsList(raw); got != "zh-Hans-CN" {
		t.Fatalf("got %q, want zh-Hans-CN", got)
	}
	rawUnquoted := "(\n    ja,\n    en\n)\n"
	if got := parseMacOSDefaultsList(rawUnquoted); got != "ja" {
		t.Fatalf("got %q, want ja", got)
	}
	if got := parseMacOSDefaultsList("(\n)\n"); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

// buildTestBinaryPlist builds a minimal valid Apple binary plist ("bplist00")
// with a top-level dictionary containing string and string-array entries.
func buildTestBinaryPlist(t *testing.T, dict map[string]any) []byte {
	t.Helper()
	var buf []byte
	buf = append(buf, []byte("bplist00")...)

	type objEntry struct {
		offset uint64
	}
	var offsets []uint64
	// Reserve index 0 for root dict, fill offsets later in a 2-pass style by constructing objects cleanly.
	// Deterministic key order:
	keys := make([]string, 0, len(dict))
	for k := range dict {
		keys = append(keys, k)
	}

	// Object layout:
	// 0: root dict
	// Then for each key: key string, value (if []string: array + each elem string; if string: string)
	type rawObj struct {
		kind string
		str  string
		arr  []int
		keys []int
		vals []int
	}
	objs := []rawObj{{kind: "dict"}}
	for _, k := range keys {
		kIdx := len(objs)
		objs = append(objs, rawObj{kind: "str", str: k})
		v := dict[k]
		switch vv := v.(type) {
		case string:
			vIdx := len(objs)
			objs = append(objs, rawObj{kind: "str", str: vv})
			objs[0].keys = append(objs[0].keys, kIdx)
			objs[0].vals = append(objs[0].vals, vIdx)
		case []string:
			aIdx := len(objs)
			objs = append(objs, rawObj{kind: "arr"})
			elemIdx := make([]int, 0, len(vv))
			for _, elem := range vv {
				eIdx := len(objs)
				objs = append(objs, rawObj{kind: "str", str: elem})
				elemIdx = append(elemIdx, eIdx)
			}
			objs[aIdx].arr = elemIdx
			objs[0].keys = append(objs[0].keys, kIdx)
			objs[0].vals = append(objs[0].vals, aIdx)
		default:
			t.Fatalf("unsupported test plist value type %T", v)
		}
	}

	writeMarkerLen := func(hi byte, n int) {
		if n < 15 {
			buf = append(buf, (hi<<4)|byte(n))
		} else {
			buf = append(buf, (hi<<4)|0x0f, 0x10, byte(n))
		}
	}

	for _, o := range objs {
		offsets = append(offsets, uint64(len(buf)))
		switch o.kind {
		case "dict":
			writeMarkerLen(0xD, len(o.keys))
			for _, k := range o.keys {
				buf = append(buf, byte(k))
			}
			for _, v := range o.vals {
				buf = append(buf, byte(v))
			}
		case "arr":
			writeMarkerLen(0xA, len(o.arr))
			for _, e := range o.arr {
				buf = append(buf, byte(e))
			}
		case "str":
			writeMarkerLen(0x5, len(o.str))
			buf = append(buf, []byte(o.str)...)
		}
	}

	offsetTableOff := uint64(len(buf))
	for _, off := range offsets {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(off))
		buf = append(buf, b[:]...)
	}

	var trailer [32]byte
	trailer[6] = 2 // offsetIntSize
	trailer[7] = 1 // objectRefSize
	binary.BigEndian.PutUint64(trailer[8:16], uint64(len(objs)))
	binary.BigEndian.PutUint64(trailer[16:24], 0)
	binary.BigEndian.PutUint64(trailer[24:32], offsetTableOff)
	buf = append(buf, trailer[:]...)
	return buf
}

func TestParseMacOSGlobalPreferencesPlist(t *testing.T) {
	t.Run("binary plist AppleLanguages preferred over AppleLocale", func(t *testing.T) {
		raw := buildTestBinaryPlist(t, map[string]any{
			"AppleLocale":    "en_US",
			"AppleLanguages": []string{"zh-Hans-US", "en-US"},
		})
		if got := parseMacOSGlobalPreferencesData(raw); got != "zh-Hans-US" {
			t.Fatalf("got %q, want zh-Hans-US", got)
		}
	})

	t.Run("binary plist falls back to AppleLocale when AppleLanguages absent", func(t *testing.T) {
		raw := buildTestBinaryPlist(t, map[string]any{
			"AppleLocale": "zh-Hans_US",
		})
		if got := parseMacOSGlobalPreferencesData(raw); got != "zh-Hans_US" {
			t.Fatalf("got %q, want zh-Hans_US", got)
		}
	})

	t.Run("xml plist AppleLanguages and AppleLocale", func(t *testing.T) {
		xmlRaw := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>AppleLanguages</key>
	<array>
		<string>zh-Hant-TW</string>
		<string>en-US</string>
	</array>
	<key>AppleLocale</key>
	<string>en_US</string>
</dict>
</plist>`)
		if got := parseMacOSGlobalPreferencesData(xmlRaw); got != "zh-Hant-TW" {
			t.Fatalf("got %q, want zh-Hant-TW", got)
		}

		xmlLocaleOnly := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>AppleLocale</key>
	<string>ja_JP</string>
</dict>
</plist>`)
		if got := parseMacOSGlobalPreferencesData(xmlLocaleOnly); got != "ja_JP" {
			t.Fatalf("got %q, want ja_JP", got)
		}
	})

	t.Run("real macOS GlobalPreferences file readable when present", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("darwin-only check")
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			t.Skip("no home dir")
		}
		p := filepath.Join(home, "Library", "Preferences", ".GlobalPreferences.plist")
		if _, err := os.Stat(p); err != nil {
			t.Skip("no .GlobalPreferences.plist")
		}
		got := readMacOSGlobalPreferencesFile(p)
		if got == "" {
			t.Fatalf("expected non-empty locale from real %s", p)
		}
	})
}

func TestI18nColdStartFallbackSelfHeal(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin cold-start simulation")
	}
	for _, k := range []string{"MGY_LANG", "MULTIGRAVITY_LANG", "LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		t.Setenv(k, "")
	}

	origReader := macOSLocaleReader
	origCooldown := fallbackRetryCooldown
	origLang := GetNativeLocale()
	t.Cleanup(func() {
		macOSLocaleReader = origReader
		fallbackRetryCooldown = origCooldown
		SetNativeLocale(origLang)
	})

	// Simulate LaunchAgent cold-start failure where macOS locale read returns empty.
	fallbackRetryCooldown = 5 * time.Millisecond
	currentMacLocale := ""
	macOSLocaleReader = func() string { return currentMacLocale }

	Init("")
	if !IsNativeLocaleFallback() {
		t.Fatalf("expected IsNativeLocaleFallback() == true after cold-start empty read")
	}
	if got := GetNativeLocale(); got != LangEn {
		t.Fatalf("expected temporary fallback en, got %q", got)
	}

	// Once macOS preferences become ready, GetNativeLocale / GetLang self-heal after cooldown.
	currentMacLocale = "zh-Hans-US"
	time.Sleep(10 * time.Millisecond)
	if got := GetNativeLocale(); got != "zh-Hans-US" {
		t.Fatalf("expected self-healed native locale zh-Hans-US, got %q", got)
	}
	if got := GetLang(); got != LangZh {
		t.Fatalf("expected self-healed UI lang zh, got %q", got)
	}
	if IsNativeLocaleFallback() {
		t.Fatalf("expected IsNativeLocaleFallback() == false after self-heal")
	}

	// Genuine English macOS locale must NOT be treated as a fallback failure.
	currentMacLocale = "en-US"
	Init("")
	if IsNativeLocaleFallback() {
		t.Fatalf("expected genuine en-US locale NOT to be marked as fallback")
	}
}
