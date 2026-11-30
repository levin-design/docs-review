package app

import (
	"crypto/rand"
	"encoding/hex"
	stdhtml "html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The frame listener: the page under review, on an origin of its own (1.2).

const (
	FrameOffset = 100
	ProbePath   = "/__review-doc/probe.js"
	reservedPfx = "/__review-doc/"
)

// FileTargetInfo is {root, entry} of an HTML review in file mode.
type FileTargetInfo struct {
	Root  string
	Entry string
}

var frameTypes = map[string]string{
	".html": "text/html", ".htm": "text/html",
	".css": "text/css",
	".js":  "text/javascript", ".mjs": "text/javascript",
	".json": "application/json", ".map": "application/json",
	".wasm": "application/wasm",
	".png":  "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon", ".svg": "image/svg+xml",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav",
	".mp4": "video/mp4", ".webm": "video/webm",
}

// FileTargetOf reads a page's meta into a target, or nil for any other page.
func FileTargetOf(meta map[string]any) *FileTargetInfo {
	if meta == nil {
		return nil
	}
	if kind, _ := meta["kind"].(string); kind != "html" {
		return nil
	}
	t, ok := meta["target"].(map[string]any)
	if !ok {
		return nil
	}
	if typ, _ := t["type"].(string); typ != "file" {
		return nil
	}
	root, _ := t["root"].(string)
	entry, _ := t["entry"].(string)
	if root == "" || !filepath.IsAbs(root) {
		return nil
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	if entry == "" || strings.HasPrefix(entry, ".") || strings.ContainsAny(entry, "/\\") {
		return nil
	}
	return &FileTargetInfo{Root: root, Entry: entry}
}

// FileTarget is kept as the exported name the server calls.
func FileTarget(meta map[string]any) *FileTargetInfo { return FileTargetOf(meta) }

// ------------------------------------------------------------------ CSP

var keyedPrefixes = []string{"'nonce-", "'sha256-", "'sha384-", "'sha512-"}

func allowProbe(directive, nonce string) string {
	lead := directive[:len(directive)-len(strings.TrimLeft(directive, " \t"))]
	tokens := strings.Fields(directive)
	if len(tokens) == 0 {
		return directive
	}
	name := tokens[0]
	var sources []string
	for _, t := range tokens[1:] {
		if strings.ToLower(t) != "'none'" {
			sources = append(sources, t)
		}
	}
	low := make([]string, len(sources))
	for i, t := range sources {
		low[i] = strings.ToLower(t)
	}
	keyed := false
	for _, t := range low {
		for _, k := range keyedPrefixes {
			if strings.HasPrefix(t, k) {
				keyed = true
			}
		}
	}
	hasUnsafeInline, hasStrict, hasSelf := false, false, false
	for _, t := range low {
		switch t {
		case "'unsafe-inline'":
			hasUnsafeInline = true
		case "'strict-dynamic'":
			hasStrict = true
		case "'self'":
			hasSelf = true
		}
	}
	if hasUnsafeInline && !keyed && !hasStrict {
		if !hasSelf {
			sources = append(sources, "'self'")
		}
	} else {
		sources = append(sources, "'nonce-"+nonce+"'")
	}
	return lead + strings.Join(append([]string{name}, sources...), " ")
}

func onePolicy(policy, nonce string) string {
	dirs := strings.Split(policy, ";")
	names := make([]string, len(dirs))
	for i, d := range dirs {
		names[i] = ""
		if strings.TrimSpace(d) != "" {
			names[i] = strings.ToLower(strings.Fields(d)[0])
		}
	}
	var targets []string
	for _, n := range []string{"script-src-elem", "script-src"} {
		for _, name := range names {
			if name == n {
				targets = append(targets, n)
			}
		}
	}
	if len(targets) == 0 {
		for _, name := range names {
			if name == "default-src" {
				targets = []string{"default-src"}
			}
		}
	}
	done := map[string]bool{}
	for i, n := range names {
		for _, t := range targets {
			if n == t && !done[t] {
				dirs[i] = allowProbe(dirs[i], nonce)
				done[t] = true
			}
		}
	}
	return strings.Join(dirs, ";")
}

func addNonce(policy, nonce string) string {
	parts := strings.Split(policy, ",")
	for i, p := range parts {
		parts[i] = onePolicy(p, nonce)
	}
	return strings.Join(parts, ",")
}

var (
	reMetaTag = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	reHeadTag = regexp.MustCompile(`(?is)<head\b[^>]*>`)
	reOpaque  = regexp.MustCompile(`(?is)<!--.*?(?:-->|$)|<script\b[^>]*>.*?(?:</script\s*>|$)|<style\b[^>]*>.*?(?:</style\s*>|$)`)
	reLead    = regexp.MustCompile(`(?is)\A\x{FEFF}?(?:\s*(?:<!--.*?-->\s*)*<!doctype[^>]*>)?(?:\s*(?:<!--.*?-->\s*)*<html\b[^>]*>)?`)
)

func attrValue(tag, name string) (start, end int, value string, ok bool) {
	re := regexp.MustCompile(`(?is)\b` + regexp.QuoteMeta(name) + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	m := re.FindStringSubmatchIndex(tag)
	if m == nil {
		return 0, 0, "", false
	}
	for g := 1; g <= 3; g++ {
		if m[2*g] >= 0 {
			return m[0], m[1], tag[m[2*g]:m[2*g+1]], true
		}
	}
	return 0, 0, "", false
}

func rewriteMetaCSP(text, nonce string) string {
	return reMetaTag.ReplaceAllStringFunc(text, func(tag string) string {
		eqStart, _, eqVal, ok := attrValue(tag, "http-equiv")
		_ = eqStart
		if !ok || !strings.EqualFold(strings.TrimSpace(eqVal), "content-security-policy") {
			return tag
		}
		cs, ce, cval, ok2 := attrValue(tag, "content")
		if !ok2 {
			return tag
		}
		newVal := addNonce(stdhtml.UnescapeString(cval), nonce)
		newVal = strings.ReplaceAll(newVal, "&", "&amp;")
		newVal = strings.ReplaceAll(newVal, `"`, "&quot;")
		return tag[:cs] + `content="` + newVal + `"` + tag[ce:]
	})
}

func probeTag(nonce string) string {
	return `<script src="` + ProbePath + `" nonce="` + nonce + `"></script>`
}

func firstRealHead(text string) (int, bool) {
	var hidden [][2]int
	for _, m := range reOpaque.FindAllStringIndex(text, -1) {
		hidden = append(hidden, [2]int{m[0], m[1]})
	}
	for _, m := range reHeadTag.FindAllStringIndex(text, -1) {
		inside := false
		for _, h := range hidden {
			if m[0] >= h[0] && m[0] < h[1] {
				inside = true
				break
			}
		}
		if !inside {
			return m[1], true
		}
	}
	return 0, false
}

func injectProbe(text, nonce string) string {
	tag := probeTag(nonce)
	cut, ok := firstRealHead(text)
	if !ok {
		cut = reLead.FindStringIndex(text)[1]
	}
	return text[:cut] + tag + text[cut:]
}

func newNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func rewriteHTML(data []byte) ([]byte, string) {
	encName, bom := Sniff(data)
	body := data[bom:]
	wide := strings.HasPrefix(encName, "utf-16")
	text := decodeIn(encName, body)
	ct := "text/html; charset=" + encName
	if encName == "" {
		ct = "text/html"
	}
	nonce := newNonce()
	out := injectProbe(rewriteMetaCSP(text, nonce), nonce)
	encoded := encodeIn(encName, out, wide)
	res := append(append([]byte{}, data[:bom]...), encoded...)
	return res, ct
}

func encodeIn(encName, text string, wide bool) []byte {
	switch encName {
	case "", "utf-8":
		return []byte(text)
	case "utf-16-le":
		return encodeUTF16(text, false)
	case "utf-16-be":
		return encodeUTF16(text, true)
	}
	e, err := htmlindexGet(encName)
	if err != nil {
		return []byte(text)
	}
	out, err := transformString(e, text)
	if err != nil {
		return []byte(text)
	}
	return []byte(out)
}

// ------------------------------------------------------------------ paths

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

func hiddenParts(parts []string) bool {
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return true
		}
	}
	return false
}

func resolvePath(root, urlPath string) (string, bool) {
	if !strings.HasPrefix(urlPath, "/") || strings.ContainsRune(urlPath, 0) ||
		strings.Contains(urlPath, "\\") || strings.Contains(urlPath, ":") {
		return "", false
	}
	var parts []string
	for _, p := range strings.Split(urlPath, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 || hiddenParts(parts) {
		return "", false
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	target, err := filepath.EvalSymlinks(filepath.Join(append([]string{realRoot}, parts...)...))
	if err != nil {
		return "", false
	}
	if !inside(realRoot, target) || target == realRoot {
		return "", false
	}
	rel, _ := filepath.Rel(realRoot, target)
	if hiddenParts(strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/")) {
		return "", false
	}
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		if !strings.HasSuffix(urlPath, "/") {
			return "", false
		}
		target, err = filepath.EvalSymlinks(filepath.Join(target, "index.html"))
		if err != nil || !inside(realRoot, target) {
			return "", false
		}
		rel, _ := filepath.Rel(realRoot, target)
		if hiddenParts(strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/")) {
			return "", false
		}
	} else if strings.HasSuffix(urlPath, "/") {
		return "", false
	}
	if frameTypes[strings.ToLower(filepath.Ext(target))] == "" {
		return "", false
	}
	if info, err := os.Stat(target); err != nil || info.IsDir() {
		return "", false
	}
	return target, true
}

func needsSlash(root, urlPath string) bool {
	if urlPath == "" || strings.HasSuffix(urlPath, "/") {
		return false
	}
	_, ok := resolvePath(root, urlPath+"/")
	return ok
}

// ------------------------------------------------------------------ ranges

var reRange = regexp.MustCompile(`^bytes=(\d*)-(\d*)$`)

type byteRange struct {
	start, end int64
	bad        bool
	some       bool
}

func parseRange(header string, size int64) byteRange {
	m := reRange.FindStringSubmatch(strings.TrimSpace(header))
	if m == nil || (m[1] == "" && m[2] == "") {
		return byteRange{}
	}
	if size == 0 {
		return byteRange{bad: true}
	}
	if m[1] == "" {
		n, _ := strconv.ParseInt(m[2], 10, 64)
		if n == 0 {
			return byteRange{bad: true}
		}
		start := size - n
		if start < 0 {
			start = 0
		}
		return byteRange{start: start, end: size - 1, some: true}
	}
	start, _ := strconv.ParseInt(m[1], 10, 64)
	end := size - 1
	if m[2] != "" {
		end, _ = strconv.ParseInt(m[2], 10, 64)
	}
	if start >= size || end < start {
		return byteRange{bad: true}
	}
	if end > size-1 {
		end = size - 1
	}
	return byteRange{start: start, end: end, some: true}
}

// ------------------------------------------------------------------ handler

func (s *ReviewServer) handleFrame(w http.ResponseWriter, r *http.Request) {
	slug := s.frameSlug(r)
	var target *FileTargetInfo
	if slug != "" {
		target = s.frameTarget(slug)
	}
	if target == nil {
		writeText(w, 403, "Forbidden: no HTML review answers to this name.\n")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
		w.Header().Set("Allow", "GET, HEAD")
		writeText(w, 405, "Method not allowed: the review frame is read-only.\n")
		return
	}
	s.lastRequest.Store(time.Now().UnixNano())
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	if path == ProbePath {
		s.serveProbe(w, r)
		return
	}
	if strings.HasPrefix(path, reservedPfx) {
		writeText(w, 404, "Not found.\n")
		return
	}
	reqPath := path
	if path == "/" {
		reqPath = "/" + target.Entry
	}
	file, ok := resolvePath(target.Root, reqPath)
	if !ok {
		if needsSlash(target.Root, path) {
			loc := "/" + strings.TrimLeft(path, "/") + "/"
			if r.URL.RawQuery != "" {
				loc += "?" + r.URL.RawQuery
			}
			w.Header().Set("Location", loc)
			writeText(w, 301, "Moved: "+loc+"\n")
			return
		}
		writeText(w, 404, "Not found.\n")
		return
	}
	s.noteServed(slug, file)
	if frameTypes[strings.ToLower(filepath.Ext(file))] == "text/html" {
		s.serveFrameHTML(w, r, file)
		return
	}
	s.serveFrameFile(w, r, file)
}

func (s *ReviewServer) frameSlug(r *http.Request) string {
	host := strings.ToLower(strings.TrimSpace(r.Host))
	tail := ".localhost:" + strconv.Itoa(s.framePort)
	if !strings.HasSuffix(host, tail) {
		return ""
	}
	slug := host[:len(host)-len(tail)]
	if !HTMLSlugRe.MatchString(slug) {
		return ""
	}
	return slug
}

func (s *ReviewServer) serveProbe(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(filepath.Join(AssetsDir(), "probe.js"))
	if err != nil {
		writeText(w, 404, "Not found.\n")
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(200)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *ReviewServer) serveFrameHTML(w http.ResponseWriter, r *http.Request, file string) {
	raw, err := os.ReadFile(file)
	if err != nil {
		writeText(w, 500, "Internal error; see server.log in the review-doc folder.\n")
		return
	}
	data, ctype := rewriteHTML(raw)
	main := s.framePort - FrameOffset
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "frame-ancestors http://127.0.0.1:"+strconv.Itoa(main)+" http://localhost:"+strconv.Itoa(main))
	w.WriteHeader(200)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *ReviewServer) serveFrameFile(w http.ResponseWriter, r *http.Request, file string) {
	info, err := os.Stat(file)
	if err != nil {
		writeText(w, 404, "Not found.\n")
		return
	}
	size := info.Size()
	rng := parseRange(r.Header.Get("Range"), size)
	if rng.bad {
		w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
		writeText(w, 416, "Range not satisfiable.\n")
		return
	}
	start, end := int64(0), size-1
	if rng.some {
		start, end = rng.start, rng.end
	}
	w.Header().Set("Content-Type", frameTypes[strings.ToLower(filepath.Ext(file))])
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Accept-Ranges", "bytes")
	if rng.some {
		w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end, 10)+"/"+strconv.FormatInt(size, 10))
		w.WriteHeader(206)
	} else {
		w.WriteHeader(200)
	}
	if r.Method == http.MethodHead {
		return
	}
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Seek(start, io.SeekStart)
	_, _ = io.CopyN(w, f, end-start+1)
}
