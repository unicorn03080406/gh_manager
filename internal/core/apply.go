package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Report is what Apply did.
type Report struct {
	Changes  []string `json:"changes"`
	Warnings []string `json:"warnings"`
}

func (r *Report) Changef(f string, a ...any) { r.Changes = append(r.Changes, fmt.Sprintf(f, a...)) }
func (r *Report) Warnf(f string, a ...any)   { r.Warnings = append(r.Warnings, fmt.Sprintf(f, a...)) }

// Apply validates c, writes every managed file and saves c. Running it twice
// changes nothing the second time.
func Apply(c *Config) (*Report, error) {
	c.Normalize()
	if err := c.Validate(); err != nil {
		return nil, err
	}
	r := &Report{}
	for i := range c.Accounts {
		a := &c.Accounts[i]
		if a.GHConfigDir != "" {
			if err := os.MkdirAll(filepath.FromSlash(a.GHConfigDir), 0o700); err != nil {
				return nil, err
			}
		}
		if a.ID != c.DefaultID {
			for _, f := range a.Folders {
				if !fileExists(filepath.FromSlash(f)) {
					r.Warnf("%s: folder %s does not exist yet (the rule still applies once it does)", a.ID, f)
				}
			}
		}
		if a.SSHKey != "" && !fileExists(filepath.FromSlash(a.SSHKey)) {
			r.Warnf("%s: SSH key %s not found", a.ID, a.SSHKey)
		}
	}
	if err := applyGit(c, r); err != nil {
		return r, err
	}
	applyHooks(c, r)
	applyClaude(c, r)
	if err := Save(c); err != nil {
		return r, err
	}
	if len(r.Changes) == 0 {
		r.Changes = append(r.Changes, "everything was already up to date")
	}
	return r, nil
}

// Uninstall removes everything ghm wrote outside its own dir. gh logins and
// SSH keys are left alone.
func Uninstall(c *Config) *Report {
	r := &Report{}
	gc := GlobalGitconfig()
	if changed, err := updateFileBlock(gc, ""); err != nil {
		r.Warnf("%s: %v", gc, err)
	} else if changed {
		r.Changef("removed ghm block from %s", NormPath(gc))
	}
	off := *c
	off.ShellHooks = false
	off.Accounts = nil
	applyHooks(&off, r)
	off.Managed = c.Managed
	applyClaude(&off, r)
	c.Managed = off.Managed
	os.RemoveAll(GitDir())
	return r
}

// AccountStatus is the live state of one account.
type AccountStatus struct {
	ID          string   `json:"id"`
	GHDir       string   `json:"ghDir"`
	Logins      []string `json:"logins"`
	ActiveLogin string   `json:"activeLogin"`
	User        *GHUser  `json:"user"`
	TokenError  string   `json:"tokenError"`
	Problems    []string `json:"problems"`
}

func StatusOf(c *Config, a *Account) AccountStatus {
	s := AccountStatus{ID: a.ID, GHDir: GHDirOf(a)}
	s.Logins, s.ActiveLogin = Logins(s.GHDir)
	if s.ActiveLogin == "" {
		s.Problems = append(s.Problems, "not signed in to GitHub")
	} else if u, err := WhoAmI(s.GHDir); err != nil {
		s.TokenError = err.Error()
		s.Problems = append(s.Problems, "token does not work: "+err.Error())
	} else {
		s.User = u
		if a.Login != "" && !strings.EqualFold(a.Login, u.Login) {
			s.Problems = append(s.Problems, fmt.Sprintf("gh is signed in as %s, but the account expects %s", u.Login, a.Login))
		}
	}
	if a.SSHKey != "" && !fileExists(filepath.FromSlash(a.SSHKey)) {
		s.Problems = append(s.Problems, "SSH key not found: "+a.SSHKey)
	}
	if b, err := os.ReadFile(filepath.FromSlash(AccountGitconfig(a.ID))); err != nil || string(b) != RenderAccountGitconfig(a) {
		s.Problems = append(s.Problems, "git config not applied yet")
	}
	return s
}

// Statuses checks every account in parallel (each check calls the API).
func Statuses(c *Config) []AccountStatus {
	out := make([]AccountStatus, len(c.Accounts))
	var wg sync.WaitGroup
	for i := range c.Accounts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out[i] = StatusOf(c, &c.Accounts[i])
		}(i)
	}
	wg.Wait()
	return out
}

