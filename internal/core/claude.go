package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Claude Code reads <project>/.claude/settings.local.json; its "env" applies
// to every command Claude runs there, so gh sees the account's config dir.

func claudeFile(folder string) string {
	return NormPath(filepath.Join(filepath.FromSlash(folder), ".claude", "settings.local.json"))
}

// setClaudeEnv sets (dir != "") or removes (dir == "") env.GH_CONFIG_DIR,
// keeping everything else in the file.
func setClaudeEnv(file, dir string) (bool, error) {
	native := filepath.FromSlash(file)
	settings := map[string]any{}
	if b, err := os.ReadFile(native); err == nil {
		if err := json.Unmarshal(b, &settings); err != nil {
			return false, err
		}
	} else if dir == "" {
		return false, nil
	}
	env, _ := settings["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	cur, _ := env["GH_CONFIG_DIR"].(string)
	if cur == dir {
		return false, nil
	}
	if dir == "" {
		delete(env, "GH_CONFIG_DIR")
	} else {
		env["GH_CONFIG_DIR"] = dir
	}
	if len(env) == 0 {
		delete(settings, "env")
	} else {
		settings["env"] = env
	}
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return false, err
	}
	return true, writeFileAtomic(native, append(b, '\n'), 0o644)
}

func applyClaude(c *Config, r *Report) {
	want := map[string]string{}
	for i := range c.Accounts {
		a := &c.Accounts[i]
		if !a.ClaudeSettings || a.ID == c.DefaultID {
			continue
		}
		for _, f := range a.Folders {
			if fileExists(filepath.FromSlash(f)) {
				want[claudeFile(f)] = GHDirOf(a)
			}
		}
	}
	for _, f := range c.Managed.ClaudeFiles {
		if _, ok := want[f]; !ok {
			if changed, err := setClaudeEnv(f, ""); err != nil {
				r.Warnf("could not clean %s: %v", f, err)
			} else if changed {
				r.Changef("removed GH_CONFIG_DIR from %s", f)
			}
		}
	}
	var files []string
	for f, dir := range want {
		changed, err := setClaudeEnv(f, dir)
		if err != nil {
			r.Warnf("could not update %s: %v", f, err)
			continue
		}
		files = append(files, f)
		if changed {
			r.Changef("set GH_CONFIG_DIR in %s", f)
		}
	}
	sort.Strings(files)
	c.Managed.ClaudeFiles = files
}
