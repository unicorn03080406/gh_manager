package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetBlock(t *testing.T) {
	orig := "[user]\n\tname = me\n"
	once := setBlock(orig, "[include]\n\tpath = a")
	if !strings.HasPrefix(once, orig) || !strings.Contains(once, blockStart) {
		t.Fatalf("block not appended:\n%s", once)
	}
	if twice := setBlock(once, "[include]\n\tpath = a"); twice != once {
		t.Fatalf("not idempotent:\n%s\n---\n%s", once, twice)
	}
	changed := setBlock(once, "[include]\n\tpath = b")
	if strings.Count(changed, blockStart) != 1 || !strings.Contains(changed, "path = b") || strings.Contains(changed, "path = a") {
		t.Fatalf("block not replaced:\n%s", changed)
	}
	if back := setBlock(changed, ""); back != orig {
		t.Fatalf("removal did not restore original: %q", back)
	}
	crlf := "a\r\nb\r\n"
	if got := setBlock(setBlock(crlf, "x"), ""); got != crlf {
		t.Fatalf("CRLF roundtrip: %q", got)
	}
	unterminated := "x\n" + blockStart + "\nkeep me\n"
	if got := removeBlock(unterminated); got != unterminated {
		t.Fatalf("unterminated block must be left alone")
	}
}

func testConfig(t *testing.T) (*Config, string) {
	root := NormPath(t.TempDir())
	c := &Config{DefaultID: "me", Accounts: []Account{
		{ID: "me", Name: "Me", Email: "me@x"},
		{ID: "work", Name: "W", Email: "w@x", Login: "wlogin", Folders: []string{root + "/work"}},
		{ID: "client", Name: "C", Email: "c@x", Folders: []string{root + "/work/client-a", root + "/other/"}},
	}}
	c.Normalize()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return c, root
}

func TestResolve(t *testing.T) {
	c, root := testConfig(t)
	cases := map[string]string{
		root + "/work":                       "work",
		root + "/work/repo/sub":              "work",
		root + "/work/client-a/x":            "client", // most specific wins
		root + "/work/client-ab":             "work",   // prefix of a name is not a match
		root + "/other":                      "client",
		root + "/elsewhere":                  "me",
		filepath.FromSlash(root + "/work/x"): "work",
	}
	if CaseInsensitiveFS() {
		cases[strings.ToUpper(root)+"/WORK/x"] = "work"
	}
	for p, want := range cases {
		if a, _ := c.Resolve(p); a.ID != want {
			t.Errorf("Resolve(%s) = %s, want %s", p, a.ID, want)
		}
	}
}

func TestValidate(t *testing.T) {
	c, root := testConfig(t)
	c.Accounts[2].Folders = append(c.Accounts[2].Folders, root+"/work")
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "both") {
		t.Fatalf("expected duplicate-folder error, got %v", err)
	}
	c, _ = testConfig(t)
	c.Accounts[1].Folders = nil
	if err := c.Validate(); err == nil {
		t.Fatal("non-default account without folders must fail")
	}
	if Slug(" My Work.Account ") != "my-work-account" {
		t.Fatal(Slug(" My Work.Account "))
	}
}

func TestSetDefaultKeepsSignIn(t *testing.T) {
	c, _ := testConfig(t)
	if err := SetDefault(c, "work"); err != nil {
		t.Fatal(err)
	}
	if got := c.Account("me").GHConfigDir; got != SystemGHDir() {
		t.Fatalf("old default must keep gh's normal dir, got %q", got)
	}
	if got := c.Account("work").GHConfigDir; got != AccountGHDir("work") {
		t.Fatalf("new default must keep its own dir, got %q", got)
	}
}

