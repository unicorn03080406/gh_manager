package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPSHook(t *testing.T) {
	ps, err := exec.LookPath("powershell")
	if err != nil {
		t.Skip()
	}
	c, root := testConfig(t)
	h := filepath.Join(t.TempDir(), "h.ps1")
	os.WriteFile(h, []byte(renderPSHook(c)), 0o644)
	dir := filepath.Join(filepath.FromSlash(root), "WORK", "Client-A", "x")
	os.MkdirAll(dir, 0o755)
	script := ". '" + h + "'; Set-Location '" + dir + "'; __ghmUpdate; \"A=$env:GH_CONFIG_DIR\"; Set-Location $env:SystemRoot; __ghmUpdate; \"B=$env:GH_CONFIG_DIR\""
	out, err := exec.Command(ps, "-NoProfile", "-Command", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if !strings.Contains(string(out), "A="+AccountGHDir("client")) || !strings.Contains(string(out), "B=\r\n") {
		t.Fatalf("%s", out)
	}
}
