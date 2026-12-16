// Package core holds everything ghm does to the machine: the account model,
// git config generation, gh auth, SSH keys and shell hooks. The GUI and the
// CLI are thin layers over it.
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Account is one GitHub identity and the folders it owns.
type Account struct {
	ID    string `json:"id"`    // short slug: "work", "oss"; names generated files
	Login string `json:"login"` // GitHub username, filled in after sign-in
	Name  string `json:"name"`  // git user.name
	Email string `json:"email"` // git user.email

	// GHConfigDir is the account's own gh config dir (GH_CONFIG_DIR).
	// Empty means gh's normal config dir; only the default account may use that.
	GHConfigDir string `json:"ghConfigDir"`

	SSHKey string `json:"sshKey"` // private key path; empty = no core.sshCommand

	Folders []string `json:"folders"` // scoped folders (ignored for the default account)

	// ClaudeSettings writes GH_CONFIG_DIR into <folder>/.claude/settings.local.json
	// so Claude Code sessions in the folder run gh as this account.
	ClaudeSettings bool `json:"claudeSettings"`
}

// Config is the whole state ghm manages.
type Config struct {
	DefaultID  string    `json:"defaultId"`
	Accounts   []Account `json:"accounts"`
	ShellHooks bool      `json:"shellHooks"`

	// Managed records files ghm wrote outside its own dir, so it can undo them.
	Managed Managed `json:"managed"`
}

type Managed struct {
	ClaudeFiles []string `json:"claudeFiles"`
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Slug turns a label into a valid account id.
func Slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

func (c *Config) Account(id string) *Account {
	for i := range c.Accounts {
		if c.Accounts[i].ID == id {
			return &c.Accounts[i]
		}
	}
	return nil
}

func (c *Config) Default() *Account { return c.Account(c.DefaultID) }

// SetDefault makes id the default account. Every account keeps the gh config
// dir it already has (and with it its sign-in): an empty dir is pinned to
// gh's normal dir before it stops being the default.
func SetDefault(c *Config, id string) error {
	if c.Account(id) == nil {
		return fmt.Errorf("no account %s", id)
	}
	for i := range c.Accounts {
		if c.Accounts[i].GHConfigDir == "" && c.Accounts[i].ID != id {
			c.Accounts[i].GHConfigDir = SystemGHDir()
		}
	}
	c.DefaultID = id
	return nil
}

// Normalize cleans paths and fills defaults in place.
func (c *Config) Normalize() {
	for i := range c.Accounts {
		a := &c.Accounts[i]
		a.ID = strings.TrimSpace(a.ID)
		a.Name = strings.TrimSpace(a.Name)
		a.Email = strings.TrimSpace(a.Email)
		a.Login = strings.TrimSpace(a.Login)
		a.SSHKey = NormPath(a.SSHKey)
		a.GHConfigDir = NormPath(a.GHConfigDir)
		if a.ID != c.DefaultID && a.GHConfigDir == "" {
			a.GHConfigDir = AccountGHDir(a.ID)
		}
		seen := map[string]bool{}
		var fs []string
		for _, f := range a.Folders {
			f = NormPath(f)
			if f == "" || seen[foldKey(f)] {
				continue
			}
			seen[foldKey(f)] = true
			fs = append(fs, f)
		}
		sort.Strings(fs)
		a.Folders = fs
	}
	if c.Default() == nil && len(c.Accounts) > 0 {
		c.DefaultID = c.Accounts[0].ID
	}
}

// Validate reports problems that would make Apply write a broken setup.
func (c *Config) Validate() error {
	var errs []string
	ids := map[string]bool{}
	owner := map[string]string{}
	dirs := map[string]string{}
	for _, a := range c.Accounts {
		if !idRe.MatchString(a.ID) {
			errs = append(errs, fmt.Sprintf("account id %q: use lowercase letters, digits, - or _", a.ID))
		}
		if ids[a.ID] {
			errs = append(errs, fmt.Sprintf("account id %q is used twice", a.ID))
		}
		ids[a.ID] = true
		if a.Name == "" || a.Email == "" {
			errs = append(errs, fmt.Sprintf("%s: git name and email are required", a.ID))
		}
		if d := foldKey(a.GHConfigDir); d != "" {
			if other, ok := dirs[d]; ok {
				errs = append(errs, fmt.Sprintf("%s and %s share the gh config dir %s", other, a.ID, a.GHConfigDir))
			}
			dirs[d] = a.ID
		}
		if a.ID == c.DefaultID {
			continue
		}
		if len(a.Folders) == 0 {
			errs = append(errs, fmt.Sprintf("%s: add at least one folder (only the default account works without one)", a.ID))
		}
		for _, f := range a.Folders {
			if !filepath.IsAbs(filepath.FromSlash(f)) {
				errs = append(errs, fmt.Sprintf("%s: folder %q is not an absolute path", a.ID, f))
			}
			if other, ok := owner[foldKey(f)]; ok {
				errs = append(errs, fmt.Sprintf("folder %s is assigned to both %s and %s", f, other, a.ID))
			}
			owner[foldKey(f)] = a.ID
		}
	}
	if len(c.Accounts) > 0 && c.Default() == nil {
		errs = append(errs, "no default account selected")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}

// Rule maps a folder to the account that owns it.
type Rule struct {
	Folder  string
	Account *Account
}

// Rules returns folder rules, longest folder first (most specific wins).
func (c *Config) Rules() []Rule {
	var rs []Rule
	for i := range c.Accounts {
		a := &c.Accounts[i]
		if a.ID == c.DefaultID {
			continue
		}
		for _, f := range a.Folders {
			rs = append(rs, Rule{f, a})
		}
	}
	sort.SliceStable(rs, func(i, j int) bool { return len(rs[i].Folder) > len(rs[j].Folder) })
	return rs
}

// Resolve returns the account that applies at path, and the matching folder
// ("" when the default account applies).
func (c *Config) Resolve(path string) (*Account, string) {
	p := foldKey(NormPath(path))
	for _, r := range c.Rules() {
		f := foldKey(r.Folder)
		if p == f || strings.HasPrefix(p, strings.TrimSuffix(f, "/")+"/") {
			return r.Account, r.Folder
		}
	}
	return c.Default(), ""
}

// ConfigPath is where ghm keeps its own state.
func ConfigPath() string { return filepath.Join(GhmDir(), "config.json") }

// Load reads the config; a missing file gives an empty config.
func Load() (*Config, error) {
	c := &Config{ShellHooks: true}
	b, err := os.ReadFile(ConfigPath())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("reading %s: %w", ConfigPath(), err)
	}
	c.Normalize()
	return c, nil
}

func Save(c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(ConfigPath(), append(b, '\n'), 0o600)
}
