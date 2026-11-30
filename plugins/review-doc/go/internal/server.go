package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The local server for review pages. Standard library only.

const (
	idleSeconds   = 12 * 3600
	pruneSeconds  = 3600
	maxBody       = 64 * 1024
	maxLog        = 1000 * 1000
	maxServed     = 2000
	lockWait      = 2 * time.Second
	defaultPortLo = 7777
	defaultPortHi = 7787
)

var reSlugServer = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

var cliKind = map[string]string{"plan": "plan", "doc": "doc", "options": "screen", "explain": "screen"}

type servedRec struct {
	page  float64
	files map[string]int64
}

type metaHit struct {
	mtime float64
	meta  map[string]any
}

type ReviewServer struct {
	home       string
	ports      []int
	idle       time.Duration
	pruneEvery time.Duration
	tick       time.Duration
	version    string

	port      int
	framePort int
	mainSrv   *http.Server
	frameSrvs []*http.Server
	listeners []net.Listener

	lastRequest atomic.Int64
	stopping    chan struct{}
	stopOnce    sync.Once

	lockPath string
	lockHeld bool

	mu         sync.Mutex
	rebuilding map[string]*sync.Mutex
	served     map[string]*servedRec
	metaCache  map[string]metaHit
}

func NewReviewServer(home string) *ReviewServer {
	home = orHome(home)
	return &ReviewServer{
		home:       home,
		ports:      portsFromEnv(),
		idle:       time.Duration(idleSeconds) * time.Second,
		pruneEvery: time.Duration(pruneSeconds) * time.Second,
		tick:       60 * time.Second,
		version:    Version(),
		stopping:   make(chan struct{}),
		lockPath:   filepath.Join(home, "server.lock"),
		rebuilding: map[string]*sync.Mutex{},
		served:     map[string]*servedRec{},
		metaCache:  map[string]metaHit{},
	}
}

func portsFromEnv() []int {
	if m := regexp.MustCompile(`^\s*(\d+)\s*-\s*(\d+)\s*$`).FindStringSubmatch(os.Getenv("REVIEW_DOC_PORTS")); m != nil {
		lo, _ := strconv.Atoi(m[1])
		hi, _ := strconv.Atoi(m[2])
		if lo > 0 && lo <= hi && hi < 65536 {
			var out []int
			for p := lo; p <= hi; p++ {
				out = append(out, p)
			}
			return out
		}
	}
	var out []int
	for p := defaultPortLo; p <= defaultPortHi; p++ {
		out = append(out, p)
	}
	return out
}

func (s *ReviewServer) log(msg string) {
	f, err := os.OpenFile(filepath.Join(s.home, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Truncate(time.Second).Format("2006-01-02T15:04:05"), msg)
}

func (s *ReviewServer) infoPath() string { return filepath.Join(s.home, "server.json") }

func (s *ReviewServer) acquireLock() bool {
	_ = os.MkdirAll(filepath.Dir(s.lockPath), 0o755)
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			s.lockHeld = true
			return true
		}
		if data, rerr := os.ReadFile(s.lockPath); rerr == nil {
			if pid, perr := strconv.Atoi(strings.TrimSpace(string(data))); perr == nil && pidAlive(pid) {
				if time.Now().After(deadline) {
					return false
				}
				time.Sleep(100 * time.Millisecond)
				continue
			}
		}
		_ = os.Remove(s.lockPath)
		if time.Now().After(deadline) {
			return false
		}
	}
}

func pidAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(sigZero) == nil
}

func (s *ReviewServer) releaseLock() {
	if s.lockHeld {
		_ = os.Remove(s.lockPath)
		s.lockHeld = false
	}
}

