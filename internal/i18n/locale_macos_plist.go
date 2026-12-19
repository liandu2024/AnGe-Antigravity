//go:build !windows

package i18n

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

const maxGlobalPrefsPlistBytes = 2 * 1024 * 1024

// readMacOSGlobalPreferencesFile reads AppleLanguages[0] (preferred) or AppleLocale
// directly from ~/Library/Preferences/.GlobalPreferences.plist in pure Go.
// This avoids spawning `defaults` / waiting on cfprefsd XPC during macOS LaunchAgent cold boot.
func readMacOSGlobalPreferencesFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxGlobalPrefsPlistBytes))
	if err != nil || len(data) == 0 {
		return ""
	}
	return parseMacOSGlobalPreferencesData(data)
}

func parseMacOSGlobalPreferencesData(data []byte) string {
	if bytes.HasPrefix(data, []byte("bplist00")) {
		return parseBinaryPlistLocale(data)
	}
	return parseXMLPlistLocale(data)
}

func parseXMLPlistLocale(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dictDepth := 0
	currentKey := ""
	inAppleLanguagesArray := false
	var firstLang, appleLocale string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				dictDepth++
			case "key":
				if dictDepth == 1 {
					var k string
					if dec.DecodeElement(&k, &t) == nil {
						currentKey = strings.TrimSpace(k)
					}
				}
			case "array":
				if dictDepth == 1 && currentKey == "AppleLanguages" {
					inAppleLanguagesArray = true
				}
			case "string":
				if dictDepth == 1 {
					if inAppleLanguagesArray && firstLang == "" {
						var s string
						if dec.DecodeElement(&s, &t) == nil {
							if trimmed := strings.TrimSpace(s); trimmed != "" {
								firstLang = trimmed
								return firstLang
							}
						}
					} else if currentKey == "AppleLocale" && appleLocale == "" {
						var s string
						if dec.DecodeElement(&s, &t) == nil {
							appleLocale = strings.TrimSpace(s)
						}
						currentKey = ""
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "dict":
				if dictDepth > 0 {
					dictDepth--
				}
			case "array":
				if inAppleLanguagesArray {
					inAppleLanguagesArray = false
					currentKey = ""
				}
			}
		}
	}
	if firstLang != "" {
		return firstLang
	}
	return appleLocale
}

