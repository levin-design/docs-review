package app

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Render a planning artifact as a reviewable HTML page.

const (
	msgSupported = "review-doc reviews Markdown files (.md, .markdown) and HTML pages (.html, .htm)."
	msgLocalOnly = "HTML review opens local files and localhost only."
	msgNoProxy   = "Reviewing a dev server arrives in 1.3. Build or save the page and review the file."
	msgTooWide   = "HTML review shares the page's whole folder, so it does not open a page that sits " +
		"directly in your home folder or at the top of a drive. Move the page into a folder of its own."
)

var (
	markdownExts = map[string]bool{".md": true, ".markdown": true}
	htmlExts     = map[string]bool{".html": true, ".htm": true}
	loopback     = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	reURL        = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	reSlugArg    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	reAsciiBad   = regexp.MustCompile(`[^a-z0-9]+`)
	reHTMLext    = regexp.MustCompile(`(?i)\.html?$`)
)

// UnsupportedError is a file this version cannot review. The message is for the user.
type UnsupportedError struct{ Message string }

func (e *UnsupportedError) Error() string { return e.Message }

// DisabledError is a page kind switched off in settings.
type DisabledError struct{ Setting string }

func (e *DisabledError) Error() string { return "disabled: " + e.Setting }

// Result is the one JSON object a render prints.
type Result struct {
	Ok             bool   `json:"ok"`
	Kind           string `json:"kind"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	Source         string `json:"source"`
	Path           string `json:"path"`
	URL            string `json:"url"`
	Sections       int    `json:"sections"`
	Server         bool   `json:"server"`
	New            bool   `json:"new"`
	Opened         any    `json:"opened"`
	OfferExtension bool   `json:"offerExtension"`
	ServerNote     string `json:"serverNote,omitempty"`
}

var switchFor = map[string]string{"doc": "md", "screen": "choice", "html": "html"}

func extOf(path string) string { return strings.ToLower(filepath.Ext(path)) }

func checkType(path string) error {
	ext := extOf(path)
	if markdownExts[ext] {
		return nil
	}
	if htmlExts[ext] {
		return &UnsupportedError{Message: "HTML pages are reviewed with the html kind: reviewdoc build-screen html <file>."}
	}
	return &UnsupportedError{Message: msgSupported}
}

func isURL(target string) bool { return reURL.MatchString(target) }

// IsURL reports whether a target is a URL rather than a path.
func IsURL(target string) bool { return isURL(target) }

// IsFileURL reports whether a target is a file:// URL.
func IsFileURL(target string) bool { return isFileURL(target) }

// FileURLPath is the local path a file: URL names.
func FileURLPath(target string) (string, error) { return fileURLPath(target) }

// CheckHTML runs every refusal an HTML render can meet before a page is written.
func CheckHTML(target, slug, home string) error { return checkHTML(target, slug, home) }

func isFileURL(target string) bool {
	return isURL(target) && strings.ToLower(strings.SplitN(target, ":", 2)[0]) == "file"
}

func fileURLPath(target string) (string, error) {
	u, err := url.Parse(target)
	if err != nil {
		return "", &UnsupportedError{Message: msgLocalOnly}
	}
	host := u.Hostname()
	if (host != "" && host != "localhost") || u.Path == "" {
		return "", &UnsupportedError{Message: msgLocalOnly}
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		p = u.Path
	}
	return p, nil
}

func normPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	real, err := filepath.EvalSymlinks(abs)
	if err == nil {
		abs = real
	}
	abs = filepath.Clean(abs)
	if os.PathSeparator == '\\' {
		abs = strings.ToLower(abs)
	}
	return strings.ReplaceAll(abs, "\\", "/")
}

func sourceHash(path string) string {
	sum := sha1.Sum([]byte(normPath(path)))
	return hex.EncodeToString(sum[:])[:6]
}

func asciiOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func defaultSlug(kind, path string) string {
	norm := normPath(path)
	var base string
	if kind == "doc" {
		base = SlugForPath(norm)
	} else {
		base = SlugFor(norm)
	}
	base = strings.Trim(asciiOnly(base), "-")
	if base == "" {
		base = kind
	}
	return base + "-" + sourceHash(path)
}

func htmlSlug(path string) string {
	var parts []string
	for _, p := range strings.Split(normPath(path), "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	stem := "page"
	if len(parts) > 0 {
		stem = reHTMLext.ReplaceAllString(parts[len(parts)-1], "")
	}
	base := stem
	if len(parts) > 1 {
		base = parts[len(parts)-2] + "-" + stem
	}
	base = strings.ToLower(asciiOnly(base))
	base = strings.Trim(reAsciiBad.ReplaceAllString(base, "-"), "-")
	if len(base) > 50 {
		base = base[:50]
	}
	base = strings.Trim(base, "-")
	if base == "" {
		base = "page"
	}
	return base + "-" + sourceHash(path)
}

func folderTooWide(folder string) bool {
	f := normPath(folder)
	if filepath.Dir(f) == f {
		return true
	}
	home, _ := os.UserHomeDir()
	h := normPath(home)
	for {
		if h == f || sameFile(h, folder) {
			return true
		}
		parent := filepath.Dir(h)
		if parent == h {
			return false
		}
		h = parent
	}
}

func sameFile(a, b string) bool {
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func checkHTML(target, slug, home string) error {
	if isFileURL(target) {
		p, err := fileURLPath(target)
		if err != nil {
			return err
		}
		target = p
	} else if isURL(target) {
		u, err := url.Parse(target)
		if err != nil {
			return &UnsupportedError{Message: msgLocalOnly}
		}
		host := u.Hostname()
		if (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && loopback[host] {
			return &UnsupportedError{Message: msgNoProxy}
		}
		return &UnsupportedError{Message: msgLocalOnly}
	}
	if !htmlExts[extOf(target)] {
		return &UnsupportedError{Message: msgSupported}
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		real, _ = filepath.Abs(target)
	}
	if folderTooWide(filepath.Dir(real)) {
		return &UnsupportedError{Message: msgTooWide}
	}
	if slug != "" && !HTMLSlugRe.MatchString(slug) {
		return errors.New("invalid slug " + "'" + slug + "'" + " for an HTML page: lowercase letters, digits and hyphens, at most 63, no hyphen at either end")
	}
	if !KindEnabled("html", home) {
		return &DisabledError{Setting: "html"}
	}
	return nil
}

// BuildPage renders one file and writes its page. It does not start a server or
// open a browser; the caller decides how loud a failure should be.
func BuildPage(kind, path, slug, outDir, home string) (Result, error) {
	if kind == "html" {
		return buildHTMLPage(path, slug, outDir, home)
	}
	if err := checkType(path); err != nil {
		return Result{}, err
	}
	if slug != "" && (!reSlugArg.MatchString(slug) || onlyDots(slug)) {
		return Result{}, errors.New("invalid slug '" + slug + "': use letters, digits, dot, dash, underscore")
	}
	if sw := switchFor[kind]; sw != "" && !KindEnabled(sw, home) {
		return Result{}, &DisabledError{Setting: sw}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	source := strings.ReplaceAll(absPath(path), "\\", "/")
	if slug == "" {
		slug = defaultSlug(kind, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Result{}, err
	}
	sourceMtime := info.ModTime().UnixMilli()
	generatedAt := time.Now().Truncate(time.Second).Format("2006-01-02T15:04:05")

	var facts []KV
	if kind == "plan" || kind == "doc" {
		rec := DraftOnBuild(slug, sourceMtime, home, 0)
		facts = DraftFacts(rec, path, sourceMtime)
	}

	var built Built
	switch kind {
	case "plan":
		built = BuildPlan(string(raw), source, slug, generatedAt, facts)
	case "doc":
		built = BuildDoc(string(raw), source, slug, generatedAt, facts)
	case "screen":
		built = BuildScreen(string(raw), source, slug, generatedAt)
	default:
		return Result{}, errors.New("unknown kind " + kind)
	}
	built.Meta["sourceMtime"] = sourceMtime
	built.Meta["version"] = Version()
	return writeBuilt(built, source, slug, outDir, home)
}

func buildHTMLPage(path, slug, outDir, home string) (Result, error) {
	if isFileURL(path) {
		p, err := fileURLPath(path)
		if err != nil {
			return Result{}, err
		}
		path = p
	}
	if err := checkHTML(path, slug, home); err != nil {
		return Result{}, err
	}
	real, err := filepath.EvalSymlinks(absPath(path))
	if err != nil {
		real, _ = filepath.Abs(path)
	}
	if !htmlExts[extOf(real)] {
		return Result{}, &UnsupportedError{Message: msgSupported}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	text, _, _ := Decode(data)
	source := strings.ReplaceAll(absPath(path), "\\", "/")
	if slug == "" {
		slug = htmlSlug(path)
	}
	generatedAt := time.Now().Truncate(time.Second).Format("2006-01-02T15:04:05")
	built := BuildHTML(text, source, slug, generatedAt, real)
	info, err := os.Stat(path)
	if err != nil {
		return Result{}, err
	}
	built.Meta["sourceMtime"] = maxInt64(time.Now().UnixMilli(), info.ModTime().UnixMilli())
	built.Meta["version"] = Version()
	return writeBuilt(built, source, slug, outDir, home)
}

func writeBuilt(built Built, source, slug, outDir, home string) (Result, error) {
	language := LoadSettings(home).Language
	html, err := Render(built, language)
	if err != nil {
		return Result{}, err
	}
	folder := filepath.Join(orHome(home), "pages")
	if outDir != "" {
		real, err := filepath.EvalSymlinks(outDir)
		if err != nil {
			real, _ = filepath.Abs(outDir)
		}
		folder = real
	}
	target := filepath.Join(folder, slug+".html")
	absTarget, _ := filepath.Abs(target)
	targetDir, _ := filepath.Abs(filepath.Dir(absTarget))
	absFolder, _ := filepath.Abs(folder)
	if targetDir != absFolder {
		return Result{}, errors.New("page would be written outside " + folder)
	}
	_, statErr := os.Stat(target)
	existed := statErr == nil
	if _, err := WritePage(target, html); err != nil {
		return Result{}, err
	}
	if outDir == "" {
		PagesPrune(home, time.Now(), 0)
	}
	kind, _ := built.Meta["kind"].(string)
	return Result{
		Ok:       true,
		Kind:     kind,
		Slug:     slug,
		Title:    built.Title,
		Source:   source,
		Path:     absTarget,
		URL:      fileURI(absTarget),
		Sections: len(built.Sections),
		Server:   false,
		New:      !existed,
		Opened:   false,
	}, nil
}

func absPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

func fileURI(path string) string {
	u := url.URL{Scheme: "file", Path: absPath(path)}
	return u.String()
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