// Start locks, binds and records. 0 means Serve may run; 1 another server holds
// the lock; 2 no free port.
func (s *ReviewServer) Start() int {
	_ = os.MkdirAll(s.home, 0o755)
	if info, err := os.Stat(filepath.Join(s.home, "server.log")); err == nil && info.Size() > maxLog {
		_ = os.Remove(filepath.Join(s.home, "server.log"))
	}
	if !s.acquireLock() {
		s.log("another server holds " + s.lockPath + "; exiting")
		return 1
	}
	for _, port := range s.ports {
		if s.bind(port) {
			break
		}
	}
	if s.mainSrv == nil {
		s.log("no free port; exiting")
		s.releaseLock()
		return 2
	}
	s.writeInfo()
	s.log(fmt.Sprintf("serving on 127.0.0.1:%d, frames on %d, version %s, pid %d",
		s.port, s.framePort, s.version, os.Getpid()))
	s.prune()
	return 0
}

func (s *ReviewServer) bind(port int) bool {
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	actual := ln.Addr().(*net.TCPAddr).Port
	fport := actual + FrameOffset
	if fport > 65535 {
		ln.Close()
		return false
	}
	fln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(fport))
	if err != nil {
		ln.Close()
		return false
	}
	var frameLN6 net.Listener
	if fln6, err6 := net.Listen("tcp6", "[::1]:"+strconv.Itoa(fport)); err6 == nil {
		frameLN6 = fln6
	}
	s.port, s.framePort = actual, fport
	s.mainSrv = &http.Server{Handler: http.HandlerFunc(s.handleMain)}
	s.frameSrvs = []*http.Server{{Handler: http.HandlerFunc(s.handleFrame)}, {Handler: http.HandlerFunc(s.handleFrame)}}
	s.listeners = []net.Listener{ln, fln}
	if frameLN6 != nil {
		s.listeners = append(s.listeners, frameLN6)
	}
	return true
}

func (s *ReviewServer) writeInfo() {
	data, _ := json.Marshal(map[string]any{
		"port": s.port, "pid": os.Getpid(),
		"started":   time.Now().Truncate(time.Second).Format("2006-01-02T15:04:05"),
		"framePort": s.framePort,
	})
	tmp, err := os.CreateTemp(s.home, ".server-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	tmp.Write(data)
	tmp.Close()
	_ = Replace(name, s.infoPath())
}

// Serve runs the listeners until Stop.
func (s *ReviewServer) Serve() {
	go s.housekeeping()
	for i, srv := range s.frameSrvs {
		if i < len(s.listeners)-1 {
			go srv.Serve(s.listeners[i+1])
		}
	}
	_ = s.mainSrv.Serve(s.listeners[0])
	s.Close()
}

func (s *ReviewServer) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopping)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if s.mainSrv != nil {
				_ = s.mainSrv.Shutdown(ctx)
			}
			for _, srv := range s.frameSrvs {
				_ = srv.Shutdown(ctx)
			}
		}()
	})
}

func (s *ReviewServer) Close() {
	s.stopOnce.Do(func() { close(s.stopping) })
	if info := readServerInfo(s.home); info != nil {
		if p, _ := info["pid"].(float64); int(p) == os.Getpid() {
			_ = os.Remove(s.infoPath())
		}
	}
	if s.mainSrv != nil {
		_ = s.mainSrv.Close()
	}
	for _, srv := range s.frameSrvs {
		_ = srv.Close()
	}
	s.releaseLock()
	s.log("stopped")
}

func (s *ReviewServer) housekeeping() {
	lastPrune := time.Now()
	for {
		select {
		case <-s.stopping:
			return
		case <-time.After(s.tick):
		}
		now := time.Now()
		last := time.Unix(0, s.lastRequest.Load())
		if s.lastRequest.Load() == 0 {
			last = now
		}
		if now.Sub(last) >= s.idle {
			s.log("idle; exiting")
			s.Stop()
			return
		}
		if now.Sub(lastPrune) >= s.pruneEvery {
			lastPrune = now
			s.prune()
		}
	}
}