// Check is one line of the doctor report.
type Check struct {
	OK     bool   `json:"ok"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func Doctor(c *Config) []Check {
	var cs []Check
	add := func(ok bool, title, detail string) { cs = append(cs, Check{ok, title, detail}) }

	if out, err := toolVersion("git", "--version"); err != nil {
		add(false, "git", "git not found on PATH")
	} else {
		add(true, "git", out)
	}
	if out, err := toolVersion("gh", "--version"); err != nil {
		add(false, "GitHub CLI", "gh not found: install it from https://cli.github.com")
	} else {
		add(true, "GitHub CLI", strings.SplitN(out, "\n", 2)[0]+" at "+GhPath())
	}
	gc := GlobalGitconfig()
	b, _ := os.ReadFile(gc)
	if len(c.Accounts) == 0 {
		add(false, "accounts", "no accounts yet")
	} else if string(b) == setBlock(string(b), RenderGlobalBlock(c)) {
		add(true, "global git config", NormPath(gc)+" has the current ghm block")
	} else {
		add(false, "global git config", NormPath(gc)+" is not up to date: apply changes")
	}
	if c.ShellHooks {
		for name, ok := range HookStatus() {
			add(ok, "shell hook", name)
		}
	}
	for _, s := range Statuses(c) {
		if len(s.Problems) == 0 {
			login := s.ActiveLogin
			add(true, "account "+s.ID, "signed in as "+login+" ("+s.GHDir+")")
		} else {
			add(false, "account "+s.ID, strings.Join(s.Problems, "; "))
		}
	}
	return cs
}

func toolVersion(tool string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := command(ctx, lookTool(tool), args...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Resolution explains which account applies at a path and what git reports.
type Resolution struct {
	Path        string `json:"path"`
	AccountID   string `json:"accountId"`
	Folder      string `json:"folder"` // matching rule; "" = default account
	GHDir       string `json:"ghDir"`
	InRepo      bool   `json:"inRepo"`
	GitName     string `json:"gitName"`
	GitEmail    string `json:"gitEmail"`
	GitHelper   string `json:"gitHelper"`
	GitSSH      string `json:"gitSsh"`
	GitMismatch string `json:"gitMismatch"`
}

func Resolve(c *Config, path string) Resolution {
	path = NormPath(path)
	res := Resolution{Path: path}
	a, folder := c.Resolve(path)
	if a == nil {
		return res
	}
	res.AccountID, res.Folder, res.GHDir = a.ID, folder, GHDirOf(a)
	dir := filepath.FromSlash(path)
	if !fileExists(dir) {
		return res
	}
	if _, err := gitIn(dir, "rev-parse", "--git-dir"); err != nil {
		return res // includeIf gitdir only applies inside a repository
	}
	res.InRepo = true
	res.GitName, _ = gitIn(dir, "config", "user.name")
	res.GitEmail, _ = gitIn(dir, "config", "user.email")
	helpers, _ := gitIn(dir, "config", "--get-all", "credential.https://github.com.helper")
	hs := strings.Split(helpers, "\n")
	res.GitHelper = hs[len(hs)-1]
	res.GitSSH, _ = gitIn(dir, "config", "core.sshCommand")
	if res.GitEmail != a.Email {
		res.GitMismatch = fmt.Sprintf("git uses %s here, expected %s (apply changes, or a repo-level user.email overrides it)", res.GitEmail, a.Email)
	}
	return res
}

func gitIn(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := command(ctx, GitPath(), append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Bootstrap builds a first config from what is already on the machine: gh's
// current login becomes the default account, with the global git identity.
func Bootstrap() *Config {
	c := &Config{ShellHooks: true}
	_, active := Logins(SystemGHDir())
	name, _ := globalGit("user.name")
	email, _ := globalGit("user.email")
	if active == "" && name == "" {
		return c
	}
	id := Slug(active)
	if id == "" {
		id = "personal"
	}
	a := Account{ID: id, Login: active, Name: name, Email: email}
	if u, err := WhoAmI(SystemGHDir()); err == nil {
		if a.Name == "" {
			a.Name = firstNonEmpty(u.Name, u.Login)
		}
		if a.Email == "" {
			a.Email = firstNonEmpty(u.Email, u.NoReplyEmail())
		}
	}
	c.Accounts = []Account{a}
	c.DefaultID = id
	return c
}

func globalGit(key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Read the global file only, so ghm's own include does not echo back.
	cmd := command(ctx, GitPath(), "config", "--file", GlobalGitconfig(), "--no-includes", key)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// ImportCandidates are logins in gh's normal config dir that no account uses
// yet (gh can hold several there, but only one is active at a time).
func ImportCandidates(c *Config) []string {
	logins, _ := Logins(SystemGHDir())
	used := map[string]bool{}
	for _, a := range c.Accounts {
		used[strings.ToLower(a.Login)] = true
	}
	var out []string
	for _, l := range logins {
		if !used[strings.ToLower(l)] {
			out = append(out, l)
		}
	}
	return out
}

// ImportLogin copies a login from gh's normal dir into a new account dir.
// It returns the account to add; the caller assigns folders and applies.
func ImportLogin(c *Config, login string) (*Account, error) {
	id := Slug(login)
	for n := 2; c.Account(id) != nil; n++ {
		id = fmt.Sprintf("%s-%d", Slug(login), n)
	}
	tok, err := Token(SystemGHDir(), login)
	if err != nil {
		return nil, err
	}
	dir := AccountGHDir(id)
	if err := LoginToken(dir, tok); err != nil {
		return nil, err
	}
	a := &Account{ID: id, Login: login, GHConfigDir: dir}
	if u, err := WhoAmI(dir); err == nil {
		a.Name = firstNonEmpty(u.Name, u.Login)
		a.Email = firstNonEmpty(u.Email, u.NoReplyEmail())
	}
	return a, nil
}

// Installed reports whether a tool is on PATH (for the GUI's first screen).
func Installed(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil || lookTool(tool) != tool
}
