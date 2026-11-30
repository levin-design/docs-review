package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The credit line's links.
const (
	RepoURL    = "https://github.com/levin-design/docs-review"
	LicenseURL = RepoURL + "/blob/main/LICENSE"
	LoopCls    = "ico-loop"
)

type Action struct {
	Verdict string `json:"verdict"`
	Icon    string `json:"icon,omitempty"`
	IconCls string `json:"icon_cls,omitempty"`
	Label   string `json:"label"`
	Cls     string `json:"cls,omitempty"`
	Tip     string `json:"tip,omitempty"`
	Line    string `json:"line,omitempty"`
	Bare    string `json:"bare,omitempty"`
}

type PromptSpec struct {
	Header       string `json:"header"`
	Footer       string `json:"footer"`
	GeneralLabel string `json:"generalLabel"`
}

type StepRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SectionRow struct {
	ID    string    `json:"id"`
	Num   string    `json:"num"`
	Name  string    `json:"name"`
	Kind  string    `json:"kind"`
	Steps []StepRow `json:"steps"`
}

// Built is what a layout produces: everything the shell needs and nothing it doesn't.
type Built struct {
	Title              string
	BodyHTML           string
	Sections           []SectionRow
	PromptSpec         PromptSpec
	Actions            []Action
	Meta               map[string]any
	Select             string
	GeneralPlaceholder string
	Scripts            []string
	Modes              []string
}

// PlanActions is a plan's three ways of finishing.
var PlanActions = []Action{
	{
		Verdict: "approve", Icon: "✓", Label: "Approve", Cls: "approve",
		Tip: "Approve the plan and copy the prompt for Claude",
		Line: "VERDICT: approved. Build it, applying anything marked below. " +
			"No second review needed, go straight to work.",
		Bare: "VERDICT: approved. Build it as written. " +
			"No second review needed, go straight to work.",
	},
	{
		Verdict: "decline", Icon: "✗", Label: "Decline", Cls: "decline",
		Tip: "Reject the approach and copy the prompt for Claude",
		Line: "VERDICT: declined. Do not build this and do not patch it. " +
			"Rethink the approach and come back with a different one.",
	},
	{
		Verdict: "changes", Icon: "", IconCls: LoopCls, Label: "Request changes", Cls: "changes",
		Tip: "Ask for a revised plan and copy the prompt for Claude",
		Line: "VERDICT: revise and re-present. Apply everything below and regenerate the " +
			"page; the open page reloads by itself. Do not start building until I have " +
			"seen the revision.",
	},
}

const pageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>__TITLE__</title>
<style>
__CSS__
</style>
</head>
<body class="mode-comment prompt-hidden__TOCCLASS__">
<header>
  <span class="eyebrow" data-kind="__PILL__">__KIND__</span>
  <span class="doc-title">__SHORT__</span>
  <div class="spacer"></div>
  <div class="controls-slot"><div class="controls">
  __TOCBUTTON__
__EXTRA__
  <div class="counters" role="group" aria-label="Jump through your feedback">
    <button class="counter" data-kind="comments" type="button" disabled><svg class="ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 3.5h10a1.2 1.2 0 0 1 1.2 1.2v5.1a1.2 1.2 0 0 1-1.2 1.2H7.2L4.4 13.4V11H3a1.2 1.2 0 0 1-1.2-1.2V4.7A1.2 1.2 0 0 1 3 3.5z"/></svg><span class="num">0</span></button>
    <button class="counter" data-kind="edits" type="button" disabled><svg class="ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M10.6 2.6l2.8 2.8-7.9 7.9H2.7v-2.8z"/><path d="M9.1 4.1l2.8 2.8"/></svg><span class="num">0</span></button>
    <button class="counter" data-kind="all" type="button" disabled><svg class="ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M3.6 14.2V2.4"/><path d="M3.6 2.9h8.6l-2 2.9 2 2.9H3.6"/></svg><span class="num">0</span></button>
  </div>
  <button class="iconbtn" id="cycle-scope" type="button" hidden data-scope="current"
          data-tip="Stepping through this round" aria-label="Stepping through this round, click to change">
    <svg class="ico sc-current" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="4"/></svg>
    <svg class="ico sc-previous" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="2.6"/><circle cx="8" cy="8" r="5.6"/></svg>
    <svg class="ico sc-all" viewBox="0 0 16 16" aria-hidden="true"><circle cx="6.2" cy="8" r="4"/><circle cx="9.8" cy="8" r="4"/></svg>
  </button>
  __MODES__
  <div class="history">
    <button class="iconbtn" id="undo" type="button" data-tip="Undo (Ctrl+Z)" aria-label="Undo">&#8630;</button>
    <button class="iconbtn" id="redo" type="button" data-tip="Redo (Ctrl+Y)" aria-label="Redo">&#8631;</button>
    <button class="iconbtn" id="reset" type="button"
            data-tip="Clear every comment, rewrite, decision and earlier round. Ctrl+Z brings it back."
            aria-label="Reset the review"><span class="ico-reset" aria-hidden="true"></span></button>
  </div>
  </div></div>
