package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestHashIsStableAndPrefixed(t *testing.T) {
	a := Hash("Hello   World\n", "s")
	b := Hash("Hello   World\n", "s")
	if a != b || len(a) != 9 || a[0] != 's' {
		t.Fatalf("hash %q %q", a, b)
	}
	if Hash("Hello World", "s") == Hash("Hello World", "e") {
		t.Fatal("prefix must change the id")
	}
	if Hash("Hello World", "s") != Hash("Hello  World", "s") {
		t.Fatal("whitespace must be folded before hashing")
	}
}

func TestParsePlanKeepsContentIdentity(t *testing.T) {
	raw := "# Plan: Sync\n\n**Status:** Draft\n**Owner:** Ada\n\n" +
		"## Constraints\n\nKeep it small.\n\n" +
		"### Task 1: One\n\nIntro.\n\n- [ ] **Step 1: alpha**\n\n  run it\n\n### Task 2: Two\n\n- [ ] **Step 1: beta**\n"
	built := BuildPlan(raw, "/x/p.md", "p", "2026-01-01T00:00:00", nil)
	if built.Title != "Plan: Sync" {
		t.Fatalf("title %q", built.Title)
	}
	var ids = map[string]string{}
	for _, s := range built.Sections {
		ids[s.Name] = s.ID
	}
	for _, name := range []string{"Constraints", "One", "Two"} {
		if ids[name] == "" {
			t.Fatalf("missing section %q in %+v", name, built.Sections)
		}
	}
	if ids["One"] == ids["Two"] {
		t.Fatal("tasks must not share an id")
	}

	// Inserting a task above must not move the existing ids.
	raw2 := strings.Replace(raw, "## Constraints", "### Task 0: Zero\n\n- [ ] **Step 1: z**\n\n## Constraints", 1)
	built2 := BuildPlan(raw2, "/x/p.md", "p", "2026-01-01T00:00:00", nil)
	for _, s := range built2.Sections {
		if s.Name == "One" && s.ID != ids["One"] {
			t.Fatalf("task id moved: %q -> %q", ids["One"], s.ID)
		}
		if s.Name == "Two" && s.ID != ids["Two"] {
			t.Fatalf("task id moved: %q -> %q", ids["Two"], s.ID)
		}
	}
}

func TestBuildPlanMarksEditablesAndSkipsCode(t *testing.T) {
	raw := "# P\n\n## A\n\nSome prose.\n\n```\ncode here\n```\n\n### Task 1: T\n\n- [ ] **Step 1: go**\n\nbody\n"
	built := BuildPlan(raw, "/x/p.md", "p", "2026-01-01T00:00:00", nil)
	body := built.BodyHTML
	if !strings.Contains(body, `data-sec="`) || !strings.Contains(body, `data-edit-id="`) {
		t.Fatal("sections or editables not marked")
	}
	if !strings.Contains(body, `data-step="`) {
		t.Fatal("steps not marked")
	}
	pre := body[strings.Index(body, "<pre>"):]
	pre = pre[:strings.Index(pre, "</pre>")]
	if strings.Contains(pre, "data-edit-id") {
		t.Fatal("code block must not be editable")
	}
}

func TestBuildDocStampsTables(t *testing.T) {
	raw := "# T\n\n## Numbers\n\n| Name | Note |\n| --- | --- |\n| a | `x` |\n"
	built := BuildDoc(raw, "/x/t.md", "t", "2026-01-01T00:00:00", nil)
	if built.Title != "T" {
		t.Fatalf("title %q", built.Title)
	}
	for _, want := range []string{"data-table-id=", "data-col-id=", `data-md="`} {
		if !strings.Contains(built.BodyHTML, want) {
			t.Fatalf("missing %s in %s", want, built.BodyHTML)
		}
	}
}

func TestBuildDocGlanceAndContents(t *testing.T) {
	raw := "# T\n\n**Status:** Draft\n\nContext line.\n\n## First\n\nx\n\n### Sub\n\ny\n\n## Second\n\nz\n"
	built := BuildDoc(raw, "/x/t.md", "t", "2026-01-01T00:00:00", nil)
	if len(built.Sections) < 3 {
		t.Fatalf("sections %+v", built.Sections)
	}
	html, err := Render(built, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `id="toc"`) || !strings.Contains(html, "has-toc") {
		t.Fatal("a document with several sections needs a contents rail")
	}
	if !strings.Contains(html, "At a glance") {
		t.Fatal("header fields must become At a glance")
	}
}

