package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const ghHost = "github.com"

// command builds a child process. GUI builds hide console windows on Windows.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	return cmd
}

// ghEnv is the environment for gh in dir: GH_CONFIG_DIR set explicitly, and
// token variables removed so they cannot override the account.
func ghEnv(dir string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		switch k {
		case "GH_CONFIG_DIR", "GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST", "GH_PROMPT_DISABLED":
			continue
		}
		env = append(env, kv)
	}
	if dir == "" {
		dir = SystemGHDir()
	}
	return append(env, "GH_CONFIG_DIR="+dir, "GH_PROMPT_DISABLED=1", "NO_COLOR=1")
}

func GH(ctx context.Context, dir string, stdin io.Reader, args ...string) (string, error) {
	cmd := command(ctx, GhPath(), args...)
	cmd.Env = ghEnv(dir)
	cmd.Stdin = stdin
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), fmt.Errorf("gh %s: %s", strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

type GHUser struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// NoReplyEmail is GitHub's private commit email for a user.
func (u GHUser) NoReplyEmail() string {
	return fmt.Sprintf("%d+%s@users.noreply.github.com", u.ID, u.Login)
}

// WhoAmI checks the token in dir against the API.
func WhoAmI(dir string) (*GHUser, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := GH(ctx, dir, nil, "api", "user", "--hostname", ghHost)
	if err != nil {
		return nil, err
	}
	var u GHUser
	if err := json.Unmarshal([]byte(out), &u); err != nil {
		return nil, err
	}
	return &u, nil
}

var loginLineRe = regexp.MustCompile(`Logged in to \S+ account (\S+)`)

// Logins lists accounts gh has in dir; active is the one gh uses.
func Logins(dir string) (logins []string, active string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := command(ctx, GhPath(), "auth", "status", "--hostname", ghHost)
	cmd.Env = ghEnv(dir)
	out, _ := cmd.CombinedOutput() // exits 1 when any token is invalid
	var last string
	for _, line := range strings.Split(string(out), "\n") {
		if m := loginLineRe.FindStringSubmatch(line); m != nil {
			last = m[1]
			logins = append(logins, last)
		} else if strings.Contains(line, "Active account: true") && last != "" {
			active = last
		}
	}
	return logins, active
}

var codeRe = regexp.MustCompile(`(?i)one-time code(?: \(|: )([A-Z0-9]{4}-[A-Z0-9]{4})`)
var urlRe = regexp.MustCompile(`https://\S+/login/device\S*`)

// LoginWeb runs gh's browser (device code) sign-in for dir. onCode gets the
// code and URL to show; it returns when sign-in finishes or ctx is cancelled.
func LoginWeb(ctx context.Context, dir string, onCode func(code, url string), onLine func(string)) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cmd := command(ctx, GhPath(), "auth", "login", "--hostname", ghHost, "--git-protocol", "https",
		"--web", "--skip-ssh-key", "--scopes", "admin:public_key,read:user,user:email")
	// Without a terminal gh prints the code and URL instead of opening a
	// browser; ghm shows the code and opens the URL itself.
	cmd.Env = ghEnv(dir)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	var tail []string
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		code := ""
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			tail = append(tail, line)
			if onLine != nil {
				onLine(line)
			}
			if m := codeRe.FindStringSubmatch(line); m != nil {
				code = m[1]
			}
			if u := urlRe.FindString(line); u != "" && code != "" && onCode != nil {
				onCode(code, u)
				code = ""
			}
		}
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	if ctx.Err() != nil {
		return errors.New("sign-in cancelled")
	}
	if err != nil {
		return fmt.Errorf("gh auth login failed: %s", strings.Join(tail, " | "))
	}
	return nil
}

// LoginToken signs dir in with a personal access token.
func LoginToken(dir, token string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := GH(ctx, dir, strings.NewReader(strings.TrimSpace(token)+"\n"),
		"auth", "login", "--hostname", ghHost, "--git-protocol", "https", "--with-token")
	return err
}

// Token returns the token of login in dir (used to copy a login to another dir).
func Token(dir, login string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := GH(ctx, dir, nil, "auth", "token", "--hostname", ghHost, "--user", login)
	return strings.TrimSpace(out), err
}

func Logout(dir, login string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := []string{"auth", "logout", "--hostname", ghHost}
	if login != "" {
		args = append(args, "--user", login)
	}
	_, err := GH(ctx, dir, nil, args...)
	return err
}

// AddSSHKey uploads a public key to the account signed in to dir.
func AddSSHKey(dir, pubPath, title string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := GH(ctx, dir, nil, "ssh-key", "add", pubPath, "--title", title, "--type", "authentication")
	if err != nil && strings.Contains(err.Error(), "admin:public_key") {
		return fmt.Errorf("%w\nSign in again with the browser to grant the admin:public_key scope, or add the key at https://github.com/settings/keys", err)
	}
	return err
}