</header>
<div id="stale" class="stale" role="status" hidden>
  <span>The source has changed since this page was built.</span>
  <button type="button" class="btn small" id="stale-reload">Reload</button>
</div>
<div id="orphans" class="orphans" hidden></div>
<main>
  __TOC__
  <div id="doc">
__BODY__
__CREDIT__
  </div>
</main>
__TOCSCRIM__
<footer>
  <div class="prompt-row">
    <pre id="prompt" class="is-empty"></pre>
  </div>
  <div class="verdict-row">
    <button class="iconbtn toggle" id="t-prompt" type="button" aria-expanded="false"
            aria-controls="prompt" data-tip="Show prompt">&#9652;</button>
    <input id="general" class="general" type="text"
           placeholder="__GENERAL__" aria-label="__GENERAL__"
           data-tip="A note on the whole thing rather than one passage. It goes at the top of the prompt">
    <span id="status"><span class="status-text"></span></span>
    <div class="verdicts" role="group" aria-label="Finish the review">
__ACTIONS__
    </div>
  </div>
</footer>
<div id="finish" class="finish" hidden>
  <div class="finish-backdrop"></div>
  <div class="finish-box" role="dialog" aria-modal="true" aria-labelledby="finish-title"
       aria-describedby="finish-text">
    <div class="finish-icons" aria-hidden="true">
      <svg class="finish-ico fi-approve" viewBox="0 0 40 40"><circle class="fi-ring" cx="20" cy="20" r="17" pathLength="1"/><path class="fi-mark" d="M12.5 20.5l5 5 10-11" pathLength="1"/></svg>
      <svg class="finish-ico fi-decline" viewBox="0 0 40 40"><circle class="fi-ring" cx="20" cy="20" r="17" pathLength="1"/><path class="fi-mark" d="M14 14l12 12" pathLength="1"/><path class="fi-mark fi-mark2" d="M26 14l-12 12" pathLength="1"/></svg>
      <div class="finish-ico fi-changes robot-stage"></div>
    </div>
    <p class="robot-caption" aria-hidden="true"></p>
    <h2 id="finish-title"><span class="finish-title-text"></span></h2>
    <p id="finish-text"></p>
    <div class="finish-actions">
      <button type="button" class="finish-recopy" id="finish-recopy"
              data-tip="Copy the same prompt to the clipboard again">Copy prompt again</button>
      <button type="button" class="btn" id="finish-cancel" data-tip="Go back to edit">Cancel</button>
      <button type="button" class="btn primary" id="finish-close" data-tip="Close this page"
              data-label="Confirm"><span class="lbl">Close page</span></button>
    </div>
  </div>
