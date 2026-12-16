// ghmctl is the command-line twin of the ghm GUI, for machines without a
// desktop and for scripts. Both edit the same ~/.config/ghm/config.json.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ghmanager/internal/core"
)

const usage = `ghmctl - scope GitHub accounts (gh + git) to folders

Usage:
  ghmctl list                         accounts and their folders
  ghmctl which [path]                 account that applies at path (default: current dir)
  ghmctl doctor                       check gh, git, hooks and every account
  ghmctl apply                        (re)write git config, hooks and Claude settings

  ghmctl add <id> --name N --email E [--folder DIR]... [--default] [--ssh-key PATH] [--claude]
  ghmctl edit <id> [--name N] [--email E] [--ssh-key PATH] [--claude=true|false]
  ghmctl remove <id> [--logout]
  ghmctl login <id>                   run 'gh auth login' for the account (interactive)
  ghmctl folder add|rm <id> <dir>
  ghmctl default <id>
  ghmctl hooks on|off
  ghmctl env [path]                   print 'export GH_CONFIG_DIR=...' for eval
  ghmctl uninstall                    remove everything ghm wrote (keeps gh logins and keys)

Changes are applied immediately.`

func main() {
	if len(os.Args) < 2 {
		fmt.Println(usage)
		return
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	c, err := core.Load()
	if err != nil {
		return err
	}
	if len(c.Accounts) == 0 && cmd != "help" && cmd != "-h" && cmd != "--help" {
		c = core.Bootstrap()
		if len(c.Accounts) > 0 {
			fmt.Printf("first run: using %s (%s <%s>) as the default account\n", c.DefaultID, c.Accounts[0].Name, c.Accounts[0].Email)
		}
	}
	switch cmd {
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	case "list", "ls":
		return list(c)
	case "which":
		return which(c, args)
	case "env":
		path := "."
		if len(args) > 0 {
			path = args[0]
		}
		a, _ := c.Resolve(path)
		if a != nil && a.GHConfigDir != "" {
			fmt.Printf("export GH_CONFIG_DIR=%q\n", a.GHConfigDir)
		} else {
			fmt.Println("unset GH_CONFIG_DIR")
		}
		return nil
	case "doctor", "status":
		bad := 0
		for _, ch := range core.Doctor(c) {
			mark := "ok  "
			if !ch.OK {
				mark, bad = "FAIL", bad+1
			}
			fmt.Printf("[%s] %-18s %s\n", mark, ch.Title, ch.Detail)
		}
		if bad > 0 {
			return fmt.Errorf("%d check(s) failed", bad)
		}
		return nil
	case "apply":
		return apply(c)
	case "add":
		return add(c, args)
	case "edit":
		return edit(c, args)
	case "remove", "rm":
		return remove(c, args)
	case "login":
		return login(c, args)
	case "folder":
		return folder(c, args)
	case "default":
		if len(args) != 1 || c.Account(args[0]) == nil {
			return fmt.Errorf("usage: ghmctl default <id>")
		}
		return switchDefault(c, args[0])
	case "hooks":
		if len(args) != 1 || (args[0] != "on" && args[0] != "off") {
			return fmt.Errorf("usage: ghmctl hooks on|off")
		}
		c.ShellHooks = args[0] == "on"
		return apply(c)
	case "uninstall":
		r := core.Uninstall(c)
		printReport(r)
		return core.Save(c)
	}
	return fmt.Errorf("unknown command %q (try ghmctl help)", cmd)
}

func apply(c *core.Config) error {
	r, err := core.Apply(c)
	if r != nil {
		printReport(r)
	}
	return err
}

func printReport(r *core.Report) {
	for _, s := range r.Changes {
		fmt.Println("  " + s)
	}
	for _, s := range r.Warnings {
		fmt.Println("  warning: " + s)
	}
}

func list(c *core.Config) error {
	if len(c.Accounts) == 0 {
		fmt.Println("no accounts; add one with: ghmctl add <id> --name N --email E --default")
		return nil
	}
	for _, a := range c.Accounts {
		tag := ""
		if a.ID == c.DefaultID {
			tag = "  [default: everywhere else]"
		}
		fmt.Printf("%s%s\n  github: %s\n  git:    %s <%s>\n  gh dir: %s\n", a.ID, tag, orDash(a.Login), a.Name, a.Email, core.GHDirOf(&a))
		if a.SSHKey != "" {
			fmt.Printf("  ssh:    %s\n", a.SSHKey)
		}
		for _, f := range a.Folders {
			fmt.Printf("  folder: %s\n", f)
		}
	}
	return nil
}

func which(c *core.Config, args []string) error {
	path := "."
	if len(args) > 0 {
		path = args[0]
	}
	r := core.Resolve(c, path)
	if r.AccountID == "" {
		return fmt.Errorf("no accounts configured")
	}
	why := "default account"
	if r.Folder != "" {
		why = "folder rule " + r.Folder
	}
	fmt.Printf("%s -> %s (%s)\n  gh dir: %s\n", r.Path, r.AccountID, why, r.GHDir)
	if r.InRepo {
		fmt.Printf("  git:    %s <%s>\n  helper: %s\n", r.GitName, r.GitEmail, r.GitHelper)
		if r.GitSSH != "" {
			fmt.Printf("  ssh:    %s\n", r.GitSSH)
		}
		if r.GitMismatch != "" {
			fmt.Println("  warning: " + r.GitMismatch)
		}
	} else {
		fmt.Println("  (not inside a git repository: git applies folder rules only inside repos)")
	}
	return nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parse lets flags come after positional args: "add work --name x".
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	return pos, nil
}

func add(c *core.Config, args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	name := fs.String("name", "", "git user.name")
	email := fs.String("email", "", "git user.email")
	ssh := fs.String("ssh-key", "", "private SSH key")
	def := fs.Bool("default", false, "make this the default account")
	claude := fs.Bool("claude", false, "write GH_CONFIG_DIR into .claude/settings.local.json in each folder")
	var folders multi
	fs.Var(&folders, "folder", "scoped folder (repeatable)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: ghmctl add <id> --name N --email E [--folder DIR]")
	}
	id := core.Slug(pos[0])
	if c.Account(id) != nil {
		return fmt.Errorf("account %s already exists", id)
	}
	a := core.Account{ID: id, Name: *name, Email: *email, SSHKey: *ssh, Folders: folders, ClaudeSettings: *claude}
	first := len(c.Accounts) == 0
	if !first {
		a.GHConfigDir = core.AccountGHDir(id) // the first account uses gh's normal dir
	}
	c.Accounts = append(c.Accounts, a)
	if *def || first {
		if err := core.SetDefault(c, id); err != nil {
			return err
		}
	}
	if err := apply(c); err != nil {
		return err
	}
	fmt.Printf("added %s; sign it in with: ghmctl login %s\n", id, id)
	return nil
}

