package app

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"strings"
)

func lower(s string) string { return strings.ToLower(s) }

var reSpace = regexp.MustCompile(`\s+`)

// Hash is the content identity every editable thing carries: the same text in,
// the same id out, wherever it moved to. Python: sha1 of lowercased, whitespace
// collapsed text, first eight hex digits, prefixed.
func Hash(text, prefix string) string {
	norm := strings.TrimSpace(reSpace.ReplaceAllString(text, " "))
	sum := sha1.Sum([]byte(strings.ToLower(norm)))
	return prefix + hex.EncodeToString(sum[:])[:8]
}

func Esc(text string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(text)
}

var (
	rePre       = regexp.MustCompile(`(?s)<pre\b.*?</pre>`)
	reThead     = regexp.MustCompile(`(?s)<thead>\s*<tr>(.*?)</tr>\s*</thead>`)
	reHeadCell  = regexp.MustCompile(`(?s)<th\b[^>]*>(.*?)</th>`)
	reBlankText = regexp.MustCompile(`(?s)<[^>]+>|&nbsp;|\s`)
)

func maskPre(html string) (string, []string) {
	var blocks []string
	out := rePre.ReplaceAllStringFunc(html, func(m string) string {
		blocks = append(blocks, m)
		return "\x00PRE" + itoa(len(blocks)-1) + "\x00"
	})
	return out, blocks
}

func unmaskPre(html string, blocks []string) string {
	for i, block := range blocks {
		html = strings.ReplaceAll(html, "\x00PRE"+itoa(i)+"\x00", block)
	}
	return html
}

// markBlankHeads hides the empty header row Markdown insists a key/value table
// has, while keeping it in the DOM for the toolbar and the serialiser.
func markBlankHeads(html string) string {
	return reThead.ReplaceAllStringFunc(html, func(m string) string {
		sub := reThead.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		cells := reHeadCell.FindAllStringSubmatch(sub[1], -1)
		if len(cells) == 0 {
			return m
		}
		for _, c := range cells {
			if !blankCell(c[1]) {
				return m
			}
		}
		return strings.Replace(m, "<thead>", `<thead class="blank">`, 1)
	})
}

func blankCell(cell string) bool {
	if strings.Contains(strings.ToLower(cell), "<img") {
		return false
	}
	return strings.TrimSpace(reBlankText.ReplaceAllString(cell, "")) == ""
}

// facts_rows: the At a glance box's closing rows. Chrome, never editable.
func factsRows(facts []KV) string {
	var b strings.Builder
	for _, kv := range facts {
		b.WriteString(`<tr class="glance-fact"><th>` + Esc(kv.Key) + `</th><td>` + Esc(kv.Value) + `</td></tr>`)
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
