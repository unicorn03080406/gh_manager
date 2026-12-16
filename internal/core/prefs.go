package core

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Prefs are UI preferences, kept apart from config.json so a theme change
// never counts as an unapplied change.
type Prefs struct {
	Theme string `json:"theme"` // "system" (default), "light" or "dark"
}

func prefsPath() string { return filepath.Join(GhmDir(), "ui.json") }

func LoadPrefs() Prefs {
	p := Prefs{Theme: "system"}
	if b, err := os.ReadFile(prefsPath()); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	switch p.Theme {
	case "light", "dark", "system":
	default:
		p.Theme = "system"
	}
	return p
}

func SavePrefs(p Prefs) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(prefsPath(), append(b, '\n'), 0o644)
}
