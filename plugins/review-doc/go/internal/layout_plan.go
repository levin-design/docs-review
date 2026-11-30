package app

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Plan Markdown to the five things the shell wants.

var (
	reTask     = regexp.MustCompile(`(?i)^###\s+Task\s+(\d+)\s*[:.]\s*(.+?)\s*$`)
	reH2       = regexp.MustCompile(`^##\s+(.+?)\s*$`)
	reStep     = regexp.MustCompile(`^-\s+\[[ xX]\]\s+(.*)$`)
	reMetaLine = regexp.MustCompile(`^\*\*([A-Za-z][A-Za-z ]*?):\*\*\s*(.*)$`)
	reFenceP   = regexp.MustCompile("^\\s*(```|~~~)")
	reRule     = regexp.MustCompile(`^\s*(-{3,}|\*{3,}|_{3,})\s*$`)
	reBoldLead = regexp.MustCompile(`^\*\*(.+?)\*\*:?\s*`)
	reFenceOp  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	reFenceCl  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})\\s*$")
	reSetext   = regexp.MustCompile(`^ {0,3}(-+|=+)\s*$`)
	reNonSlug  = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	reMdExt    = regexp.MustCompile(`(?i)\.md$`)
)

const agenticBanner = "> **For agentic workers:**"

var editableTags = []string{"p", "h2", "h3", "h4", "td", "th"}

type planStep struct {
	ID, Name, Md string
}

type planSection struct {
	ID, Num, Index, Name, Kind, Intro string
	Steps                             []planStep
	lines                             []string
}

type orderedMeta struct {
	keys []string
	vals map[string][]string
}

func (m *orderedMeta) set(key string, lines []string) {
	if m.vals == nil {
		m.vals = map[string][]string{}
	}
	if _, ok := m.vals[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.vals[key] = lines
}

func (m *orderedMeta) get(key string) []string { return m.vals[key] }

func stripBOM(text string) string {
	return strings.TrimPrefix(text, "\uFEFF")
}

func stripFrontMatter(text string) string {
	if !strings.HasPrefix(text, "---") {
		return text
	}
	parts := strings.Split(text, "\n")
	if strings.TrimSpace(parts[0]) != "---" {
		return text
	}
	for i := 1; i < len(parts); i++ {
		if strings.TrimSpace(parts[i]) == "---" {
			return strings.Join(parts[i+1:], "\n")
		}
	}
	return text
}

func splitSteps(bodyLines []string) (string, []planStep) {
	var intro []string
	var steps [][]string
	var current []string
	inFence := false
	for _, line := range bodyLines {
		if reFenceP.MatchString(line) {
			inFence = !inFence
		}
		var m []string
		if !inFence {
			m = reStep.FindStringSubmatch(line)
		}
		if m != nil {
			if current != nil {
				steps = append(steps, current)
			}
			current = []string{m[1]}
		} else if current != nil {
			current = append(current, line)
		} else {
			intro = append(intro, line)
		}
	}
	if current != nil {
		steps = append(steps, current)
	}

	out := make([]planStep, 0, len(steps))
	for _, chunk := range steps {
		mdText := strings.Trim(strings.Join(chunk, "\n"), "\n")
		name := chunk[0]
		if m := reBoldLead.FindStringSubmatch(chunk[0]); m != nil {
			name = m[1]
		}
		out = append(out, planStep{ID: Hash(mdText, "t"), Name: strings.TrimSpace(name), Md: mdText})
	}
	return strings.Trim(strings.Join(intro, "\n"), "\n"), out
}

// fenceMarks says, for each line, whether it belongs to a fenced code block.
func fenceMarks(lines []string) []bool {
	literal := map[int]bool{}
	for {
		marks := make([]bool, len(lines))
		marker := ""
		start := -1
		for i, line := range lines {
			if marker == "" {
				var m []string
				if !literal[i] {
					m = reFenceOp.FindStringSubmatch(line)
				}
				if m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")) {
					marker = m[1]
					start = i
					marks[i] = true
				}
			} else {
				marks[i] = true
				if c := reFenceCl.FindStringSubmatch(line); c != nil &&
					c[1][0] == marker[0] && len(c[1]) >= len(marker) {
					marker = ""
				}
			}
		}
		if marker == "" {
			return marks
		}
		literal[start] = true
	}
}

// headerBlocks splits header lines into a preamble and ordered {Field: lines}.
func headerBlocks(lines []string, fenced []bool) ([]string, *orderedMeta) {
	preamble := []string{}
	meta := &orderedMeta{}
	last := ""
	inBanner := false

	put := func(line string, code bool) {
		var block []string
		if last == "" {
			block = preamble
		} else {
			block = meta.get(last)
		}
		if !code && reSetext.MatchString(line) && len(block) > 0 && strings.TrimSpace(block[len(block)-1]) != "" {
			block = append(block, "")
		}
		block = append(block, line)
		if last == "" {
			preamble = block
		} else {
			meta.set(last, block)
		}
	}

	for i, line := range lines {
		code := fenced[i]
		if code {
			put(line, true)
			inBanner = false
			continue
		}
		if mm := reMetaLine.FindStringSubmatch(line); mm != nil {
			last = strings.TrimSpace(mm[1])
			inBanner = false
			cur := meta.get(last)
			if len(cur) > 0 {
				cur = append(cur, "")
			}
			cur = append(cur, mm[2])
			meta.set(last, cur)
			continue
		}
		if strings.HasPrefix(line, agenticBanner) {
			inBanner = true
		}
		if inBanner {
			if strings.HasPrefix(line, ">") {
				continue
			}
			inBanner = false
		}
		put(line, false)
	}
	return preamble, meta
}