func edit(c *core.Config, args []string) error {
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	name := fs.String("name", "", "")
	email := fs.String("email", "", "")
	ssh := fs.String("ssh-key", "", "")
	claude := fs.String("claude", "", "true|false")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		return fmt.Errorf("usage: ghmctl edit <id> [--name N] [--email E] [--ssh-key PATH] [--claude=true|false]")
	}
	a := c.Account(pos[0])
	if a == nil {
		return fmt.Errorf("no account %s", pos[0])
	}
	if *name != "" {
		a.Name = *name
	}
	if *email != "" {
		a.Email = *email
	}
	if *ssh != "" {
		a.SSHKey = *ssh
		if *ssh == "none" {
			a.SSHKey = ""
		}
	}
	if *claude != "" {
		a.ClaudeSettings = *claude == "true"
	}
	return apply(c)
}

func remove(c *core.Config, args []string) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	logout := fs.Bool("logout", false, "also sign out of gh and delete the account's gh config dir")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		return fmt.Errorf("usage: ghmctl remove <id> [--logout]")
	}
	a := c.Account(pos[0])
	if a == nil {
		return fmt.Errorf("no account %s", pos[0])
	}
	if a.ID == c.DefaultID && len(c.Accounts) > 1 {
		return fmt.Errorf("%s is the default; make another account the default first", a.ID)
	}
	if *logout && a.GHConfigDir != "" {
		if err := core.Logout(a.GHConfigDir, a.Login); err != nil {
			fmt.Println("  warning:", err)
		}
		os.RemoveAll(filepath.FromSlash(a.GHConfigDir))
	}
	var keep []core.Account
	for _, x := range c.Accounts {
		if x.ID != a.ID {
			keep = append(keep, x)
		}
	}
	c.Accounts = keep
	if len(keep) == 0 {
		c.DefaultID = ""
	}
	return apply(c)
}

func login(c *core.Config, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: ghmctl login <id>")
	}
	a := c.Account(args[0])
	if a == nil {
		return fmt.Errorf("no account %s", args[0])
	}
	dir := core.GHDirOf(a)
	os.MkdirAll(filepath.FromSlash(dir), 0o700)
	cmd := exec.Command(core.GhPath(), "auth", "login", "--hostname", "github.com", "--git-protocol", "https",
		"--skip-ssh-key", "--scopes", "admin:public_key,read:user,user:email")
	cmd.Env = append(os.Environ(), "GH_CONFIG_DIR="+dir, "GH_TOKEN=", "GITHUB_TOKEN=")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	u, err := core.WhoAmI(dir)
	if err != nil {
		return err
	}
	a.Login = u.Login
	if a.Name == "" {
		a.Name = u.Name
	}
	if a.Email == "" {
		a.Email = u.NoReplyEmail()
	}
	fmt.Printf("%s is signed in as %s\n", a.ID, u.Login)
	return apply(c)
}

func folder(c *core.Config, args []string) error {
	if len(args) != 3 || (args[0] != "add" && args[0] != "rm") {
		return fmt.Errorf("usage: ghmctl folder add|rm <id> <dir>")
	}
	a := c.Account(args[1])
	if a == nil {
		return fmt.Errorf("no account %s", args[1])
	}
	p := core.NormPath(args[2])
	if args[0] == "add" {
		a.Folders = append(a.Folders, p)
	} else {
		var keep []string
		for _, f := range a.Folders {
			if !strings.EqualFold(f, p) {
				keep = append(keep, f)
			}
		}
		a.Folders = keep
	}
	return apply(c)
}

func switchDefault(c *core.Config, id string) error {
	if err := core.SetDefault(c, id); err != nil {
		return err
	}
	return apply(c)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