func TestBuildScreenOptionsAndExplain(t *testing.T) {
	raw := "---\nkind: options\nselect: one\n---\n\n## Choose one\n\n### Option A\n\nFast.\n\n### Option B\n\nSafe.\n"
	opts := BuildScreen(raw, "/x/s.md", "s", "2026-01-01T00:00:00")
	if opts.Select != "one" || len(opts.Actions) != 1 || opts.Actions[0].Label != "Copy answer" {
		t.Fatalf("options select=%q actions=%+v", opts.Select, opts.Actions)
	}
	explain := BuildScreen("# Explain\n\n## Why\n\nBecause.\n", "/x/e.md", "e", "2026-01-01T00:00:00")
	if len(explain.Actions) != 1 || explain.Actions[0].Label != "Copy questions" {
		t.Fatalf("an explainer asks questions: %+v", explain.Actions)
	}
}

func TestEscapingOfHeadingText(t *testing.T) {
	built := BuildPlan("# P\n\n## <img src=x onerror=\"alert(1)\">\n\nx\n", "/x/p.md", "p", "2026-01-01T00:00:00", nil)
	if strings.Contains(built.BodyHTML, "<img src=x") {
		t.Fatal("heading HTML must be escaped")
	}
	html, err := Render(built, "en")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<img src=x") {
		t.Fatal("title or contents leaked raw HTML")
	}
}

func TestSettingsRoundTripAndValidation(t *testing.T) {
	home := t.TempDir()
	cfg := Defaults()
	cfg.StaleHours = 48
	cfg.Language = "zh"
	if _, err := SaveSettings(cfg, home); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(home)
	if got.StaleHours != 48 || got.Language != "zh" || !got.Kinds["html"] {
		t.Fatalf("round trip %+v", got)
	}
	if _, err := SetValue("stale-hours", "0", home); err == nil {
		t.Fatal("0 is out of range")
	}
	if _, err := SetValue("language", "fr", home); err == nil {
		t.Fatal("fr is not a language")
	}
	if _, err := ApplySettings(map[string]any{"kinds": map[string]any{"nope": true}}, home); err == nil {
		t.Fatal("unknown kind must be refused")
	}
	if _, err := ApplySettings(map[string]any{"language": "en"}, home); err != nil {
		t.Fatal(err)
	}
	if LoadSettings(home).Kinds["md"] != true {
		t.Fatal("untouched kinds keep their value")
	}
}

func TestSettingsCleanIgnoresJunk(t *testing.T) {
	cfg := Clean(map[string]any{"stale_hours": 2.5, "auto_open": "yes", "language": "de"})
	if cfg.StaleHours != 96 || !cfg.AutoOpen || cfg.Language != "auto" {
		t.Fatalf("junk leaked in: %+v", cfg)
	}
	cfg = Clean(map[string]any{"stale_hours": float64(12), "kinds": map[string]any{"md": false}})
	if cfg.StaleHours != 12 || cfg.Kinds["md"] {
		t.Fatalf("valid values dropped: %+v", cfg)
	}
}

func TestDecodeUTF16AndMetaCharset(t *testing.T) {
	text := "<p>你好</p>"
	units := utf16.Encode([]rune(text))
	body := []byte{0xFF, 0xFE}
	for _, u := range units {
		body = append(body, byte(u), byte(u>>8))
	}
	got, name, bom := Decode(body)
	if name != "utf-16-le" || bom != 2 || !strings.Contains(got, "你好") {
		t.Fatalf("utf16 decode %q %q %d", got, name, bom)
	}

	cp := append([]byte(`<meta charset="windows-1252"><p>caf`), 0xE9)
	cp = append(cp, []byte("</p>")...)
	got, name, _ = Decode(cp)
	if name != "windows-1252" || !strings.Contains(got, "café") {
		t.Fatalf("cp1252 decode %q %q", got, name)
	}

	plain := []byte("<p>plain</p>")
	if name, _ := Sniff(plain); name != "utf-8" {
		t.Fatalf("default %q", name)
	}
}

func TestDraftsCountRounds(t *testing.T) {
	home := t.TempDir()
	rec := DraftOnBuild("slug-draft", 1000, home, 5000)
	if rec.Draft != 1 || rec.Pending != nil {
		t.Fatalf("fresh %+v", rec)
	}
	if _, err := DraftRequest("slug-draft", 1000, home, 6000); err != nil {
		t.Fatal(err)
	}
	rec = DraftOnBuild("slug-draft", 1000, home, 7000)
	if rec.Draft != 1 {
		t.Fatalf("unchanged source must not count a round: %+v", rec)
	}
	rec = DraftOnBuild("slug-draft", 2000, home, 8000)
	if rec.Draft != 2 || rec.Pending != nil {
		t.Fatalf("new source after a request counts: %+v", rec)
	}
	if _, err := DraftRequest("slug-draft", 2000, home, 9000); err != nil {
		t.Fatal(err)
	}
	if _, err := DraftCancel("slug-draft", home); err != nil {
		t.Fatal(err)
	}
	if LoadDraft("slug-draft", home).Pending != nil {
		t.Fatal("cancel clears pending")
	}
}