func (s *ReviewServer) prune() {
	if gone := PagesPrune(s.home, time.Now(), 0); gone > 0 {
		s.log(fmt.Sprintf("pruned %d page(s)", gone))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for slug := range s.metaCache {
		if s.pagePath(slug) == "" {
			delete(s.metaCache, slug)
			delete(s.served, slug)
		}
	}
}

func (s *ReviewServer) pagePath(slug string) string {
	if !reSlugServer.MatchString(slug) || onlyDots(slug) {
		return ""
	}
	folder, _ := filepath.EvalSymlinks(PagesDir(s.home))
	if folder == "" {
		folder = PagesDir(s.home)
	}
	path := filepath.Join(folder, slug+".html")
	dir, _ := filepath.EvalSymlinks(filepath.Dir(path))
	if dir == "" {
		dir = filepath.Dir(path)
	}
	if dir != folder {
		return ""
	}
	return path
}

func fileMtimeSeconds(path string) (float64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	return float64(info.ModTime().UnixNano()) / 1e9, true
}

func (s *ReviewServer) pageState(slug string) (float64, map[string]any) {
	path := s.pagePath(slug)
	if path == "" {
		return 0, nil
	}
	s.mu.Lock()
	mtime, ok := fileMtimeSeconds(path)
	if !ok {
		s.mu.Unlock()
		return 0, nil
	}
	rec := s.served[slug]
	if rec == nil || rec.page != mtime {
		s.served[slug] = &servedRec{page: mtime, files: map[string]int64{}}
	}
	hit, has := s.metaCache[slug]
	var meta map[string]any
	if has && hit.mtime == mtime {
		meta = hit.meta
	}
	s.mu.Unlock()
	if meta == nil {
		meta = PageMeta(path)
		s.mu.Lock()
		s.metaCache[slug] = metaHit{mtime: mtime, meta: meta}
		s.mu.Unlock()
	}
	return mtime, meta
}

func (s *ReviewServer) pageMeta(slug, path string) map[string]any {
	if path == "" {
		path = s.pagePath(slug)
	}
	if path == "" {
		return nil
	}
	mtime, ok := fileMtimeSeconds(path)
	if !ok {
		return nil
	}
	s.mu.Lock()
	hit, has := s.metaCache[slug]
	var meta map[string]any
	if has && hit.mtime == mtime {
		meta = hit.meta
	}
	s.mu.Unlock()
	if meta == nil {
		meta = PageMeta(path)
		s.mu.Lock()
		s.metaCache[slug] = metaHit{mtime: mtime, meta: meta}
		s.mu.Unlock()
	}
	return meta
}

func (s *ReviewServer) frameTarget(slug string) *FileTargetInfo {
	if !HTMLSlugRe.MatchString(slug) {
		return nil
	}
	_, meta := s.pageState(slug)
	return FileTarget(meta)
}

func (s *ReviewServer) noteServed(slug, path string) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	ms := info.ModTime().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.served[slug]
	if rec == nil {
		return
	}
	if _, exists := rec.files[path]; exists || len(rec.files) < maxServed {
		rec.files[path] = ms
	}
}

func (s *ReviewServer) htmlSourceMtime(slug string, meta map[string]any, entry string) int64 {
	s.mu.Lock()
	rec := s.served[slug]
	files := map[string]int64{}
	if rec != nil {
		for k, v := range rec.files {
			files[k] = v
		}
	}
	s.mu.Unlock()

	var newest int64
	for path, seen := range files {
		if info, err := os.Stat(path); err == nil {
			if now := info.ModTime().UnixMilli(); now > seen && now > newest {
				newest = now
			}
		}
	}
	if newest > 0 {
		return newest
	}
	var built int64
	if v, ok := meta["sourceMtime"].(float64); ok {
		built = int64(v)
	}
	if _, seen := files[entry]; !seen {
		if info, err := os.Stat(entry); err == nil {
			now := info.ModTime().UnixMilli()
			if built == 0 || now > built {
				return now
			}
		}
	}
	if built != 0 {
		return built
	}
	if info, err := os.Stat(entry); err == nil {
		return info.ModTime().UnixMilli()
	}
	return 0
}