func parseBinaryPlistLocale(data []byte) string {
	// Apple binary plist ("bplist00") has an 8-byte header and 32-byte trailer.
	if len(data) < 40 || !bytes.HasPrefix(data, []byte("bplist00")) {
		return ""
	}
	trailer := data[len(data)-32:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	if !isValidBplistIntSize(offsetIntSize) || !isValidBplistIntSize(objectRefSize) {
		return ""
	}
	numObjects := binary.BigEndian.Uint64(trailer[8:16])
	topObject := binary.BigEndian.Uint64(trailer[16:24])
	offsetTableOffset := binary.BigEndian.Uint64(trailer[24:32])

	dataLimit := uint64(len(data) - 32)
	if numObjects == 0 || topObject >= numObjects || offsetTableOffset < 8 || offsetTableOffset >= dataLimit {
		return ""
	}
	if numObjects > (dataLimit-offsetTableOffset)/uint64(offsetIntSize) {
		return ""
	}

	readUint := func(pos uint64, size int) (uint64, bool) {
		if pos+uint64(size) > uint64(len(data)) {
			return 0, false
		}
		b := data[pos : pos+uint64(size)]
		switch size {
		case 1:
			return uint64(b[0]), true
		case 2:
			return uint64(binary.BigEndian.Uint16(b)), true
		case 4:
			return uint64(binary.BigEndian.Uint32(b)), true
		case 8:
			return binary.BigEndian.Uint64(b), true
		default:
			return 0, false
		}
	}

	objectOffset := func(idx uint64) (uint64, bool) {
		if idx >= numObjects {
			return 0, false
		}
		off, ok := readUint(offsetTableOffset+idx*uint64(offsetIntSize), offsetIntSize)
		if !ok || off < 8 || off >= offsetTableOffset {
			return 0, false
		}
		return off, true
	}

	// readCount decodes a bplist length nibble (0x0..0xE inline, 0xF followed by 0x1n big-endian integer).
	readCount := func(pos uint64, low byte) (count uint64, nextPos uint64, ok bool) {
		if low < 0x0f {
			return uint64(low), pos, true
		}
		if pos >= offsetTableOffset {
			return 0, 0, false
		}
		intMarker := data[pos]
		if intMarker>>4 != 0x1 {
			return 0, 0, false
		}
		byteCount := 1 << (intMarker & 0x0f)
		if !isValidBplistIntSize(byteCount) {
			return 0, 0, false
		}
		pos++
		val, ok := readUint(pos, byteCount)
		if !ok || pos+uint64(byteCount) > offsetTableOffset {
			return 0, 0, false
		}
		return val, pos + uint64(byteCount), true
	}

	readString := func(idx uint64) (string, bool) {
		off, ok := objectOffset(idx)
		if !ok {
			return "", false
		}
		marker := data[off]
		hi := marker >> 4
		low := marker & 0x0f
		count, pos, ok := readCount(off+1, low)
		if !ok {
			return "", false
		}
		switch hi {
		case 0x5, 0x7: // ASCII or UTF-8 string
			if count > offsetTableOffset-pos {
				return "", false
			}
			return strings.TrimSpace(string(data[pos : pos+count])), true
		case 0x6: // UTF-16BE string (count is number of UTF-16 code units)
			if count > (offsetTableOffset-pos)/2 {
				return "", false
			}
			u16 := make([]uint16, count)
			for i := uint64(0); i < count; i++ {
				u16[i] = binary.BigEndian.Uint16(data[pos+i*2 : pos+i*2+2])
			}
			return strings.TrimSpace(string(utf16.Decode(u16))), true
		default:
			return "", false
		}
	}

	readFirstArrayString := func(idx uint64) string {
		off, ok := objectOffset(idx)
		if !ok {
			return ""
		}
		marker := data[off]
		if marker>>4 != 0xA {
			return ""
		}
		count, pos, ok := readCount(off+1, marker&0x0f)
		if !ok || count > (offsetTableOffset-pos)/uint64(objectRefSize) {
			return ""
		}
		for i := uint64(0); i < count; i++ {
			elemRef, ok := readUint(pos+i*uint64(objectRefSize), objectRefSize)
			if !ok {
				return ""
			}
			if s, ok := readString(elemRef); ok && s != "" {
				return s
			}
		}
		return ""
	}

	topOff, ok := objectOffset(topObject)
	if !ok {
		return ""
	}
	topMarker := data[topOff]
	if topMarker>>4 != 0xD {
		return ""
	}
	pairCount, pos, ok := readCount(topOff+1, topMarker&0x0f)
	if !ok || pairCount > (offsetTableOffset-pos)/uint64(2*objectRefSize) {
		return ""
	}

	keysStart := pos
	valsStart := pos + pairCount*uint64(objectRefSize)
	var appleLocale string
	for i := uint64(0); i < pairCount; i++ {
		keyRef, ok := readUint(keysStart+i*uint64(objectRefSize), objectRefSize)
		if !ok {
			break
		}
		key, ok := readString(keyRef)
		if !ok {
			continue
		}
		valRef, ok := readUint(valsStart+i*uint64(objectRefSize), objectRefSize)
		if !ok {
			break
		}
		switch key {
		case "AppleLanguages":
			if first := readFirstArrayString(valRef); first != "" {
				return first
			}
		case "AppleLocale":
			if loc, ok := readString(valRef); ok && loc != "" {
				appleLocale = loc
			}
		}
	}
	return appleLocale
}

func isValidBplistIntSize(n int) bool {
	return n == 1 || n == 2 || n == 4 || n == 8
}
