package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Page housekeeping in ~/.review-doc/pages/.

// The slug of an HTML page is also the frame's host name, <slug>.localhost, so
// it must be a DNS label: lowercase letters, digits and inner hyphens, at most 63.
var HTMLSlugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// PagesPrune deletes pages/*.html older than the window, then old draft records.
func PagesPrune(home string, now time.Time, hours int) int {
	home = orHome(home)
	if now.IsZero() {
		now = time.Now()
	}
	if hours == 0 {
		hours = LoadSettings(home).StaleHours
	}
	cutoff := now.Add(-time.Duration(hours) * time.Hour)
	dir := filepath.Join(home, "pages")
	entries, _ := os.ReadDir(dir)
	gone := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".html") {
			continue
		}
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.ModTime().Before(cutoff) {
			if os.Remove(p) == nil {
				gone++
			}
		}
	}
	DraftPrune(home, now)
	return gone
}

// shell.PAGE writes the data as `window.PRESENTER_DATA = <json>;` followed by a
// newline and </script>. The JSON never contains "</", so the first ";\n</script>" ends it.
var reData = regexp.MustCompile(`(?s)window\.PRESENTER_DATA = (.*?);\n</script>`)

// PageMeta reads the meta object of a rendered page, or nil.
func PageMeta(pagePath string) map[string]any {
	data, err := os.ReadFile(pagePath)
	if err != nil {
		return nil
	}
	m := reData.FindSubmatch(data)
	if m == nil {
		return nil
	}
	var payload map[string]any
	if json.Unmarshal(m[1], &payload) != nil {
		return nil
	}
	meta, ok := payload["meta"].(map[string]any)
	if !ok {
		return nil
	}
	return meta
}
