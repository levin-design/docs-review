package app

import (
	"regexp"
	"strings"
)

// Prose documents: protocols, briefings, research notes, website copy.

var reH3 = regexp.MustCompile(`^###\s+(.+?)\s*$`)
var reComment = regexp.MustCompile(`(?s)<!--.*?-->`)

var eyebrow = map[string]string{"section": "Section", "sub": "Subsection", "intro": "Intro"}

// DocActions is the document's two verdicts.
var DocActions = []Action{
	{
		Verdict: "approve", Icon: "✓", Label: "Approve", Cls: "approve",
		Tip: "Approve the document and copy the prompt for Claude",
		Line: "VERDICT: approved. The document is finished. Apply anything marked " +
			"below and do not come back for another review.",
		Bare: "VERDICT: approved. The document is finished.",
	},
	{
		Verdict: "changes", Icon: "", IconCls: LoopCls, Label: "Request changes", Cls: "changes",
		Tip: "Ask for a revised document and copy the prompt for Claude",
		Line: "VERDICT: revise and re-present. Apply everything below and regenerate " +
			"the page; the open page reloads by itself.",
	},
}

type parsedDoc struct {
	Title         string
	Preamble      string
	PreambleLines []string
	Sections      []planSection
}

func parseDoc(raw string) parsedDoc {
	text := strings.ReplaceAll(stripFrontMatter(stripBOM(raw)), "\r\n", "\n")

	title := ""
	var sections []planSection
	var current *planSection
	var preamble []string
	top, sub := 0, 0
	inFence := false

	closeSec := func() {
		if current == nil {
			return
		}
		current.Intro = strings.Trim(strings.Join(current.lines, "\n"), "\n")
		current.Steps = nil
		current.lines = nil
		sections = append(sections, *current)
		current = nil
	}

	for _, line := range strings.Split(text, "\n") {
		if reFenceP.MatchString(line) {
			inFence = !inFence
		}
		if !inFence {
			if title == "" && strings.HasPrefix(line, "# ") {
				title = strings.TrimSpace(line[2:])
				continue
			}
			if m3 := reH3.FindStringSubmatch(line); m3 != nil {
				closeSec()
				name := strings.TrimSpace(m3[1])
				kind, index := "", ""
				if top == 0 {
					top++
					kind, index = "section", itoa(top)
				} else {
					sub++
					kind, index = "sub", itoa(top)+"."+itoa(sub)
				}
				current = &planSection{
					ID: Hash(kind+" "+name, "s"), Num: eyebrow[kind] + " " + index,
					Index: index, Name: name, Kind: kind,
				}
				continue
			}
			if m2 := reH2.FindStringSubmatch(line); m2 != nil {
				closeSec()
				top++
				sub = 0
				name := strings.TrimSpace(m2[1])
				current = &planSection{
					ID: Hash("sec "+name, "s"), Num: "Section " + itoa(top),
					Index: itoa(top), Name: name, Kind: "section",
				}
				continue
			}
		}
		if current != nil {
			current.lines = append(current.lines, line)
		} else {
			preamble = append(preamble, line)
		}
	}
	closeSec()

	lead := strings.Trim(strings.Join(preamble, "\n"), "\n")

	if len(sections) == 0 && strings.TrimSpace(lead) != "" {
		name := title
		key := name
		if key == "" {
			key = truncateRunes(lead, 80)
		}
		sections = append(sections, planSection{
			ID: Hash("sec "+key, "s"), Num: "Section 1", Index: "1",
			Name: name, Kind: "section", Intro: lead,
		})
		lead = ""
	}

	sections = dedupeSections(sections)

	t := title
	if t == "" {
		t = "Document"
	}
	return parsedDoc{Title: t, Preamble: lead, PreambleLines: preamble, Sections: sections}
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func docSectionHTML(sec planSection, used map[string]bool) string {
	kind := sec.Kind
	class := "sec"
	if kind == "intro" {
		class = "sec lead"
	}
	var parts []string
	parts = append(parts, `<div class="`+class+`" data-sec="`+Esc(sec.ID)+`" data-kind="`+Esc(kind)+`">`)

	named := sec.Name
	if named == "" {
		named = "the introduction"
	}
	parts = append(parts, `<div class="sec-tag"><span class="sec-tools">`+
		`<button class="note-btn" type="button" data-for="`+Esc(sec.ID)+`" data-has-note="no"`+
		` aria-label="Add a note on `+Esc(named)+`">&#9998;</button>`+
		`<button class="dec" type="button" data-for="`+Esc(sec.ID)+`" data-decision=""`+
		` aria-label="`+Esc(named)+`: undecided, click to approve">?</button>`+
		`</span></div>`)

	if kind != "intro" && sec.Name != "" {
		tag := "h2"
		if kind == "sub" {
			tag = "h3"
		}
		parts = append(parts, `<`+tag+` data-edit-id="`+Esc(Hash(sec.ID+"|heading", "e"))+`" data-sec="`+Esc(sec.ID)+`">`+Esc(sec.Name)+`</`+tag+`>`)
	}
	if body := renderBlock(sec.Intro, sec.ID, used); body != "" {
		parts = append(parts, body)
	}
	parts = append(parts, "</div>")
	return strings.Join(parts, "\n")
}

func showsSomething(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	html := reComment.ReplaceAllString(Md(text), "")
	return strings.TrimSpace(reTags.ReplaceAllString(html, "")) != ""
}

// SlugForPath is parent folder plus file name, so two README.md files differ.
func SlugForPath(source string) string {
	norm := strings.TrimRight(strings.ReplaceAll(source, "\\", "/"), "/")
	if norm == "" {
		norm = "document"
	}
	var parts []string
	for _, p := range strings.Split(norm, "/") {
		if p != "" && p != "." && p != ".." {
			parts = append(parts, p)
		}
	}
	base := "document"
	if len(parts) > 0 {
		base = reMdExt.ReplaceAllString(parts[len(parts)-1], "")
	}
	if len(parts) > 1 {
		base = parts[len(parts)-2] + "-" + base
	}
	base = reNonSlug.ReplaceAllString(base, "-")
	base = strings.Trim(strings.ToLower(base), "-._")
	if base == "" {
		return "document"
	}
	return base
}

func glanceHTML(intro planSection, lines []string, used map[string]bool, facts []KV) string {
	trimmedLines := make([]string, len(lines))
	for i, l := range lines {
		trimmedLines[i] = strings.TrimRight(l, "\n")
	}
	fenced := fenceMarks(trimmedLines)
	notes, meta := headerBlocks(trimmedLines, fenced)
	if len(meta.keys) == 0 {
		return ""
	}
	sid := intro.ID
	var rows strings.Builder
	for _, k := range meta.keys {
		rows.WriteString("<tr><th>" + Esc(k) + "</th><td>" +
			renderBlock(trimBlock(meta.vals[k]), sid, used) + "</td></tr>")
	}
	rows.WriteString(factsRows(facts))
	lead := trimBlock(notes)
	leadHTML := ""
	if strings.TrimSpace(lead) != "" {
		leadHTML = `<div class="glance-notes">` + renderBlock(lead, sid, used) + `</div>`
	}
	return `<div class="sec lead glance" data-sec="` + Esc(sid) + `" data-kind="intro">` +
		`<div class="sec-tag"><span class="sec-tools">` +
		`<button class="note-btn" type="button" data-for="` + Esc(sid) + `" data-has-note="no"` +
		` aria-label="Add a note on the introduction">&#9998;</button>` +
		`<button class="dec" type="button" data-for="` + Esc(sid) + `" data-decision=""` +
		` aria-label="the introduction: undecided, click to approve">?</button>` +
		`</span></div><h2>At a glance</h2>` + leadHTML + `<table>` + rows.String() + `</table></div>`
}

func factsBox(facts []KV) string {
	return `<div class="sec" data-sec="__meta"><div class="sec-tag"></div>` +
		`<h2>At a glance</h2><table>` + factsRows(facts) + `</table></div>`
}

func BuildDoc(raw, source, slug, generatedAt string, facts []KV) Built {
	doc := parseDoc(raw)
	used := map[string]bool{}
	sourceDisp := strings.ReplaceAll(source, "\\", "/")

	var body []string
	rows := []SectionRow{}

	if showsSomething(doc.Preamble) {
		intro := planSection{ID: Hash("intro "+doc.Title, "s"), Num: "Intro", Name: "", Kind: "intro", Intro: doc.Preamble}
		rows = append(rows, SectionRow{ID: intro.ID, Num: "Intro", Name: "", Kind: "intro"})
		glance := glanceHTML(intro, doc.PreambleLines, used, facts)
		if glance == "" && len(facts) > 0 {
			body = append(body, factsBox(facts))
		}
		if glance != "" {
			body = append(body, glance)
		} else {
			body = append(body, docSectionHTML(intro, used))
		}
	} else if len(facts) > 0 {
		body = append(body, factsBox(facts))
	}

	for _, sec := range doc.Sections {
		body = append(body, docSectionHTML(sec, used))
		rows = append(rows, SectionRow{ID: sec.ID, Num: sec.Num, Name: sec.Name, Kind: sec.Kind})
	}

	footer := "Apply the changes directly in " + sourceDisp + ", then render its review page again with " +
		"review-doc and hand over the link. " +
		"Everything not mentioned stays as it is."

	joined := `<div class="plain">` + joinNonEmpty(body, "\n") + `</div>`
	if slug == "" {
		slug = SlugForPath(source)
	}

	return Built{
		Title:    doc.Title,
		BodyHTML: joined,
		Sections: rows,
		PromptSpec: PromptSpec{
			Header:       `Review of the document "` + doc.Title + `" (` + sourceDisp + `):`,
			Footer:       footer,
			GeneralLabel: "Whole document",
		},
		Actions: DocActions,
		Meta: map[string]any{
			"slug": slug, "kind": "doc", "source": sourceDisp, "generatedAt": generatedAt,
		},
		GeneralPlaceholder: "A note on the whole document, optional",
	}
}
