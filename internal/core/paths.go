package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Home is the user's home dir as git sees it (git honours HOME on Windows too).
func Home() string {
	if h := os.Getenv("HOME"); h != "" && runtime.GOOS == "windows" {
		return h
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

// GhmDir holds config.json, generated git configs and shell hooks.
// ~/.config/ghm on every OS, next to the gh-<id> dirs.
func GhmDir() string {
	if x := os.Getenv("GHM_HOME"); x != "" {
		return x
	}
	return filepath.Join(Home(), ".config", "ghm")
}

// AccountGHDir is the gh config dir ghm gives a non-default account.
func AccountGHDir(id string) string {
	return NormPath(filepath.Join(Home(), ".config", "gh-"+id))
}

// SystemGHDir is gh's own config dir, ignoring GH_CONFIG_DIR (which a ghm
// shell hook may have set for the current folder).
func SystemGHDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return NormPath(filepath.Join(x, "gh"))
	}
	if runtime.GOOS == "windows" {
		if a := os.Getenv("AppData"); a != "" {
			return NormPath(filepath.Join(a, "GitHub CLI"))
		}
	}
	return NormPath(filepath.Join(Home(), ".config", "gh"))
}

// GHDirOf is the effective gh config dir for an account.
func GHDirOf(a *Account) string {
	if a.GHConfigDir != "" {
		return a.GHConfigDir
	}
	return SystemGHDir()
}

// GlobalGitconfig is the file `git config --global` would write.
func GlobalGitconfig() string {
	home := filepath.Join(Home(), ".gitconfig")
	if fileExists(home) {
		return home
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(Home(), ".config")
	}
	if x := filepath.Join(xdg, "git", "config"); fileExists(x) {
		return x
	}
	return home
}

// NormPath makes a path absolute, cleaned, forward-slashed, without a
// trailing slash, with ~ expanded. Forward slashes are what git config,
// Git Bash and PowerShell all accept.
func NormPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(Home(), p[1:])
	}
	if abs, err := filepath.Abs(filepath.FromSlash(p)); err == nil {
		p = abs
	}
	p = filepath.ToSlash(filepath.Clean(p))
	if runtime.GOOS == "windows" && len(p) >= 2 && p[1] == ':' {
		p = strings.ToUpper(p[:1]) + p[1:]
	}
	if len(p) > 1 && strings.HasSuffix(p, "/") && !strings.HasSuffix(p, ":/") {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

// CaseInsensitiveFS is true where folder matching ignores case.
func CaseInsensitiveFS() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

func foldKey(p string) string {
	if CaseInsensitiveFS() {
		return strings.ToLower(p)
	}
	return p
}

// GhPath is the absolute path to gh, or "gh" when it is not on PATH.
func GhPath() string { return lookTool("gh") }

func GitPath() string { return lookTool("git") }

func lookTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return filepath.ToSlash(abs)
		}
		return filepath.ToSlash(p)
	}
	// GUI apps on macOS start without the shell PATH.
	for _, d := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/home/linuxbrew/.linuxbrew/bin"} {
		if p := filepath.Join(d, name); fileExists(p) {
			return p
		}
	}
	return name
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".ghm-tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// writeIfChanged writes only when content differs. It reports whether it wrote.
func writeIfChanged(path string, data []byte, perm os.FileMode) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && string(old) == string(data) {
		return false, nil
	}
	return true, writeFileAtomic(path, data, perm)
}
