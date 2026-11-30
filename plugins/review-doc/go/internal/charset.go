package app

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/transform"
)

// The encoding of an HTML file, found the way a browser finds it: a byte order
// mark first, then a <meta> charset in the first 1024 bytes, else UTF-8.

type bomSpec struct {
	bom  []byte
	name string
}

var boms = []bomSpec{
	{[]byte{0xEF, 0xBB, 0xBF}, "utf-8"},
	{[]byte{0xFF, 0xFE}, "utf-16-le"},
	{[]byte{0xFE, 0xFF}, "utf-16-be"},
}

var reMetaCharset = regexp.MustCompile(`(?i)<meta\b[^>]*?charset\s*=\s*["']?\s*([A-Za-z0-9._:-]+)`)

const prescan = 1024

// Sniff returns (encoding, bom length) for an HTML file's bytes.
func Sniff(data []byte) (string, int) {
	for _, b := range boms {
		if bytes.HasPrefix(data, b.bom) {
			return b.name, len(b.bom)
		}
	}
	head := data
	if len(head) > prescan {
		head = head[:prescan]
	}
	ascii := make([]byte, len(head))
	for i, c := range head {
		if c < 0x80 {
			ascii[i] = c
		} else {
			ascii[i] = '?'
		}
	}
	m := reMetaCharset.FindSubmatch(ascii)
	if m != nil {
		name := strings.ToLower(string(m[1]))
		// A declared UTF-16 without a BOM is read as UTF-8, as the HTML standard says.
		if strings.HasPrefix(name, "utf-16") {
			return "utf-8", 0
		}
		if e, err := htmlindex.Get(name); err == nil && e != nil {
			if canonical, nerr := htmlindex.Name(e); nerr == nil && canonical != "" {
				return canonical, 0
			}
			return name, 0
		}
	}
	return "utf-8", 0
}

// Decode returns (text without the BOM, encoding, bom length).
func Decode(data []byte) (string, string, int) {
	encName, bom := Sniff(data)
	body := data[bom:]
	return decodeIn(encName, body), encName, bom
}

func decodeIn(encName string, data []byte) string {
	switch encName {
	case "utf-8", "":
		return strings.ToValidUTF8(string(data), "\uFFFD")
	case "utf-16-le":
		return decodeUTF16(data, false)
	case "utf-16-be":
		return decodeUTF16(data, true)
	}
	e, err := htmlindex.Get(encName)
	if err != nil || e == nil {
		return strings.ToValidUTF8(string(data), "\uFFFD")
	}
	out, _, err := transform.String(e.NewDecoder(), string(data))
	if err != nil {
		if s, _, e2 := transform.String(charmap.ISO8859_1.NewDecoder(), string(data)); e2 == nil {
			return s
		}
		return strings.ToValidUTF8(string(data), "\uFFFD")
	}
	return out
}

func decodeUTF16(data []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if bigEndian {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	return string(utf16.Decode(units))
}

func encodeUTF16(s string, bigEndian bool) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(units)*2)
	for _, u := range units {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

func htmlindexGet(name string) (encoding.Encoding, error) { return htmlindex.Get(name) }

func transformString(e encoding.Encoding, s string) (string, error) {
	out, _, err := transform.String(e.NewEncoder(), s)
	return out, err
}

// ensure encoding is referenced for interface clarity in this file.
var _ encoding.Encoding = charmap.ISO8859_1