type parsedPlan struct {
	Title    string
	Sections []planSection
	Meta     *orderedMeta
	Preamble string
}

func parsePlan(raw string) parsedPlan {
	text := strings.ReplaceAll(stripFrontMatter(stripBOM(raw)), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	fenced := fenceMarks(lines)

	hasTitle := false
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			hasTitle = true
			break
		}
		if reTask.MatchString(line) || reH2.MatchString(line) {
			break
		}
	}

	title := ""
	type headerLine struct {
		text string
		code bool
	}
	var header []headerLine
	headerOpen := !hasTitle
	var sections []planSection
	var current *planSection
	plainCount := 0

	closeSec := func() {
		if current == nil {
			return
		}
		body := strings.Trim(strings.Join(current.lines, "\n"), "\n")
		if current.Kind == "task" {
			current.Intro, current.Steps = splitSteps(strings.Split(body, "\n"))
		} else {
			current.Intro, current.Steps = body, nil
		}
		current.lines = nil
		sections = append(sections, *current)
		current = nil
	}

	for i, line := range lines {
		if fenced[i] {
			if current != nil {
				current.lines = append(current.lines, line)
			} else if headerOpen {
				header = append(header, headerLine{line, true})
			}
			continue
		}
		if hasTitle && title == "" && strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(line[2:])
			headerOpen = true
			continue
		}
		if mt := reTask.FindStringSubmatch(line); mt != nil {
			closeSec()
			name := strings.TrimSpace(mt[2])
			current = &planSection{ID: Hash("task "+name, "s"), Num: "Task " + mt[1], Index: mt[1], Name: name, Kind: "task"}
			continue
		}
		if mh := reH2.FindStringSubmatch(line); mh != nil {
			closeSec()
			plainCount++
			name := strings.TrimSpace(mh[1])
			current = &planSection{ID: Hash("sec "+name, "s"), Num: "Section " + itoa(plainCount), Index: itoa(plainCount), Name: name, Kind: "section"}
			continue
		}
		if current != nil {
			current.lines = append(current.lines, line)
			continue
		}
		if !headerOpen {
			continue
		}
		header = append(header, headerLine{line, false})
	}
	closeSec()

	hl := make([]string, len(header))
	hc := make([]bool, len(header))
	for i, h := range header {
		hl[i], hc[i] = h.text, h.code
	}
	preamble, meta := headerBlocks(hl, hc)

	sections = dedupeSections(sections)

	trimmed := &orderedMeta{vals: map[string][]string{}}
	for _, k := range meta.keys {
		trimmed.keys = append(trimmed.keys, k)
		trimmed.vals[k] = []string{trimBlock(meta.vals[k])}
	}

	t := title
	if t == "" {
		t = "Plan"
	}
	return parsedPlan{Title: t, Sections: sections, Meta: trimmed, Preamble: trimBlock(preamble)}
}