func sourceOf(meta map[string]any) string {
	src, _ := meta["source"].(string)
	if src == "" || !filepath.IsAbs(src) || !markdownExts[strings.ToLower(filepath.Ext(src))] {
		return ""
	}
	if info, err := os.Stat(src); err != nil || info.IsDir() {
		return ""
	}
	return src
}

func (s *ReviewServer) freshen(slug, path string) bool {
	meta := s.pageMeta(slug, path)
	kind, _ := meta["kind"].(string)
	if kind == "html" {
		return s.freshenHTML(slug, path, meta)
	}
	src := sourceOf(meta)
	cli, ok := cliKind[kind]
	if src == "" || !ok {
		return false
	}
	built := int64(0)
	if v, ok := meta["sourceMtime"].(float64); ok {
		built = int64(v)
	} else if m, ok := fileMtimeSeconds(path); ok {
		built = int64(m * 1000)
	}
	info, err := os.Stat(src)
	if err != nil {
		return false
	}
	now := info.ModTime().UnixMilli()
	if now <= built {
		return false
	}
	lock := s.rebuildLock(slug)
	lock.Lock()
	defer lock.Unlock()
	if again, ok := s.pageMeta(slug, path)["sourceMtime"].(float64); ok && now <= int64(again) {
		return true
	}
	if _, err := BuildPage(cli, src, slug, PagesDir(s.home), s.home); err != nil {
		s.log("rebuild of " + slug + " failed: " + err.Error())
		return false
	}
	s.log("rebuilt " + slug)
	return true
}

func (s *ReviewServer) freshenHTML(slug, path string, meta map[string]any) bool {
	if !HTMLSlugRe.MatchString(slug) {
		return false
	}
	target := FileTarget(meta)
	if target == nil {
		return false
	}
	entry := filepath.Join(target.Root, target.Entry)
	if real, err := filepath.EvalSymlinks(entry); err == nil {
		entry = real
	}
	src, _ := meta["source"].(string)
	if src == "" || !filepath.IsAbs(src) {
		src = entry
	}
	s.pageState(slug)
	builtF, ok := meta["sourceMtime"].(float64)
	if !ok {
		return false
	}
	built := int64(builtF)
	if s.htmlSourceMtime(slug, meta, entry) <= built {
		return false
	}
	lock := s.rebuildLock(slug)
	lock.Lock()
	defer lock.Unlock()
	if again, ok := s.pageMeta(slug, path)["sourceMtime"].(float64); ok && int64(again) > built {
		return true
	}
	if _, err := buildHTMLPage(src, slug, PagesDir(s.home), s.home); err != nil {
		s.log("rebuild of " + slug + " failed: " + err.Error())
		return false
	}
	s.log("rebuilt " + slug)
	return true
}

func (s *ReviewServer) rebuildLock(slug string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.rebuilding[slug]
	if l == nil {
		l = &sync.Mutex{}
		s.rebuilding[slug] = l
	}
	return l
}

// ------------------------------------------------------------------ handlers

func writeJSON(w http.ResponseWriter, code int, obj any) {
	data, _ := json.Marshal(obj)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_, _ = w.Write(data)
}

func writeText(w http.ResponseWriter, code int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_, _ = io.WriteString(w, text)
}

func (s *ReviewServer) handleMain(w http.ResponseWriter, r *http.Request) {
	s.lastRequest.Store(time.Now().UnixNano())
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if host != fmt.Sprintf("localhost:%d", s.port) && host != fmt.Sprintf("127.0.0.1:%d", s.port) {
		writeText(w, 403, fmt.Sprintf("Forbidden: this server only answers to 127.0.0.1:%d or localhost:%d.\n", s.port, s.port))
		return
	}
	if r.Method == http.MethodGet {
		s.serveGET(w, r)
		return
	}
	if r.Method == http.MethodPost {
		s.servePOST(w, r)
		return
	}
	writeText(w, 405, "Method not allowed.\n")
}

