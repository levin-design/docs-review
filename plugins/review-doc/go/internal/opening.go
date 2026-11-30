package app

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Open a freshly rendered page: in VS Code's built-in browser inside a VS Code
// terminal with the opener extension installed, in the system browser everywhere
// else. Never fails the render.

const extensionID = "levin-design.review-doc-opener"

var openerScheme = "vscode://" + extensionID + "/open?url="

func extensionInstalled() bool {
	custom := os.Getenv("VSCODE_EXTENSIONS")
	home, _ := os.UserHomeDir()
	var roots []string
	if custom != "" {
		roots = []string{custom}
	} else {
		roots = []string{
			filepath.Join(home, ".vscode", "extensions"),
			filepath.Join(home, ".vscode-insiders", "extensions"),
		}
	}
	for _, r := range roots {
		matches, _ := filepath.Glob(filepath.Join(r, extensionID+"-*"))
		if len(matches) > 0 {
			return true
		}
	}
	return false
}

func openInVSCode(target string) bool {
	if os.Getenv("TERM_PROGRAM") != "vscode" || !strings.HasPrefix(target, "http") {
		return false
	}
	code, err := exec.LookPath("code")
	if err != nil || !extensionInstalled() {
		return false
	}
	cmd := exec.Command(code, "--open-url", openerScheme+url.QueryEscape(target))
	cmd.SysProcAttr = detachedProcAttr()
	return cmd.Start() == nil
}

func browserTool() string {
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "windows":
		return ""
	}
	return "xdg-open"
}

func systemOpen(target string) bool {
	tool := browserTool()
	if tool == "" {
		return false
	}
	path, err := exec.LookPath(tool)
	if err != nil {
		return false
	}
	cmd := exec.Command(path, target)
	cmd.SysProcAttr = detachedProcAttr()
	return cmd.Start() == nil
}

func inClaudeDesktop() bool {
	return os.Getenv("CLAUDE_CODE_ENTRYPOINT") == "claude-desktop"
}

// OpenPage answers "claude-desktop", "vscode", "browser", or false.
func OpenPage(target string) any {
	if inClaudeDesktop() && strings.HasPrefix(target, "http") {
		return "claude-desktop"
	}
	if openInVSCode(target) {
		return "vscode"
	}
	if systemOpen(target) {
		return "browser"
	}
	return false
}
