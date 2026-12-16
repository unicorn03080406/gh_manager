package core

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// DefaultSSHKeyPath is where ghm puts a generated key for an account.
func DefaultSSHKeyPath(id string) string {
	return NormPath(filepath.Join(Home(), ".ssh", "ghm_"+id+"_ed25519"))
}

// GenerateSSHKey creates an ed25519 key without a passphrase. It refuses to
// overwrite an existing key.
func GenerateSSHKey(path, comment string) error {
	native := filepath.FromSlash(path)
	if fileExists(native) {
		return fmt.Errorf("%s already exists; pick it as the existing key instead", path)
	}
	if err := os.MkdirAll(filepath.Dir(native), 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := command(ctx, lookTool("ssh-keygen"), "-q", "-t", "ed25519", "-C", comment, "-f", native, "-N", "")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ssh-keygen: %s", strings.TrimSpace(string(out)+" "+err.Error()))
	}
	return nil
}

var sshHiRe = regexp.MustCompile(`Hi ([A-Za-z0-9-]+)!`)

// TestSSH connects to GitHub with the key and returns the login GitHub sees.
func TestSSH(keyPath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := command(ctx, lookTool("ssh"), "-T", "-i", filepath.FromSlash(keyPath),
		"-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=15", "git@github.com")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run() // GitHub always exits 1 for -T
	if m := sshHiRe.FindStringSubmatch(out.String()); m != nil {
		return m[1], nil
	}
	return "", fmt.Errorf("%s", strings.TrimSpace(out.String()))
}