func TestRenderGitconfig(t *testing.T) {
	c, root := testConfig(t)
	w := c.Account("work")
	w.SSHKey = "/keys/it's"
	g := RenderAccountGitconfig(w)
	for _, want := range []string{
		"name = \"W\"", "email = \"w@x\"",
		"[credential \"https://github.com\"]\n\thelper =\n\thelper = \"!GH_CONFIG_DIR='" + w.GHConfigDir + "'",
		"auth git-credential\"", "username = \"wlogin\"",
		`sshCommand = "ssh -i '/keys/it'\\''s' -o IdentitiesOnly=yes"`,
	} {
		if !strings.Contains(g, want) {
			t.Errorf("gitconfig missing %q:\n%s", want, g)
		}
	}
	block := RenderGlobalBlock(c)
	inc := strings.Index(block, "[include]")
	work := strings.Index(block, root+"/work/\"")
	client := strings.Index(block, root+"/work/client-a/\"")
	if inc < 0 || work < 0 || client < 0 || !(inc < work && work < client) {
		t.Fatalf("include order must be default, then least to most specific:\n%s", block)
	}
}

// TestGitHonoursConfig runs real git against generated files: identity and
// credential helper switch inside a scoped repo.
func TestGitHonoursConfig(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GHM_HOME", filepath.Join(home, ".config", "ghm"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "")
	os.Unsetenv("GIT_CONFIG_GLOBAL")
	c, root := testConfig(t)
	os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Old\n\temail = old@x\n"), 0o644)
	r := &Report{}
	if err := applyGit(c, r); err != nil {
		t.Fatal(err)
	}
	gitOut := func(dir string, args ...string) string {
		cmd := exec.Command(git, append([]string{"-C", dir}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v in %s: %v", args, dir, err)
		}
		return strings.TrimSpace(string(out))
	}
	for dir, email := range map[string]string{
		root + "/work/repo":          "w@x",
		root + "/work/client-a/repo": "c@x",
		root + "/elsewhere/repo":     "me@x",
	} {
		native := filepath.FromSlash(dir)
		os.MkdirAll(native, 0o755)
		gitOut(native, "init", "-q")
		if got := gitOut(native, "config", "user.email"); got != email {
			t.Errorf("%s: user.email = %s, want %s", dir, got, email)
		}
	}
	helpers := gitOut(filepath.FromSlash(root+"/work/repo"), "config", "--get-all", "credential.https://github.com.helper")
	lines := strings.Split(helpers, "\n")
	if !strings.Contains(lines[len(lines)-1], AccountGHDir("work")) {
		t.Errorf("last helper should be work's gh: %q", helpers)
	}
	// Re-applying is a no-op.
	r2 := &Report{}
	applyGit(c, r2)
	if len(r2.Changes) != 0 {
		t.Errorf("second apply changed: %v", r2.Changes)
	}
}

func TestHooks(t *testing.T) {
	c, root := testConfig(t)
	bash := renderPOSIXHook(c, false)
	if !strings.Contains(bash, foldKey("'"+root+"/work/client-a/'*)")) {
		t.Fatalf("bash hook missing client rule:\n%s", bash)
	}
	if strings.Index(bash, "client-a") > strings.Index(bash, foldKey(root+"/work/'*)")) {
		t.Fatal("more specific folder must come first")
	}
	sh, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" && os.Getenv("MSYSTEM") == "" && !strings.Contains(sh, "Git") {
		t.Skip("no usable bash")
	}
	hook := filepath.Join(t.TempDir(), "h.bash")
	os.WriteFile(hook, []byte(bash), 0o644)
	dir := filepath.Join(filepath.FromSlash(root), "work", "client-a", "deep")
	os.MkdirAll(dir, 0o755)
	out, err := exec.Command(sh, "-c", `. "$1"; cd "$2" && __ghm_update; echo "$GH_CONFIG_DIR"; cd / && __ghm_update; echo "[${GH_CONFIG_DIR-}]"`,
		"x", filepath.ToSlash(hook), filepath.ToSlash(dir)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(got) != 2 || got[0] != AccountGHDir("client") || got[1] != "[]" {
		t.Fatalf("hook output %q", out)
	}
}

func TestDeviceCodeParse(t *testing.T) {
	for _, line := range []string{
		"! One-time code (9266-594D) copied to clipboard",
		"! First copy your one-time code: 9266-594D",
	} {
		if m := codeRe.FindStringSubmatch(line); m == nil || m[1] != "9266-594D" {
			t.Errorf("no code in %q", line)
		}
	}
	if urlRe.FindString("Open this URL to continue in your web browser: https://github.com/login/device") != "https://github.com/login/device" {
		t.Error("url not found")
	}
}
