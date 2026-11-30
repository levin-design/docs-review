package app

import (
	"regexp"
	"strings"
)

// Identity and source fidelity for pipe tables on a review page.
//
// Two passes meet here: the rendered HTML knows the structure, the Markdown
// knows what each cell really said. The renderer emits one <table> per
// pipe-table block in source order, rows and cells one to one, so the two are
// zipped positionally.

var (
	reFenceT = regexp.MustCompile("^\\s*(```|~~~)")
	reDelim  = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	reTable  = regexp.MustCompile(`(?s)<table>(.*?)</table>`)
	reListIt = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)
	reAtx    = regexp.MustCompile(`^ {0,3}#{1,6}(\s|$)`)
	reRow    = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	reCell   = regexp.MustCompile(`(?s)<t([hd])\b([^>]*)>(.*?)</t[hd]>`)
	reTags   = regexp.MustCompile(`<[^>]+>`)
	reWS     = regexp.MustCompile(`\s+`)
)

type pipeTable struct {
	Head  []string
	Align string
	Rows  [][]string
}

// SplitRow splits one pipe-table line into its cells' Markdown, on unescaped pipes.
func SplitRow(line string) []string {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "|") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			cur.WriteString(s[i : i+2])
			i += 2
			continue
		}
		if c == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		} else {
			cur.WriteByte(c)
		}
		i++
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func expandTabs(s string) string {
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 4 - col%4
			for j := 0; j < n; j++ {
				b.WriteByte(' ')
			}
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func indentOf(s string) int {
	e := expandTabs(s)
	return len(e) - len(strings.TrimLeft(e, " "))
}

func startsBlock(lines []string, i int) bool {
	if i == 0 || strings.TrimSpace(lines[i-1]) == "" {
		return true
	}
	return reAtx.MatchString(lines[i-1])
}

func indentedCode(lines []string, i int) bool {
	ind := indentOf(lines[i])
	k := i - 1
	for k >= 0 && (strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= ind) {
		k--
	}
	base := 0
	if k >= 0 && reListIt.MatchString(lines[k]) {
		base = indentOf(lines[k]) + 4
	}
	return ind-base >= 4
}

// FindPipeTables returns every pipe table the renderer will produce, in source order.
func FindPipeTables(md string) []pipeTable {
	lines := strings.Split(md, "\n")
	var out []pipeTable
	inFence := false
	for i := 0; i < len(lines); {
		line := lines[i]
		if reFenceT.MatchString(line) {
			inFence = !inFence
			i++
			continue
		}
		if !inFence && strings.Contains(line, "|") && i+1 < len(lines) &&
			strings.Contains(lines[i+1], "-") && reDelim.MatchString(lines[i+1]) &&
			startsBlock(lines, i) && !indentedCode(lines, i) &&
			len(SplitRow(lines[i+1])) == len(SplitRow(line)) {
			head := SplitRow(line)
			align := strings.TrimSpace(lines[i+1])
			var rows [][]string
			j := i + 2
			for j < len(lines) && strings.TrimSpace(lines[j]) != "" && strings.Contains(lines[j], "|") {
				rows = append(rows, SplitRow(lines[j]))
				j++
			}
			out = append(out, pipeTable{Head: head, Align: align, Rows: rows})
			i = j
			continue
		}
		i++
	}
	return out
}

func uniqueID(base string, used map[string]bool) string {
	eid, n := base, 1
	for used[eid] {
		n++
		eid = base + "-" + itoa(n)
	}
	used[eid] = true
	return eid
}

func textOf(html string) string {
	return strings.TrimSpace(reWS.ReplaceAllString(reTags.ReplaceAllString(html, ""), " "))
}

func rendersAs(mdCell, cellHTML string) bool {
	return textOf(Md(mdCell)) == textOf(cellHTML)
}

func stampOne(whole, inner string, src pipeTable, secID string, used map[string]bool) string {
	mdRows := append([][]string{src.Head}, src.Rows...)
	headMatch := reRow.FindStringSubmatch(inner)
	var headCells [][]string
	if headMatch != nil {
		headCells = reCell.FindAllStringSubmatch(headMatch[1], -1)
	}
	aligned := len(headCells) == len(src.Head)
	if aligned {
		for k, md := range src.Head {
			if !rendersAs(md, headCells[k][3]) {
				aligned = false
				break
			}
		}
	}
	if !aligned {
		return whole
	}

	headText := strings.Join(src.Head, " | ")
	first := ""
	if len(src.Rows) > 0 {
		first = strings.Join(src.Rows[0], " | ")
	}
	tid := uniqueID(Hash(secID+"|table|"+headText+"|"+first, "tb"), used)
	rowIDs := map[string]bool{}
	counter := 0

	inner = reRow.ReplaceAllStringFunc(inner, func(m string) string {
		k := counter
		counter++
		var mdCells []string
		if k < len(mdRows) {
			mdCells = mdRows[k]
		}
		sub := reRow.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		col := 0
		body := reCell.ReplaceAllStringFunc(sub[1], func(cm string) string {
			cells := reCell.FindStringSubmatch(cm)
			if cells == nil {
				return cm
			}
			i := col
			col++
			tag, attrs, content := cells[1], cells[2], cells[3]
			mdAttr := ""
			if mdCells != nil && i < len(mdCells) && rendersAs(mdCells[i], content) {
				mdAttr = ` data-md="` + Esc(mdCells[i]) + `"`
			}
			return "<t" + tag + ` data-col-id="c` + itoa(i) + `"` + mdAttr + attrs + ">" + content + "</t" + tag + ">"
		})
		if mdCells == nil && textOf(sub[1]) == "" {
			// A header-only table's empty body row has no source to keep.
			return ""
		}
		attrs := ""
		if k > 0 {
			attrs = ` data-row-id="` + uniqueID(Hash(tid+"|"+textOf(body), "r"), rowIDs) + `"`
		}
		return "<tr" + attrs + ">" + body + "</tr>"
	})
	return `<table data-table-id="` + tid + `" data-md-align="` + Esc(src.Align) + `">` + inner + "</table>"
}

// StampTables stamps ids and source onto every rendered pipe table in one block.
func StampTables(html, md, secID string, used map[string]bool) string {
	html, pre := maskPre(html)
	found := reTable.FindAllStringSubmatch(html, -1)
	src := FindPipeTables(md)
	if len(found) == 0 || len(found) != len(src) {
		return unmaskPre(html, pre)
	}
	idx := 0
	html = reTable.ReplaceAllStringFunc(html, func(m string) string {
		sub := reTable.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		out := stampOne(m, sub[1], src[idx], secID, used)
		idx++
		return out
	})
	return unmaskPre(html, pre)
}
