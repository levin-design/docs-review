package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The VS Code opener extension: whether to offer it, and installing it.

const releaseURLFmt = "https://github.com/levin-design/docs-review/releases/download/v%s/review-doc-opener.vsix"
const reloadHint = "New review pages open in VS Code's built-in browser. If one still opens in " +
	"the system browser, run Developer: Reload Window once."

type ExtensionStatus struct {
	VSCodeTerminal bool `json:"vscodeTerminal"`
	Code           bool `json:"code"`
	Installed      bool `json:"installed"`
	Asked          bool `json:"asked"`
	Offer          bool `json:"offer"`
}

func ExtensionStatusFor(home string) ExtensionStatus {
	_, codeErr := exec.LookPath("code")
	installed := extensionInstalled()
	asked := LoadSettings(home).VSCodeAsked
	st := ExtensionStatus{
		VSCodeTerminal: os.Getenv("TERM_PROGRAM") == "vscode",
		Code:           codeErr == nil,
		Installed:      installed,
		Asked:          asked,
	}
	st.Offer = st.VSCodeTerminal && st.Code && !installed && !asked
	return st
}

func ShouldOfferExtension(home string) bool { return ExtensionStatusFor(home).Offer }

func markAsked(home string) {
	cfg := LoadSettings(home)
	cfg.VSCodeAsked = true
	_, _ = SaveSettings(cfg, home)
}

func releaseURL() (string, bool) {
	v := Version()
	if strings.Contains(v, "-") {
		return "", false
	}
	return fmt.Sprintf(releaseURLFmt, v), true
}

func downloadVSIX(target, home string) (string, error) {
	dir := orHome(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, "opener-*.vsix")
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(target)
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	defer resp.Body.Close()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func DeclineExtension(home string) map[string]any {
	markAsked(home)
	return map[string]any{"ok": true, "message": "Understood. Pages keep opening in the system browser."}
}

func InstallExtension(vsix, home string) map[string]any {
	markAsked(home)
	code, err := exec.LookPath("code")
	if err != nil {
		return map[string]any{"ok": false, "message": "The code command is not on PATH. In VS Code, run " +
			"Shell Command: Install 'code' command in PATH, then ask again."}
	}
	downloaded := ""
	if vsix == "" {
		u, ok := releaseURL()
		if !ok {
			return map[string]any{"ok": false, "message": "This is a development version (" + Version() +
				") with no release to download from. Build the extension and pass --vsix <file>."}
		}
		path, derr := downloadVSIX(u, home)
		if derr != nil {
			return map[string]any{"ok": false, "message": "Could not download the extension from " + u +
				" (" + derr.Error() + "). To install it by hand, download that file and run: code --install-extension <file>"}
		}
		vsix, downloaded = path, path
	} else if _, statErr := os.Stat(vsix); statErr != nil {
		return map[string]any{"ok": false, "message": "No such file: " + vsix}
	}
	if downloaded != "" {
		defer os.Remove(downloaded)
	}
	cmd := exec.Command(code, "--install-extension", vsix, "--force")
	out, rerr := cmd.CombinedOutput()
	if rerr != nil {
		said := strings.TrimSpace(string(out))
		if len(said) > 300 {
			said = said[len(said)-300:]
		}
		return map[string]any{"ok": false, "message": "code --install-extension failed: " + said}
	}
	return map[string]any{"ok": true, "message": "Installed. " + reloadHint}
}
