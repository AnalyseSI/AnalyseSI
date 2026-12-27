package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func rootDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMOD").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}

func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	dir := rootDir(t)
	cmd := exec.Command("go", append([]string{"run", "./cmd/analysesi/"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("CLI output: %s", out)
	}
	return string(out)
}

func TestCLIGenerateMySQL(t *testing.T) {
	dir := rootDir(t)
	out := runCLI(t, "-input", filepath.Join(dir, "testdata/test-001.asi"), "-syntax", "MySQL")
	if !strings.Contains(out, "CREATE TABLE") {
		t.Error("expected CREATE TABLE")
	}
	if !strings.Contains(out, "ENGINE=InnoDB") {
		t.Error("expected ENGINE=InnoDB")
	}
}

func TestCLINoArgs(t *testing.T) {
	out := runCLI(t)
	if !strings.Contains(out, "Usage") {
		t.Error("expected usage message")
	}
}

func TestCLIInvalidFile(t *testing.T) {
	out := runCLI(t, "-input", "/nonexistent.asi")
	if !strings.Contains(out, "Erreur") {
		t.Error("expected error message")
	}
}
