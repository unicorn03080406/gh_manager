package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"ghmanager/internal/core"
)

// App is the API the web frontend calls (window.go.main.App.*). The frontend
// keeps a working copy of the config and sends it back on Apply; methods that
// take a config check the unsaved copy, not the file.
type App struct {
	ctx context.Context

	mu          sync.Mutex
	loginCancel context.CancelFunc
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.applyWindowTheme(core.LoadPrefs().Theme)
}

func (a *App) GetPrefs() core.Prefs { return core.LoadPrefs() }

// SetTheme stores "system", "light" or "dark" and matches the native title bar.
func (a *App) SetTheme(theme string) error {
	p := core.LoadPrefs()
	p.Theme = theme
	if err := core.SavePrefs(p); err != nil {
		return err
	}
	a.applyWindowTheme(core.LoadPrefs().Theme)
	return nil
}

func (a *App) applyWindowTheme(theme string) {
	if a.ctx == nil {
		return
	}
	switch theme {
	case "light":
		wr.WindowSetLightTheme(a.ctx)
	case "dark":
		wr.WindowSetDarkTheme(a.ctx)
	default:
		wr.WindowSetSystemDefaultTheme(a.ctx)
	}
}

type EnvInfo struct {
	OS              string `json:"os"`
	GhPath          string `json:"ghPath"`
	GitPath         string `json:"gitPath"`
	GhInstalled     bool   `json:"ghInstalled"`
	GitInstalled    bool   `json:"gitInstalled"`
	SystemGHDir     string `json:"systemGhDir"`
	GlobalGitconfig string `json:"globalGitconfig"`
	GhmDir          string `json:"ghmDir"`
	Home            string `json:"home"`
}

type State struct {
	Config   *core.Config `json:"config"`
	Env      EnvInfo      `json:"env"`
	FirstRun bool         `json:"firstRun"` // config was built from the machine, not saved yet
}

func (a *App) GetState() (*State, error) {
	c, err := core.Load()
	if err != nil {
		return nil, err
	}
	s := &State{Config: c, Env: EnvInfo{
		OS: runtime.GOOS, GhPath: core.GhPath(), GitPath: core.GitPath(),
		GhInstalled: core.Installed("gh"), GitInstalled: core.Installed("git"),
		SystemGHDir: core.SystemGHDir(), GlobalGitconfig: core.NormPath(core.GlobalGitconfig()),
		GhmDir: core.NormPath(core.GhmDir()), Home: core.NormPath(core.Home()),
	}}
	if len(c.Accounts) == 0 {
		s.Config = core.Bootstrap()
		s.FirstRun = true
	}
	return s, nil
}

type ApplyResult struct {
	Report *core.Report `json:"report"`
	Config *core.Config `json:"config"`
}

func (a *App) SaveAndApply(c core.Config) (*ApplyResult, error) {
	r, err := core.Apply(&c)
	return &ApplyResult{Report: r, Config: &c}, err
}

// Validate returns "" or the problems Apply would refuse.
func (a *App) Validate(c core.Config) string {
	c.Normalize()
	if err := c.Validate(); err != nil {
		return err.Error()
	}
	return ""
}

func (a *App) Statuses(c core.Config) []core.AccountStatus {
	c.Normalize()
	return core.Statuses(&c)
}

func (a *App) AccountStatus(c core.Config, id string) (core.AccountStatus, error) {
	c.Normalize()
	acc := c.Account(id)
	if acc == nil {
		return core.AccountStatus{}, errors.New("no such account")
	}
	return core.StatusOf(&c, acc), nil
}

func (a *App) SetDefault(c core.Config, id string) (*core.Config, error) {
	err := core.SetDefault(&c, id)
	return &c, err
}

func (a *App) AccountGHDir(id string) string { return core.AccountGHDir(id) }

func (a *App) Slug(s string) string { return core.Slug(s) }

func ghDir(dir string) string {
	if dir == "" {
		return core.SystemGHDir()
	}
	return dir
}