func (s *ReviewServer) serveGET(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/api/health":
		writeJSON(w, 200, map[string]any{"ok": true, "version": s.version, "port": s.port,
			"pid": os.Getpid(), "framePort": s.framePort})
	case path == "/api/settings":
		writeJSON(w, 200, LoadSettings(s.home))
	case path == "/api/review-source":
		s.reviewSource(w, r.URL.Query().Get("slug"))
	case path == MermaidPath:
		s.serveMermaid(w, r)
	case strings.HasPrefix(path, "/review/") && strings.HasSuffix(path, ".html"):
		s.servePage(w, strings.TrimSuffix(strings.TrimPrefix(path, "/review/"), ".html"))
	default:
		writeText(w, 404, "Not found.\n")
	}
}

func (s *ReviewServer) servePage(w http.ResponseWriter, slug string) {
	path := s.pagePath(slug)
	if path == "" {
		writeText(w, 404, s.missingText())
		return
	}
	if _, err := os.Stat(path); err != nil {
		writeText(w, 404, s.missingText())
		return
	}
	s.freshen(slug, path)
	data, err := os.ReadFile(path)
	if err != nil {
		writeText(w, 404, s.missingText())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

// MermaidPath serves the vendored diagram renderer from the plugin's assets,
// so a review page never reaches out to a CDN.
const MermaidPath = "/__review-doc/mermaid.min.js"

func (s *ReviewServer) serveMermaid(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(filepath.Join(AssetsDir(), "mermaid.min.js"))
	if err != nil {
		writeText(w, 404, "Not found.\n")
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	// The vendored file only changes with a plugin release; let the browser
	// reuse it across reloads instead of re-fetching 2.5 MB each time.
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(200)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *ReviewServer) missingText() string {	return fmt.Sprintf("This review page does not exist, or it has expired.\n\n"+
		"Pages are deleted %d hours after their last build (the stale-hours setting).\n"+
		"The Markdown file behind it is never touched: render it again to get the page\n"+
		"back, for example by asking Claude to review the file again.\n", LoadSettings(s.home).StaleHours)
}

func (s *ReviewServer) reviewSource(w http.ResponseWriter, slug string) {
	if HTMLSlugRe.MatchString(slug) {
		pageMtime, meta := s.pageState(slug)
		target := FileTarget(meta)
		if target != nil {
			entry := filepath.Join(target.Root, target.Entry)
			if real, err := filepath.EvalSymlinks(entry); err == nil {
				entry = real
			}
			mtime := s.htmlSourceMtime(slug, meta, entry)
			writeJSON(w, 200, map[string]any{"mtime": mtime, "page": int64(pageMtime * 1000)})
			return
		}
	}
	path := s.pagePath(slug)
	var meta map[string]any
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			meta = s.pageMeta(slug, path)
		}
	}
	var built *int64
	if meta != nil {
		if m, ok := fileMtimeSeconds(path); ok {
			v := int64(m * 1000)
			built = &v
		}
	}
	src := sourceOf(meta)
	if src == "" {
		writeJSON(w, 404, map[string]any{"ok": false})
		return
	}
	info, err := os.Stat(src)
	if err != nil {
		writeJSON(w, 404, map[string]any{"ok": false})
		return
	}
	payload := map[string]any{"mtime": info.ModTime().UnixMilli()}
	if built != nil {
		payload["page"] = *built
	} else {
		payload["page"] = nil
	}
	writeJSON(w, 200, payload)
}

func (s *ReviewServer) servePOST(w http.ResponseWriter, r *http.Request) {
	length, err := strconv.ParseInt(r.Header.Get("Content-Length"), 10, 64)
	if err != nil && r.Header.Get("Content-Length") != "" {
		writeJSON(w, 400, map[string]any{"ok": false, "field": nil, "error": "bad Content-Length"})
		return
	}
	if length > maxBody {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 16*maxBody))
		writeJSON(w, 413, map[string]any{"ok": false, "field": nil, "error": "body too large"})
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, maxBody))
	path := r.URL.Path
	if path != "/api/settings" && path != "/api/stop" && path != "/api/draft" {
		writeText(w, 404, "Not found.\n")
		return
	}
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if strings.ToLower(strings.TrimSpace(r.Header.Get("Origin"))) != "http://"+host {
		writeJSON(w, 403, map[string]any{"ok": false, "field": nil, "error": "Origin must match the page"})
		return
	}
	ctype := strings.ToLower(strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]))
	if ctype != "application/json" {
		writeJSON(w, 415, map[string]any{"ok": false, "field": nil, "error": "Content-Type must be application/json"})
		return
	}
	var data map[string]any
	if len(strings.TrimSpace(string(raw))) == 0 {
		data = map[string]any{}
	} else if err := json.Unmarshal(raw, &data); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "field": nil, "error": "body is not JSON"})
		return
	}
	switch path {
	case "/api/stop":
		writeJSON(w, 200, map[string]any{"ok": true})
		s.log("stop requested")
		go s.Stop()
	case "/api/draft":
		s.handleDraft(w, data)
	default:
		cfg, err := ApplySettings(data, s.home)
		if err != nil {
			field := ""
			if se, ok := err.(*SettingError); ok {
				field = se.Field
			}
			writeJSON(w, 400, map[string]any{"ok": false, "field": field, "error": err.Error()})
			return
		}
		writeJSON(w, 200, cfg)
	}
}