func trimBlock(lines []string) string {
	out := append([]string{}, lines...)
	for len(out) > 0 && (strings.TrimSpace(out[0]) == "" || reRule.MatchString(out[0])) {
		out = out[1:]
	}
	for len(out) > 0 && (strings.TrimSpace(out[len(out)-1]) == "" || reRule.MatchString(out[len(out)-1])) {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func dedupeSections(sections []planSection) []planSection {
	seen := map[string]int{}
	for i := range sections {
		id := sections[i].ID
		if n, ok := seen[id]; ok {
			n++
			seen[id] = n
			sections[i].ID = id + "-" + itoa(n)
		} else {
			seen[id] = 0
		}
	}
	return sections
}

// ------------------------------------------------------------------- render

func tagEditables(html, secID string, used map[string]bool) string {
	html, pre := maskPre(html)
	pattern := regexp.MustCompile(`<(` + strings.Join(editableTags, "|") + `|li)((?:\s[^>]*)?)>([^<]*)`)
	counter := 0
	html = pattern.ReplaceAllStringFunc(html, func(m string) string {
		g := pattern.FindStringSubmatch(m)
		if g == nil {
			return m
		}
		counter++
		tagName, rest, after := g[1], g[2], g[3]
		if tagName == "li" && strings.HasPrefix(strings.TrimLeft(after, " \t"), "<p") {
			return m
		}
		lead := strings.TrimSpace(strings.SplitN(after, "<", 2)[0])
		fallback := tagName + itoa(counter)
		return "<" + tagName + rest + editAttrs(secID, lead, fallback, used) + ">" + after
	})
	return unmaskPre(html, pre)
}

func editAttrs(secID, lead, fallback string, used map[string]bool) string {
	text := lead
	if text == "" {
		text = fallback
	}
	eid := uniqueID(Hash(secID+"|"+text, "e"), used)
	return ` data-edit-id="` + eid + `" data-sec="` + secID + `"`
}

func renderBlock(mdText, secID string, used map[string]bool) string {
	html := tagEditables(Md(mdText), secID, used)
	return StampTables(html, mdText, secID, used)
}

func planSectionHTML(sec planSection, used map[string]bool) string {
	var parts []string
	parts = append(parts, `<div class="sec" data-sec="`+Esc(sec.ID)+`" data-kind="`+Esc(sec.Kind)+`">`)
	parts = append(parts, `<div class="sec-tag"><span class="sec-tools">`+
		`<button class="note-btn" type="button" data-for="`+Esc(sec.ID)+`" data-has-note="no"`+
		` aria-label="Add a note on `+Esc(sec.Name)+`">&#9998;</button>`+
		`<button class="dec" type="button" data-for="`+Esc(sec.ID)+`" data-decision=""`+
		` aria-label="`+Esc(sec.Name)+`: undecided, click to approve">?</button>`+
		`</span></div>`)
	parts = append(parts, `<h2 data-edit-id="`+Esc(Hash(sec.ID+"|heading", "e"))+`" data-sec="`+Esc(sec.ID)+`">`+Esc(sec.Name)+`</h2>`)

	if intro := renderBlock(sec.Intro, sec.ID, used); intro != "" {
		parts = append(parts, intro)
	}
	for _, step := range sec.Steps {
		body := renderBlock(step.Md, sec.ID, used)
		parts = append(parts, `<div class="step" data-step="`+Esc(step.ID)+`" data-decision="">`+
			`<button class="dec" type="button" data-for="`+Esc(step.ID)+`" data-decision="" `+
			`aria-label="`+Esc(step.Name)+`: undecided, click to approve">?</button>`+
			`<div class="step-body">`+body+`</div></div>`)
	}
	parts = append(parts, "</div>")
	return strings.Join(parts, "\n")
}

func cellHTML(text string) string {
	html := strings.TrimSpace(Md(text))
	if strings.HasPrefix(html, "<p>") && strings.HasSuffix(html, "</p>") && strings.Count(html, "<p>") == 1 {
		return html[3 : len(html)-4]
	}
	return html
}

func planMetaHTML(plan parsedPlan, facts []KV) string {
	notes := plan.Preamble
	if len(plan.Meta.keys) == 0 && notes == "" && len(facts) == 0 {
		return ""
	}
	var rows strings.Builder
	for _, k := range plan.Meta.keys {
		rows.WriteString("<tr><th>" + Esc(k) + "</th><td>" + cellHTML(plan.Meta.vals[k][0]) + "</td></tr>")
	}
	rows.WriteString(factsRows(facts))
	table := ""
	if rows.Len() > 0 {
		table = "<table>" + rows.String() + "</table>"
	}
	lead := ""
	if notes != "" {
		lead = `<div class="glance-notes">` + Md(notes) + `</div>`
	}
	return `<div class="sec" data-sec="__meta"><div class="sec-tag"></div>` +
		`<h2>At a glance</h2>` + lead + table + `</div>`
}

func SlugFor(source string) string {
	base := filepath.Base(source)
	if base == "" {
		base = "plan"
	}
	base = reMdExt.ReplaceAllString(base, "")
	base = reNonSlug.ReplaceAllString(base, "-")
	base = strings.Trim(base, "-._")
	base = strings.ToLower(base)
	if base == "" {
		return "plan"
	}
	return base
}

func BuildPlan(raw, source, slug, generatedAt string, facts []KV) Built {
	plan := parsePlan(raw)
	used := map[string]bool{}

	body := []string{planMetaHTML(plan, facts)}
	rows := []SectionRow{}
	for _, sec := range plan.Sections {
		body = append(body, planSectionHTML(sec, used))
		steps := []StepRow{}
		for _, st := range sec.Steps {
			steps = append(steps, StepRow{ID: st.ID, Name: st.Name})
		}
		rows = append(rows, SectionRow{ID: sec.ID, Num: sec.Num, Name: sec.Name, Kind: sec.Kind, Steps: steps})
	}

	sourceDisp := strings.ReplaceAll(source, "\\", "/")
	footer := "Apply the changes directly in " + sourceDisp + ", then render its review page again with " +
		"review-doc and hand over the link. " +
		"Everything not mentioned stays as it is. Steps marked DECLINE are dropped from the plan."

	joined := `<div class="plain">` + joinNonEmpty(body, "\n") + `</div>`
	if slug == "" {
		slug = SlugFor(source)
	}

	return Built{
		Title:    plan.Title,
		BodyHTML: joined,
		Sections: rows,
		PromptSpec: PromptSpec{
			Header: `Review of the plan "` + plan.Title + `" (` + sourceDisp + `):`,
			Footer: footer,
		},
		Actions: PlanActions,
		Meta: map[string]any{
			"slug": slug, "kind": "plan", "source": sourceDisp, "generatedAt": generatedAt,
		},
	}
}

func joinNonEmpty(parts []string, sep string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