// StartLogin runs gh's browser sign-in in the background and reports through
// the "login" event: {stage: "code"|"line"|"done", ...}.
func (a *App) StartLogin(dir string) {
	a.CancelLogin()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.loginCancel = cancel
	a.mu.Unlock()
	dir = ghDir(dir)
	go func() {
		defer cancel()
		err := core.LoginWeb(ctx, dir,
			func(code, url string) {
				wr.ClipboardSetText(a.ctx, code)
				wr.EventsEmit(a.ctx, "login", map[string]any{"stage": "code", "code": code, "url": url})
				wr.BrowserOpenURL(a.ctx, url)
			},
			func(line string) { wr.EventsEmit(a.ctx, "login", map[string]any{"stage": "line", "line": line}) })
		ev := map[string]any{"stage": "done", "dir": dir}
		if err != nil {
			ev["error"] = err.Error()
		} else if u, err := core.WhoAmI(dir); err != nil {
			ev["error"] = err.Error()
		} else {
			ev["user"] = u
			ev["noreply"] = u.NoReplyEmail()
		}
		wr.EventsEmit(a.ctx, "login", ev)
	}()
}

func (a *App) CancelLogin() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loginCancel != nil {
		a.loginCancel()
		a.loginCancel = nil
	}
}

type LoginResult struct {
	User    *core.GHUser `json:"user"`
	NoReply string       `json:"noreply"`
}

func (a *App) LoginWithToken(dir, token string) (*LoginResult, error) {
	dir = ghDir(dir)
	if err := core.LoginToken(dir, token); err != nil {
		return nil, err
	}
	return a.WhoAmI(dir)
}

func (a *App) WhoAmI(dir string) (*LoginResult, error) {
	u, err := core.WhoAmI(ghDir(dir))
	if err != nil {
		return nil, err
	}
	return &LoginResult{u, u.NoReplyEmail()}, nil
}

func (a *App) Logout(dir, login string) error { return core.Logout(ghDir(dir), login) }

// RemoveAuth signs out and deletes a non-default gh config dir.
func (a *App) RemoveAuth(dir, login string) error {
	if dir == "" || core.NormPath(dir) == core.SystemGHDir() {
		return errors.New("refusing to delete gh's normal config dir")
	}
	_ = core.Logout(dir, login)
	return os.RemoveAll(filepath.FromSlash(dir))
}

type SSHResult struct {
	Path     string `json:"path"`
	Uploaded bool   `json:"uploaded"`
	Error    string `json:"error"`
}

// GenerateSSHKey creates ~/.ssh/ghm_<id>_ed25519 and adds it to the GitHub
// account signed in to dir. A failed upload still returns the key path.
func (a *App) GenerateSSHKey(id, email, dir string) (*SSHResult, error) {
	path := core.DefaultSSHKeyPath(id)
	if err := core.GenerateSSHKey(path, email); err != nil {
		return nil, err
	}
	res := &SSHResult{Path: path}
	host, _ := os.Hostname()
	if err := core.AddSSHKey(ghDir(dir), filepath.FromSlash(path)+".pub", "ghm "+id+" @ "+host); err != nil {
		res.Error = err.Error()
	} else {
		res.Uploaded = true
	}
	return res, nil
}

func (a *App) UploadSSHKey(id, keyPath, dir string) error {
	host, _ := os.Hostname()
	return core.AddSSHKey(ghDir(dir), filepath.FromSlash(keyPath)+".pub", "ghm "+id+" @ "+host)
}

func (a *App) TestSSH(keyPath string) (string, error) { return core.TestSSH(keyPath) }

func (a *App) PickFolder(title string) (string, error) {
	p, err := wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: title, DefaultDirectory: core.Home()})
	return core.NormPath(p), err
}

func (a *App) PickFile(title string) (string, error) {
	p, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: title, DefaultDirectory: filepath.Join(core.Home(), ".ssh"), ShowHiddenFiles: true})
	return core.NormPath(p), err
}

func (a *App) Resolve(c core.Config, path string) core.Resolution {
	c.Normalize()
	return core.Resolve(&c, path)
}

func (a *App) Doctor(c core.Config) []core.Check {
	c.Normalize()
	return core.Doctor(&c)
}

func (a *App) ImportCandidates(c core.Config) []string { return core.ImportCandidates(&c) }

func (a *App) ImportLogin(c core.Config, login string) (*core.Account, error) {
	return core.ImportLogin(&c, login)
}

func (a *App) HookStatus() map[string]bool { return core.HookStatus() }

func (a *App) Uninstall() (*core.Report, error) {
	c, err := core.Load()
	if err != nil {
		return nil, err
	}
	r := core.Uninstall(c)
	c.ShellHooks = false
	return r, core.Save(c)
}

// Reveal opens a folder or file's folder in the system file manager.
func (a *App) Reveal(path string) error {
	p := filepath.FromSlash(path)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		p = filepath.Dir(p)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", p)
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	return cmd.Start()
}