func TestBuildPageWritesAndReadsMeta(t *testing.T) {
	home := t.TempDir()
	src := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(src, []byte("# Note\n\n## A\n\nx\n\n## B\n\ny\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := BuildPage("doc", src, "note-test", "", home)
	if err != nil {
		t.Fatal(err)
	}
	if res.Slug != "note-test" || res.Kind != "doc" || res.Sections != 2 {
		t.Fatalf("result %+v", res)
	}
	meta := PageMeta(res.Path)
	if meta["source"] != strings.ReplaceAll(src, "\\", "/") {
		t.Fatalf("page meta source %v", meta["source"])
	}
	if meta["slug"] != "note-test" {
		t.Fatalf("page meta slug %v", meta["slug"])
	}
}

func TestBuildPageHonoursKindSwitch(t *testing.T) {
	home := t.TempDir()
	cfg := Defaults()
	cfg.Kinds["md"] = false
	if _, err := SaveSettings(cfg, home); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(src, []byte("# N\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := BuildPage("doc", src, "", "", home)
	var disabled *DisabledError
	if !errors.As(err, &disabled) || disabled.Setting != "md" {
		t.Fatalf("expected md disabled, got %v", err)
	}
}

func TestInjectProbeCarriesNonce(t *testing.T) {
	in := `<html><head><meta http-equiv="Content-Security-Policy" content="default-src 'self'; script-src 'nonce-abc'"><script nonce="abc">1</script></head><body></body></html>`
	out := injectProbe(rewriteMetaCSP(in, "xyz"), "xyz")
	if !strings.Contains(out, `nonce="xyz"`) || !strings.Contains(out, "probe") {
		t.Fatalf("probe not injected: %s", out)
	}
	if !strings.Contains(out, "nonce-xyz") {
		t.Fatal("the policy must learn the probe's nonce")
	}
	if !strings.Contains(out, `nonce="abc"`) || !strings.Contains(out, "nonce-abc") {
		t.Fatal("the page's own nonce must survive")
	}
}

func TestPlanPathOf(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".claude", "plans")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(dir, "2026-01-01-a.md")
	if err := os.WriteFile(plan, []byte("# p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Dir(filepath.Dir(filepath.Dir(dir)))
	if got := PlanPathOf(plan, cwd); got != plan {
		t.Fatalf("plan path %q", got)
	}
	plain := filepath.Join(cwd, "README.md")
	if err := os.WriteFile(plain, []byte("# r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := PlanPathOf(plain, cwd); got != "" {
		t.Fatalf("ordinary file %q", got)
	}
}

func TestSlugUsesParentAndBase(t *testing.T) {
	if s := SlugForPath(filepath.FromSlash("/tmp/Mein Dokument.md")); s != "tmp-mein-dokument" {
		t.Fatalf("doc slug %q", s)
	}
	if s := SlugFor(filepath.FromSlash("/tmp/Mein Dokument.md")); s != "mein-dokument" {
		t.Fatalf("plan slug %q", s)
	}
}

func TestServerRefusesForeignHostAndOrigin(t *testing.T) {
	s := NewReviewServer(t.TempDir())
	s.port, s.framePort = 7777, 7877

	req := httptest.NewRequest(http.MethodGet, "http://evil.example/api/health", nil)
	req.Host = "evil.example"
	rec := httptest.NewRecorder()
	s.handleMain(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign host got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7777/api/health", nil)
	req.Host = "127.0.0.1:7777"
	rec = httptest.NewRecorder()
	s.handleMain(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("health %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7777/api/settings", strings.NewReader("{}"))
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	s.handleMain(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign origin got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPut, "http://127.0.0.1:7777/api/settings", nil)
	req.Host = "127.0.0.1:7777"
	rec = httptest.NewRecorder()
	s.handleMain(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT got %d", rec.Code)
	}
}

func TestPagesPruneDropsOnlyOldPages(t *testing.T) {
	home := t.TempDir()
	src := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(src, []byte("# N\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := BuildPage("doc", src, "old-page", "", home)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := BuildPage("doc", src, "fresh-page", "", home)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-200 * time.Hour)
	if err := os.Chtimes(old.Path, past, past); err != nil {
		t.Fatal(err)
	}
	if n := PagesPrune(home, time.Now(), 96); n != 1 {
		t.Fatalf("pruned %d", n)
	}
	if _, err := os.Stat(old.Path); !os.IsNotExist(err) {
		t.Fatal("old page survived")
	}
	if _, err := os.Stat(fresh.Path); err != nil {
		t.Fatal("fresh page was pruned")
	}
}