</div>
<script>
window.PRESENTER_DATA = __DATA__;
</script>
<script>
__JS__
</script>
</body>
</html>
`

func esc(s string) string { return Esc(s) }

func asset(name string) string {
	data, err := os.ReadFile(filepath.Join(AssetsDir(), name))
	if err != nil {
		return ""
	}
	return string(data)
}

func actionHTML(actions []Action) string {
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		cls := "ico"
		if a.Icon == "✎" {
			cls = "ico ico-pen"
		}
		if a.IconCls != "" {
			cls += " " + a.IconCls
		}
		out = append(out, fmt.Sprintf(
			`      <button class="chip verdict %s" data-verdict="%s" type="button" aria-pressed="false" data-tip="%s" data-tip-base="%s"><span class="%s" aria-hidden="true">%s</span> %s</button>`,
			esc(a.Cls), esc(a.Verdict), esc(a.Tip), esc(a.Tip), cls, esc(a.Icon), esc(a.Label)))
	}
	return strings.Join(out, "\n")
}

func tocEntries(sections []SectionRow, kind string) []SectionRow {
	if kind != "doc" && kind != "plan" {
		return nil
	}
	var entries []SectionRow
	for _, s := range sections {
		if s.Name != "" && s.Kind != "intro" {
			entries = append(entries, s)
		}
	}
	if len(entries) < 2 {
		return nil
	}
	return entries
}

func tocHTML(entries []SectionRow) string {
	if len(entries) == 0 {
		return ""
	}
	var items []string
	for _, s := range entries {
		class := "toc-item"
		if s.Kind == "sub" {
			class += " sub"
		}
		items = append(items, `<li><button class="`+class+`" type="button" data-sec="`+esc(s.ID)+`">`+esc(s.Name)+`</button></li>`)
	}
	return `<nav id="toc" class="toc" aria-label="Contents">
    <div class="toc-head"><span class="toc-title">Contents</span><button class="toc-close" id="toc-close" type="button" aria-label="Close contents" data-tip="Close contents">&times;</button></div>
    <ol class="toc-list">` + strings.Join(items, "") + `</ol>
  </nav>`
}

func tocButtonHTML(entries []SectionRow) string {
	if len(entries) == 0 {
		return ""
	}
	return `<button class="iconbtn" id="toc-toggle" type="button" aria-controls="toc"
          aria-expanded="true" data-tip="Contents" aria-label="Contents">
    <svg class="ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4h10M3 8h10M3 12h7"/></svg>
  </button>`
}

func tocScrimHTML(entries []SectionRow) string {
	if len(entries) == 0 {
		return ""
	}
	return `<div id="toc-scrim" class="toc-scrim" hidden></div>`
}

var eyebrowLabel = map[string]string{
	"doc": "MD", "html": "HTML", "plan": "PLAN", "options": "CHOICE", "explain": "CHOICE",
}

var pillKind = map[string]string{
	"doc": "md", "html": "html", "plan": "plan", "options": "choice", "explain": "choice",
}

var modeLabel = map[string]string{"use": "Use", "comment": "Comment", "edit": "Edit text"}

var mdTips = map[string]string{
	"comment": "Select any passage to comment on it",
	"edit":    "Click into the text and rewrite it in place",
}

var htmlTips = map[string]string{
	"use":     "Use the page as a visitor would: links, menus and forms work",
	"comment": "Select any text to comment on it",
	"edit":    "Click a piece of text and rewrite it in place",
}

func modesHTML(modes []string) string {
	three := len(modes) == 3
	tips := mdTips
	if three {
		tips = htmlTips
	}
	class := "modes"
	if three {
		class = "modes three"
	}
	out := []string{`<div class="` + class + `" role="group" aria-label="Review mode">`}
	for _, m := range modes {
		pressed := "false"
		if m == "comment" {
			pressed = "true"
		}
		out = append(out, fmt.Sprintf(`    <button type="button" data-mode="%s" data-label="%s" aria-pressed="%s"
            data-tip="%s">%s</button>`, m, modeLabel[m], pressed, tips[m], modeLabel[m]))
	}
	out = append(out, "  </div>")
	return strings.Join(out, "\n")
}

func creditHTML(version string) string {
	ver := ""
	if version != "" {
		ver = ` <span class="credit-version">v.` + esc(version) + `</span>`
	}
	link := `<a class="credit-seg" href="%s" target="_blank" rel="noopener">%s</a>`
	parts := []string{
		`<span class="credit-seg">/review-doc skills` + ver + ` by Filip Muszyński</span>`,
		fmt.Sprintf(link, LicenseURL, "MIT License"),
		fmt.Sprintf(link, RepoURL, "GitHub"),
		`<button type="button" class="credit-seg credit-settings credit-tail" id="open-settings" aria-haspopup="dialog" data-tip="Settings for every review page"><svg class="credit-gear" viewBox="0 0 16 16" aria-hidden="true"><path d="M12.82 6.05L14.77 6.68L14.77 9.32L12.82 9.95L12.79 10.03L13.72 11.86L11.86 13.72L10.03 12.79L9.95 12.82L9.32 14.77L6.68 14.77L6.05 12.82L5.97 12.79L4.14 13.72L2.28 11.86L3.21 10.03L3.18 9.95L1.23 9.32L1.23 6.68L3.18 6.05L3.21 5.97L2.28 4.14L4.14 2.28L5.97 3.21L6.05 3.18L6.68 1.23L9.32 1.23L9.95 3.18L10.03 3.21L11.86 2.28L13.72 4.14L12.79 5.97Z"/><circle cx="8" cy="8" r="2.2"/></svg> Settings</button>`,
	}
	return `<div class="credit"><span class="credit-capsule">` + strings.Join(parts, "") + `</span></div>`
}

var reTitleTail = regexp.MustCompile(`(?i)(?:[\s:,-]+)(implementation\s+plan|design\s+doc(?:ument)?|plan|design|spec(?:ification)?|report|review)\s*$`)

// ShortTitle is a header-sized version of the document title.
func ShortTitle(title string, cap int) string {
	text := strings.TrimSpace(reSpace.ReplaceAllString(title, " "))
	trimmed := strings.TrimSpace(reTitleTail.ReplaceAllString(text, ""))
	if trimmed == "" {
		trimmed = text
	}
	out := trimmed
	r := []rune(out)
	if len(r) > cap {
		out = strings.TrimRight(string(r[:cap-1]), " ") + "…"
	}
	return out
}

var rePlaceholder = regexp.MustCompile(`__(MODES|EXTRA|CREDIT|CSS|DATA|JS|BODY|ACTIONS|GENERAL|PILL|KIND|SHORT|TITLE|TOC|TOCBUTTON|TOCSCRIM|TOCCLASS)__`)

type pageData struct {
	Sections []SectionRow                 `json:"sections"`
	Prompt   PromptSpec                   `json:"prompt"`
	Meta     map[string]any               `json:"meta"`
	Actions  []Action                     `json:"actions"`
	Select   string                       `json:"select"`
	Language string                       `json:"language"`
	I18n     map[string]map[string]string `json:"i18n"`
}

func extraControlsHTML(language string) string {
	// The language button shows the language it switches to.
	langLabel := "中文"
	langAria := "切换到中文"
	if language == "zh" {
		langLabel = "EN"
		langAria = "Switch to English"
	}
	return `  <button class="iconbtn langbtn" id="cycle-lang" type="button" data-tip="Language: English or 中文" aria-label="` + langAria + `">` + langLabel + `</button>
  <button class="iconbtn themebtn" id="cycle-theme" type="button" data-tip="Light or dark theme" aria-label="Toggle theme">
    <svg class="ico th-sun" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="3.2"/><path d="M8 1.2v2M8 12.8v2M1.2 8h2M12.8 8h2M3.2 3.2l1.4 1.4M11.4 11.4l1.4 1.4M12.8 3.2l-1.4 1.4M4.6 11.4l-1.4 1.4"/></svg>
    <svg class="ico th-moon" viewBox="0 0 16 16" aria-hidden="true"><path d="M13.4 9.6A5.8 5.8 0 0 1 6.4 2.6a5.8 5.8 0 1 0 7 7z"/></svg>
  </button>`
}

// Render is the one page template: chrome, state, transport.
func Render(built Built, language string) (string, error) {
	if language == "" {
		language = "auto"
	}
	resolved := language
	if resolved == "auto" {
		resolved = "en"
	}
	data := pageData{
		Sections: built.Sections,
		Prompt:   built.PromptSpec,
		Meta:     built.Meta,
		Actions:  built.Actions,
		Select:   built.Select,
		Language: language,
		I18n:     map[string]map[string]string{"en": {}, "zh": zhDictionary},
	}
	if data.Sections == nil {
		data.Sections = []SectionRow{}
	}
	if data.Meta == nil {
		data.Meta = map[string]any{}
	}
	if data.Select == "" {
		data.Select = "one"
	}
	if data.Prompt.Header == "" {
		data.Prompt.Header = "Feedback:"
	}
	if data.Prompt.GeneralLabel == "" {
		data.Prompt.GeneralLabel = "Whole plan"
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	js := asset("shell.js")
	for _, name := range built.Scripts {
		js += "\n</script>\n<script>\n" + asset(name)
	}
	if strings.Contains(built.BodyHTML, `class="mermaid"`) {
		js += "\n</script>\n<script>\n" + mermaidBootJS
	}
	kind, _ := built.Meta["kind"].(string)
	version, _ := built.Meta["version"].(string)
	toc := tocEntries(built.Sections, kind)

	values := map[string]string{
		"MODES":     modesHTML(defaultModes(built.Modes)),
		"EXTRA":     extraControlsHTML(resolved),
		"CREDIT":    creditHTML(version),
		"CSS":       asset("shell.css"),
		"DATA":      string(raw),
		"JS":        js,
		"BODY":      built.BodyHTML,
		"ACTIONS":   actionHTML(defaultActions(built.Actions)),
		"GENERAL":   esc(defaultGeneral(built.GeneralPlaceholder)),
		"PILL":      esc(pillKind[kind]),
		"KIND":      esc(eyebrowLabelOr(kind)),
		"TOC":       tocHTML(toc),
		"TOCBUTTON": tocButtonHTML(toc),
		"TOCSCRIM":  tocScrimHTML(toc),
		"TOCCLASS":  tocClass(toc),
		"SHORT":     esc(ShortTitle(built.Title, 400)),
		"TITLE":     esc(built.Title),
	}
	return rePlaceholder.ReplaceAllStringFunc(pageTemplate, func(m string) string {
		key := m[2 : len(m)-2]
		return values[key]
	}), nil
}

func defaultModes(modes []string) []string {
	if len(modes) == 0 {
		return []string{"comment", "edit"}
	}
	return modes
}

func defaultActions(actions []Action) []Action {
	if actions == nil {
		return PlanActions
	}
	return actions
}

func defaultGeneral(g string) string {
	if g == "" {
		return "A note on the whole plan, optional"
	}
	return g
}

func eyebrowLabelOr(kind string) string {
	if v, ok := eyebrowLabel[kind]; ok {
		return v
	}
	return kind
}

func tocClass(entries []SectionRow) string {
	if len(entries) > 0 {
		return " has-toc"
	}
	return ""
}

// WritePage writes through a uniquely named temp file and renames, so a reader
// never sees half a page.
func WritePage(path, html string) (string, error) {
	dir := filepath.Dir(path)
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	tmp, err := os.CreateTemp(dir, ".page-*.tmp")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.WriteString(html); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return path, Replace(name, path)
}

// mermaidBootJS renders the diagrams once the page's own DOM exists. The
// library is served by the review server, never a CDN: nothing leaves the
// machine. On a file:// page the script simply fails to load and each block
// keeps its source, which is also what a syntax error leaves behind — the
// pre.mermaid element only holds an SVG after a successful run.
const mermaidBootJS = `(function () {
  var blocks = document.querySelectorAll("pre.mermaid");
  if (!blocks.length) return;
  function boot() {
    if (!window.mermaid) return;
    try {
      window.mermaid.initialize({
        startOnLoad: false,
        securityLevel: "strict",
        theme: "neutral",
        flowchart: { htmlLabels: true, useMaxWidth: true }
      });
      window.mermaid.run({ querySelector: "pre.mermaid" }).catch(function (err) {
        if (window.console) console.warn("review-doc: mermaid render failed", err);
      });
    } catch (err) {
      if (window.console) console.warn("review-doc: mermaid init failed", err);
    }
  }
  if (window.mermaid) { boot(); return; }
  var s = document.createElement("script");
  s.src = "/__review-doc/mermaid.min.js";
  s.onload = boot;
  s.onerror = function () { /* source stays visible */ };
  document.head.appendChild(s);
})();`