func (s *ReviewServer) handleDraft(w http.ResponseWriter, data map[string]any) {
	slug, _ := data["slug"].(string)
	path := s.pagePath(slug)
	if path == "" {
		writeJSON(w, 404, map[string]any{"ok": false, "field": "slug", "error": "no such page"})
		return
	}
	if _, err := os.Stat(path); err != nil {
		writeJSON(w, 404, map[string]any{"ok": false, "field": "slug", "error": "no such page"})
		return
	}
	action, _ := data["action"].(string)
	var mtime int64
	if action == "request" {
		v, ok := data["sourceMtime"].(float64)
		if !ok {
			writeJSON(w, 400, map[string]any{"ok": false, "field": "sourceMtime", "error": "sourceMtime must be an integer"})
			return
		}
		mtime = int64(v)
	} else if action != "cancel" {
		writeJSON(w, 400, map[string]any{"ok": false, "field": "action", "error": "action must be request or cancel"})
		return
	}
	if action == "request" {
		rec, err := DraftRequest(slug, mtime, s.home, 0)
		if err != nil {
			s.log("draft record for " + slug + " not written: " + err.Error())
			writeJSON(w, 500, map[string]any{"ok": false, "field": nil, "error": "draft record not written"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "draft": rec.Draft, "pending": rec.Pending != nil})
		return
	}
	rec, err := DraftCancel(slug, s.home)
	if err != nil {
		s.log("draft record for " + slug + " not written: " + err.Error())
		writeJSON(w, 500, map[string]any{"ok": false, "field": nil, "error": "draft record not written"})
		return
	}
	if rec == nil {
		writeJSON(w, 200, map[string]any{"ok": true, "draft": 1, "pending": false})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "draft": rec.Draft, "pending": rec.Pending != nil})
}

// RunServer is the "server" command: 0 on success.
func RunServer() int {
	srv := NewReviewServer("")
	if code := srv.Start(); code != 0 {
		return code
	}
	srv.Serve()
	return 0
}
