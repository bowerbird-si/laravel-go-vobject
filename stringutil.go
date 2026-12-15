// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// IsUTF8 reports whether s is valid UTF-8 and contains none of the disallowed
// ASCII control characters checked by sabre/vobject (0x00-0x08, 0x0B-0x0C,
// 0x0E-0x0F).
//
// PHP equivalent: Sabre\VObject\StringUtil::isUTF8.
func IsUTF8(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= 0x08 || b == 0x0B || b == 0x0C || b == 0x0E || b == 0x0F {
			return false
		}
	}
	return utf8.ValidString(s)
}

// ConvertToUTF8 converts ISO-8859-1 input to UTF-8 when s is not already valid
// UTF-8, and strips control characters in 0x00-0x08, 0x0B-0x0C, 0x0E-0x1F, and 0x7F.
//
// PHP equivalent: Sabre\VObject\StringUtil::convertToUTF8.
func ConvertToUTF8(s string) string {
	if !utf8.ValidString(s) {
		s = decodeISO88591(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x08 || c == 0x0B || c == 0x0C || (c >= 0x0E && c <= 0x1F) || c == 0x7F {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// firstControlByte returns the first control byte in 0x00-0x08, 0x0B-0x0C,
// 0x0E-0x1F, or 0x7F, matching Property::validate's error reporting.
func firstControlByte(s string) (byte, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x08 || c == 0x0B || c == 0x0C || (c >= 0x0E && c <= 0x1F) || c == 0x7F {
			return c, true
		}
	}
	return 0, false
}

// GenerateUUID returns a cryptographically random RFC 4122 version 4 UUID in
// canonical lowercase hyphenated form.
//
// PHP equivalent: Sabre\VObject\UUIDUtil::getUUID.
func GenerateUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var dst [36]byte
	hex.Encode(dst[0:8], b[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], b[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], b[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], b[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], b[10:16])
	return string(dst[:])
}

// ValidateUUID reports whether uuid matches the 8-4-4-4-12 hexadecimal UUID
// format (case-insensitive).
//
// PHP equivalent: Sabre\VObject\UUIDUtil::validateUUID.
func ValidateUUID(uuid string) bool {
	if len(uuid) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := uuid[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// foldLine folds a serialized MIME Dir property line at 75 octets using CRLF +
// single space, without splitting UTF-8 multibyte sequences, and appends a
// trailing CRLF. Matches Sabre\VObject\Property::serialize().
func foldLine(s string) string {
	if len(s) == 0 {
		return "\r\n"
	}
	var out strings.Builder
	out.Grow(len(s) + (len(s)/74+1)*3)
	pos := 0
	first := true
	for pos < len(s) {
		limit := 74
		if first {
			limit = 75
			first = false
		} else {
			out.WriteString("\r\n ")
		}
		end := pos + limit
		if end >= len(s) {
			out.WriteString(s[pos:])
			break
		}
		// Never break right before a UTF-8 continuation byte (0x80..0xBF).
		for end > pos && (s[end]&0xC0) == 0x80 {
			end--
		}
		if end == pos {
			// Degenerate invalid UTF-8 continuation bytes: advance one byte to guarantee progress.
			end = pos + 1
		}
		out.WriteString(s[pos:end])
		pos = end
	}
	out.WriteString("\r\n")
	return out.String()
}

func decodeISO88591(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		b.WriteRune(rune(s[i]))
	}
	return b.String()
}

// Windows-1252 C1 range (0x80-0x9F) mapping to Unicode code points.
var windows1252Table = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func decodeWindows1252(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 && c <= 0x9F {
			b.WriteRune(windows1252Table[c-0x80])
		} else {
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

func decodeCharset(s, charset string) (string, error) {
	switch strings.ToLower(charset) {
	case "", "utf-8":
		return s, nil
	case "iso-8859-1":
		return decodeISO88591(s), nil
	case "windows-1252":
		return decodeWindows1252(s), nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedCharset, charset)
	}
}

func isSupportedParserCharset(charset string) bool {
	return charset == "UTF-8" || charset == "ISO-8859-1" || charset == "Windows-1252"
}
