package app

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// PostToolUse hook (Write|Edit): turns a plan Markdown file into its review page.
// Fails soft in every branch and always exits 0.

var rePlanPath = regexp.MustCompile(`(?i)/\.claude/plans/(.+\.md)$`)

// PlanPathOf is the absolute path of a plan this hook renders, or "".
func PlanPathOf(filePath, cwd string) string {
	if strings.TrimSpace(filePath) == "" {
		return ""
	}
	p := filePath
	if !filepath.IsAbs(p) {
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		p = filepath.Join(cwd, p)
	}
	p, _ = filepath.Abs(p)
	norm := strings.ReplaceAll(p, "\\", "/")
	m := rePlanPath.FindStringSubmatch(norm)
	if m == nil {
		return ""
	}
	dirs := strings.Split(m[1], "/")
	for _, d := range dirs[:len(dirs)-1] {
		if strings.ToLower(d) == "archive" {
			return ""
		}
	}
	if info, err := os.Stat(p); err != nil || info.IsDir() {
		return ""
	}
	return p
}

func hookContextFor(result Result, staleHours int) string {
	if !result.New {
		return strings.Join([]string{
			"The review page for this plan was rebuilt with the change. If the user has " +
				"not seen it yet, give them both lines, each alone on its own line:",
			result.URL,
			result.Path,
		}, "\n")
	}
	opened := ""
	switch result.Opened {
	case "vscode":
		opened = " and opened in VS Code's built-in browser"
	case "browser":
		opened = " and opened in the browser"
	case "claude-desktop":
		opened = " for the Claude desktop app. Open the url in the app's built-in browser " +
			"pane (the preview tool with a url) before you answer"
	}
	plural := "s"
	if result.Sections == 1 {
		plural = ""
	}
	lines := []string{
		"A review page for this plan was generated automatically" + opened + ". Give the user BOTH of " +
			"these, each alone on its own line, and tell them they can comment on any passage, " +
			"rewrite text in place, and approve or decline individual sections and steps, then " +
			"finish with Approve, Decline or Request changes, which copies the answer so they " +
			"can paste it back:",
		result.URL,
		result.Path,
		"It covers " + itoa(result.Sections) + " section" + plural + ". What they paste is the answer; there is no file to read. " +
			"The page is deleted " + itoa(staleHours) + " hours after its last build.",
	}
	if !result.Server {
		note := result.ServerNote
		if note == "" {
			note = "no reason given"
		}
		lines = append(lines, "The review server is not running ("+note+"), so the link opens the page as a "+
			"file. Comments and the answer still work; settings need /review-doc:settings.")
	}
	if result.OfferExtension {
		exe, _ := os.Executable()
		cmd := `"` + exe + `" extension`
		lines = append(lines, "Once the plan is settled, ask the user once whether review pages should "+
			"open inside VS Code's built-in browser, through a small extension from "+
			"the plugin's GitHub release. On yes run: "+cmd+" install. On no run: "+cmd+
			" decline. Either answer is recorded, so do not ask again.")
	}
	return strings.Join(lines, "\n")
}

func hookFailure(code int, said string) string {
	if len(said) > 600 {
		said = said[:600]
	}
	return "The plan review page could not be generated (exit " + itoa(code) + "). The plan Markdown is " +
		"unaffected. Tell the user the link is unavailable this time; do not retry " +
		"silently. Renderer said: " + said
}

// HandleHookPayload answers the additionalContext text for one hook payload, or "".
func HandleHookPayload(payload map[string]any, home string) string {
	toolInput, ok := payload["tool_input"].(map[string]any)
	if !ok {
		return ""
	}
	cwd, _ := payload["cwd"].(string)
	fp, _ := toolInput["file_path"].(string)
	path := PlanPathOf(fp, cwd)
	if path == "" {
		return ""
	}
	cfg := LoadSettings(home)
	if !cfg.Kinds["plan"] {
		return ""
	}
	result, err := BuildPage("plan", path, "", "", home)
	if err != nil {
		if de, ok := err.(*DisabledError); ok && de.Setting != "" {
			return ""
		}
		return hookFailure(1, err.Error())
	}
	if port, _ := EnsureServer(home, 3*time.Second, false); port != 0 {
		result.URL = "http://127.0.0.1:" + itoa(port) + "/review/" + result.Slug + ".html"
		result.Server = true
	}
	if result.New && os.Getenv("REVIEW_DOC_NO_OPEN") == "" && cfg.AutoOpen {
		result.Opened = OpenPage(result.URL)
	}
	if result.New {
		result.OfferExtension = ShouldOfferExtension(home)
	}
	return hookContextFor(result, cfg.StaleHours)
}

// RunHookRenderPlan reads one payload from stdin and writes the hook JSON.
func RunHookRenderPlan() int {
	raw, _ := io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
	if strings.TrimSpace(string(raw)) == "" {
		return 0
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return 0
	}
	text := HandleHookPayload(payload, "")
	if text == "" {
		return 0
	}
	out := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "PostToolUse",
			"additionalContext": text,
		},
	}
	data, _ := json.Marshal(out)
	_, _ = os.Stdout.Write(append(data, '\n'))
	return 0
}
