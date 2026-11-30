package app

import (
	"regexp"
	"strings"
)

// Option and explainer screens.

var reFrontKey = regexp.MustCompile(`^([A-Za-z][A-Za-z_-]*)\s*:\s*(.*)$`)

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

const copyIcon = "❐"

var screenKinds = map[string]bool{"options": true, "explain": true}

var screenActions = map[string][]Action{
	"options": {{
		Verdict: "", Icon: copyIcon, Label: "Copy answer",
		Tip: "Copy your choice as a prompt for Claude", Cls: "primary", Line: "",
	}},
	"explain": {{
		Verdict: "", Icon: copyIcon, Label: "Copy questions",
		Tip: "Copy your questions as a prompt for Claude", Cls: "primary", Line: "",
	}},
}

type parsedScreen struct {
	Kind     string
	Title    string
	Select   string
	Preamble string
	Sections []planSection
}

func parseScreen(raw string) parsedScreen {
	text := strings.ReplaceAll(stripBOM(raw), "\r\n", "\n")
	meta := map[string]string{}
	body := text

	if strings.HasPrefix(text, "---") {
		lines := strings.Split(text, "\n")
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				for _, line := range lines[1:i] {
					if m := reFrontKey.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
						meta[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
					}
				}
				body = strings.Join(lines[i+1:], "\n")
				break
			}
		}
	}

	kind := strings.ToLower(meta["kind"])
	if !screenKinds[kind] {
		kind = "explain"
	}
	selectMode := strings.ToLower(meta["select"])
	if selectMode != "one" && selectMode != "many" {
		selectMode = "one"
	}

	var sections []planSection
	var current *planSection
	var preamble []string
	count := 0

	closeSec := func() {
		if current != nil {
			current.Intro = strings.Trim(strings.Join(current.lines, "\n"), "\n")
			current.Steps = nil
			current.lines = nil
			sections = append(sections, *current)
			current = nil
		}
	}

	for _, line := range strings.Split(body, "\n") {
		if m := reH2.FindStringSubmatch(line); m != nil {
			closeSec()
			count++
			name := strings.TrimSpace(m[1])
			num := "Section " + itoa(count)
			secKind := "section"
			if kind == "options" {
				num = "Option " + string(letters[(count-1)%len(letters)])
				secKind = "card"
			}
			current = &planSection{ID: Hash(kind+" "+name, "s"), Num: num, Name: name, Kind: secKind}
			continue
		}
		if current != nil {
			current.lines = append(current.lines, line)
		} else {
			preamble = append(preamble, line)
		}
	}
	closeSec()

	sections = dedupeSections(sections)

	title := meta["title"]
	if title == "" {
		title = "Screen"
	}
	return parsedScreen{
		Kind: kind, Title: title, Select: selectMode,
		Preamble: strings.Trim(strings.Join(preamble, "\n"), "\n"),
		Sections: sections,
	}
}

func cardHTML(sec planSection, used map[string]bool, selectMode string) string {
	role := "radio"
	if selectMode != "one" {
		role = "checkbox"
	}
	letter := sec.Num
	if fields := strings.Fields(sec.Num); len(fields) > 0 {
		letter = fields[len(fields)-1]
	}
	return `<div class="sec card" data-sec="` + Esc(sec.ID) + `" data-choice="` + Esc(sec.ID) + `">` +
		`<div class="sec-tag pick-row" data-pick="` + Esc(sec.ID) + `">` +
		`<span class="card-title">` + Esc(letter) + ` &middot; ` + Esc(sec.Name) + `</span>` +
		`<span class="sec-tools">` +
		`<button class="pick" type="button" data-choice="` + Esc(sec.ID) + `" role="` + role + `"` +
		` aria-checked="false" aria-label="Choose ` + Esc(sec.Name) + `"></button>` +
		`</span></div>` + tagEditables(Md(sec.Intro), sec.ID, used) + `</div>`
}

func screenSectionHTML(sec planSection, used map[string]bool) string {
	return `<div class="sec" data-sec="` + Esc(sec.ID) + `">` +
		`<div class="sec-tag"></div>` +
		`<h2 data-edit-id="` + Esc(Hash(sec.ID+"|heading", "e")) + `" data-sec="` + Esc(sec.ID) + `">` + Esc(sec.Name) + `</h2>` +
		tagEditables(Md(sec.Intro), sec.ID, used) + `</div>`
}

func BuildScreen(raw, source, slug, generatedAt string) Built {
	screen := parseScreen(raw)
	used := map[string]bool{}
	kind := screen.Kind
	sourceDisp := strings.ReplaceAll(source, "\\", "/")

	var rows []SectionRow
	var parts []string
	lead := ""

	if strings.TrimSpace(screen.Preamble) != "" {
		introID := Hash("intro "+screen.Title, "s")
		rows = append(rows, SectionRow{ID: introID, Num: "Intro", Name: "", Kind: "intro"})
		lead = `<div class="sec lead" data-sec="` + Esc(introID) + `">` +
			`<div class="sec-tag"></div>` + tagEditables(Md(screen.Preamble), introID, used) + `</div>`
	}

	for _, sec := range screen.Sections {
		rows = append(rows, SectionRow{ID: sec.ID, Num: sec.Num, Name: sec.Name, Kind: sec.Kind})
		if kind == "options" {
			parts = append(parts, cardHTML(sec, used, screen.Select))
		} else {
			parts = append(parts, screenSectionHTML(sec, used))
		}
	}

	var body, header, footer, general string
	if kind == "options" {
		body = `<div class="plain">` + lead + `<div class="cards" data-select="` + Esc(screen.Select) + `">` +
			strings.Join(parts, "") + `</div></div>`
		header = `Answer to "` + screen.Title + `" (` + sourceDisp + `):`
		footer = "Take the choice above as the decision and carry on. " +
			"If nothing was chosen, the note explains why none of them fit."
		if screen.Select == "one" {
			general = "Anything the options do not cover"
		} else {
			general = "Anything to add"
		}
	} else {
		body = `<div class="plain">` + lead + strings.Join(parts, "") + `</div>`
		header = `Questions on "` + screen.Title + `" (` + sourceDisp + `):`
		footer = "Answer each of these. They are the parts that did not land, " +
			"so treat them as gaps in the explanation rather than as objections."
		general = "Anything else that did not land"
	}

	if slug == "" {
		slug = SlugFor(source)
	}

	return Built{
		Title:    screen.Title,
		BodyHTML: body,
		Sections: rows,
		PromptSpec: PromptSpec{
			Header: header, Footer: footer,
		},
		Meta: map[string]any{
			"slug": slug, "kind": kind, "source": sourceDisp, "generatedAt": generatedAt,
		},
		Actions:            screenActions[kind],
		Select:             screen.Select,
		GeneralPlaceholder: general,
	}
}
