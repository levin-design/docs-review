package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings live in ~/.review-doc/config.json, shared by the page, the server
// and the CLI.
type Settings struct {
	StaleHours  int             `json:"stale_hours"`
	AutoOpen    bool            `json:"auto_open"`
	ShowTips    bool            `json:"show_tips"`
	Kinds       map[string]bool `json:"kinds"`
	VSCodeAsked bool            `json:"vscode_asked"`
	Language    string          `json:"language"` // "auto", "en", "zh"
}

func Defaults() Settings {
	return Settings{
		StaleHours: 96, AutoOpen: true, ShowTips: true,
		Kinds:    map[string]bool{"md": true, "html": true, "plan": true, "choice": true},
		Language: "auto",
	}
}

type SettingError struct {
	Field   string
	Message string
}

func (e *SettingError) Error() string { return e.Message }

func (s Settings) clone() Settings {
	out := s
	out.Kinds = map[string]bool{}
	for k, v := range s.Kinds {
		out.Kinds[k] = v
	}
	return out
}

// Clean overlays every stored value that is valid onto the defaults.
func Clean(raw map[string]any) Settings {
	cfg := Defaults()
	if raw == nil {
		return cfg
	}
	if v, ok := raw["stale_hours"].(float64); ok && v == float64(int(v)) && v >= 1 && v <= 720 {
		cfg.StaleHours = int(v)
	} else if v, ok := raw["stale_hours"].(int); ok && v >= 1 && v <= 720 {
		cfg.StaleHours = v
	}
	for _, k := range []string{"auto_open", "show_tips", "vscode_asked"} {
		if v, ok := raw[k].(bool); ok {
			switch k {
			case "auto_open":
				cfg.AutoOpen = v
			case "show_tips":
				cfg.ShowTips = v
			case "vscode_asked":
				cfg.VSCodeAsked = v
			}
		}
	}
	if kinds, ok := raw["kinds"].(map[string]any); ok {
		for k := range cfg.Kinds {
			if v, ok := kinds[k].(bool); ok {
				cfg.Kinds[k] = v
			}
		}
	}
	if v, ok := raw["language"].(string); ok && (v == "auto" || v == "en" || v == "zh") {
		cfg.Language = v
	}
	return cfg
}

func LoadSettings(home string) Settings {
	if home == "" {
		home = HomeDir()
	}
	data, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		return Defaults()
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return Defaults()
	}
	return Clean(raw)
}

func SaveSettings(cfg Settings, home string) (Settings, error) {
	if home == "" {
		home = HomeDir()
	}
	clean := Clean(toRaw(cfg))
	path := ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return clean, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return clean, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(clean); err != nil {
		tmp.Close()
		return clean, err
	}
	if err := tmp.Close(); err != nil {
		return clean, err
	}
	return clean, Replace(name, path)
}

func toRaw(cfg Settings) map[string]any {
	kinds := map[string]any{}
	for k, v := range cfg.Kinds {
		kinds[k] = v
	}
	return map[string]any{
		"stale_hours": cfg.StaleHours, "auto_open": cfg.AutoOpen, "show_tips": cfg.ShowTips,
		"kinds": kinds, "vscode_asked": cfg.VSCodeAsked, "language": cfg.Language,
	}
}

var cliNames = map[string][]string{
	"stale-hours": {"stale_hours"}, "auto-open": {"auto_open"}, "tooltips": {"show_tips"},
	"md": {"kinds", "md"}, "html": {"kinds", "html"}, "plan": {"kinds", "plan"},
	"choice": {"kinds", "choice"}, "language": {"language"},
}

func SetValue(name, raw, home string) (Settings, error) {
	path, ok := cliNames[name]
	if !ok {
		return Settings{}, &SettingError{Message: "unknown setting " + name}
	}
	cfg := LoadSettings(home)
	switch path[0] {
	case "stale_hours":
		n, err := parseIntRange(raw, 1, 720)
		if err != nil {
			return cfg, &SettingError{Field: "stale-hours", Message: "stale-hours must be a whole number from 1 to 720"}
		}
		cfg.StaleHours = n
	case "language":
		switch raw {
		case "auto", "en", "zh":
			cfg.Language = raw
		default:
			return cfg, &SettingError{Field: "language", Message: "language must be auto, en or zh"}
		}
	case "kinds":
		b, ok := parseBool(raw)
		if !ok {
			return cfg, &SettingError{Field: path[1], Message: "expected on or off"}
		}
		cfg.Kinds[path[1]] = b
	default:
		b, ok := parseBool(raw)
		if !ok {
			return cfg, &SettingError{Field: path[0], Message: "expected on or off"}
		}
		switch path[0] {
		case "auto_open":
			cfg.AutoOpen = b
		case "show_tips":
			cfg.ShowTips = b
		}
	}
	return SaveSettings(cfg, home)
}

func ResetSettings(home string) (Settings, error) {
	old := LoadSettings(home)
	fresh := Defaults()
	fresh.VSCodeAsked = old.VSCodeAsked
	return SaveSettings(fresh, home)
}

// ApplySettings is a strict partial update for the server.
func ApplySettings(update map[string]any, home string) (Settings, error) {
	cfg := LoadSettings(home)
	for key, value := range update {
		switch key {
		case "stale_hours":
			n, ok := value.(float64)
			if !ok || n != float64(int(n)) || n < 1 || n > 720 {
				return cfg, &SettingError{Field: key, Message: "stale_hours must be a whole number from 1 to 720"}
			}
			cfg.StaleHours = int(n)
		case "auto_open", "show_tips":
			b, ok := value.(bool)
			if !ok {
				return cfg, &SettingError{Field: key, Message: key + " must be true or false"}
			}
			if key == "auto_open" {
				cfg.AutoOpen = b
			} else {
				cfg.ShowTips = b
			}
		case "kinds":
			m, ok := value.(map[string]any)
			if !ok {
				return cfg, &SettingError{Field: key, Message: "kinds must be an object"}
			}
			for k, v := range m {
				if _, known := cfg.Kinds[k]; !known {
					return cfg, &SettingError{Field: "kinds." + k, Message: "unknown kind " + k}
				}
				b, ok := v.(bool)
				if !ok {
					return cfg, &SettingError{Field: "kinds." + k, Message: "kinds." + k + " must be true or false"}
				}
				cfg.Kinds[k] = b
			}
		case "language":
			s, ok := value.(string)
			if !ok || (s != "auto" && s != "en" && s != "zh") {
				return cfg, &SettingError{Field: key, Message: "language must be auto, en or zh"}
			}
			cfg.Language = s
		default:
			return cfg, &SettingError{Field: key, Message: "unknown or read-only setting " + key}
		}
	}
	return SaveSettings(cfg, home)
}

func KindEnabled(name, home string) bool {
	return LoadSettings(home).Kinds[name]
}

func parseBool(raw string) (bool, bool) {
	switch lower(raw) {
	case "on", "true", "1", "yes":
		return true, true
	case "off", "false", "0", "no":
		return false, true
	}
	return false, false
}

func parseIntRange(raw string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, err
	}
	if n < lo || n > hi {
		return 0, errors.New("out of range")
	}
	return n, nil
}
