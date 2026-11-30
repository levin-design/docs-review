// Package internal: paths knows where review-doc keeps things, and which
// version it is.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func HomeDir() string {
	if h := os.Getenv("REVIEW_DOC_HOME"); h != "" {
		return h
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".review-doc")
}

func PagesDir(home string) string {
	d := filepath.Join(home, "pages")
	os.MkdirAll(d, 0o755)
	return d
}

func ConfigPath(home string) string {
	return filepath.Join(home, "config.json")
}

// PluginRoot is the plugin folder that owns this binary
// (plugins/review-doc). Binaries live in <root>/bin and the presenter assets
// in <root>/presenter/assets; REVIEW_DOC_ROOT overrides the guess (tests, dev).
func PluginRoot() string {
	if r := os.Getenv("REVIEW_DOC_ROOT"); r != "" {
		return r
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(filepath.Dir(exe))
}

func AssetsDir() string {
	return filepath.Join(PluginRoot(), "presenter", "assets")
}

func Version() string {
	manifest := filepath.Join(PluginRoot(), ".claude-plugin", "plugin.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "0.0.0"
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &m) != nil || m.Version == "" {
		return "0.0.0"
	}
	return m.Version
}

// Replace moves src to dst, waiting out a reader. On Windows the rename is
// refused while any process has dst open, so a writer retries for up to two
// seconds before giving up.
func Replace(src, dst string) error {
	var err error
	for attempt := 0; attempt < 40; attempt++ {
		if err = os.Rename(src, dst); err == nil {
			return nil
		}
		if !os.IsPermission(err) && !os.IsNotExist(err) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}
