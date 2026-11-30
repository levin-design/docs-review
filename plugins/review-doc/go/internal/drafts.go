package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// The draft number behind a page's At a glance box (1.1.5).
// One record per page, ~/.review-doc/drafts/<slug>.json.

var slugRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

const keepDays = 30
const maxTime = int64(1e14)

// KV is one row of the At a glance box.
type KV struct{ Key, Value string }

type draftPending struct {
	SourceMtime int64 `json:"sourceMtime"`
}

type DraftRecord struct {
	Draft         int           `json:"draft"`
	FirstRendered int64         `json:"firstRendered"`
	Pending       *draftPending `json:"pending"`
}

func draftsDir(home string) string { return filepath.Join(orHome(home), "drafts") }

func orHome(home string) string {
	if home == "" {
		return HomeDir()
	}
	return home
}

func draftPath(slug, home string) (string, error) {
	if !slugRe.MatchString(slug) || onlyDots(slug) {
		return "", &SettingError{Message: "invalid slug " + strconv.Quote(slug)}
	}
	return filepath.Join(draftsDir(home), slug+".json"), nil
}

func onlyDots(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if r != '.' {
			return false
		}
	}
	return true
}

func nowMs() int64 { return time.Now().UnixMilli() }

func freshRecord(now int64) DraftRecord {
	return DraftRecord{Draft: 1, FirstRendered: now, Pending: nil}
}

func validTime(v int64) bool { return v > 0 && v < maxTime }

func LoadDraft(slug, home string) *DraftRecord {
	path, err := draftPath(slug, home)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rec DraftRecord
	if json.Unmarshal(data, &rec) != nil {
		return nil
	}
	if rec.Draft < 1 || !validTime(rec.FirstRendered) {
		return nil
	}
	if rec.Pending != nil && !validTime(rec.Pending.SourceMtime) {
		rec.Pending = nil
	}
	return &rec
}

func saveDraft(slug string, rec DraftRecord, home string) error {
	path, err := draftPath(slug, home)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".draft-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	data, err := json.Marshal(rec)
	if err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return Replace(name, path)
}

// DraftOnBuild counts up once a pending round meets a newer source; never raises.
func DraftOnBuild(slug string, sourceMtime int64, home string, now int64) DraftRecord {
	if now == 0 {
		now = nowMs()
	}
	rec := LoadDraft(slug, home)
	if rec == nil {
		fresh := freshRecord(now)
		_ = saveDraft(slug, fresh, home)
		return fresh
	}
	if rec.Pending != nil && sourceMtime > rec.Pending.SourceMtime {
		rec.Draft++
		rec.Pending = nil
		_ = saveDraft(slug, *rec, home)
	}
	return *rec
}

// DraftRequest records that Request changes was sent from a page built on sourceMtime.
func DraftRequest(slug string, sourceMtime int64, home string, now int64) (DraftRecord, error) {
	if _, err := draftPath(slug, home); err != nil {
		return DraftRecord{}, err
	}
	if now == 0 {
		now = nowMs()
	}
	rec := LoadDraft(slug, home)
	var out DraftRecord
	if rec == nil {
		out = freshRecord(now)
	} else {
		out = *rec
	}
	out.Pending = &draftPending{SourceMtime: sourceMtime}
	return out, saveDraft(slug, out, home)
}

// DraftCancel takes the request back. Nil when there is no record.
func DraftCancel(slug, home string) (*DraftRecord, error) {
	if _, err := draftPath(slug, home); err != nil {
		return nil, err
	}
	rec := LoadDraft(slug, home)
	if rec == nil {
		return nil, nil
	}
	if rec.Pending != nil {
		rec.Pending = nil
		if err := saveDraft(slug, *rec, home); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

// DraftPrune deletes records whose page is gone and that were last written keepDays ago.
func DraftPrune(home string, now time.Time) int {
	home = orHome(home)
	dir := draftsDir(home)
	cutoff := now.Add(-time.Duration(keepDays) * 24 * time.Hour)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	gone := 0
	for _, e := range entries {
		name := e.Name()
		if !hasSuffix(name, ".json") {
			continue
		}
		p := filepath.Join(dir, name)
		if _, err := os.Stat(filepath.Join(home, "pages", name[:len(name)-5]+".html")); err == nil {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.ModTime().Before(cutoff) {
			if os.Remove(p) == nil {
				gone++
			}
		}
	}
	return gone
}

// DraftCreated is ("Created", ms) where the filesystem records a creation time,
// else the first render under its own name.
func DraftCreated(sourcePath string, rec DraftRecord) (string, int64) {
	if info, err := os.Stat(sourcePath); err == nil {
		if ms, ok := birthMs(info); ok {
			return "Created", ms
		}
	}
	return "First reviewed", rec.FirstRendered
}

func fmtTime(ms int64) string {
	return time.UnixMilli(ms).Local().Format("02.01.2006 15:04")
}

// DraftFacts is the three rows the At a glance box ends with.
func DraftFacts(rec DraftRecord, sourcePath string, sourceMtime int64) []KV {
	label, ms := DraftCreated(sourcePath, rec)
	return []KV{
		{"Draft", strconv.Itoa(rec.Draft)},
		{label, fmtTime(ms)},
		{"Last edited", fmtTime(sourceMtime)},
	}
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}
