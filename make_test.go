package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMakeDev(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	bin := filepath.Join(t.TempDir(), "custom bin")
	if err := os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOBIN", bin)
	t.Setenv("MAKEFLAGS", "")
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	stable := filepath.Join(bin, "usemine"+ext)
	dev := filepath.Join(bin, "usemine-dev"+ext)
	if err := os.WriteFile(stable, []byte("previous version"), 0755); err != nil {
		t.Fatal(err)
	}
	// Exercise both initial installation and rebuilding an existing binary.
	for attempt := 1; attempt <= 2; attempt++ {
		if out, err := exec.Command("make", "dev").CombinedOutput(); err != nil {
			t.Fatalf("make dev attempt %d: %v\n%s", attempt, err, out)
		}
		if _, err := os.Stat(dev); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(stable); err != nil || string(data) != "previous version" {
		t.Fatalf("stable binary changed or missing: %v", err)
	}
	if out, err := exec.Command(dev, "--version").CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "usemine dev" {
		t.Fatalf("development version: %v\n%s", err, out)
	}
	cmd := exec.Command(dev, "list")
	cmd.Dir = t.TempDir()
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "No instructions installed." {
		t.Fatalf("running dev binary outside repository: %v\n%s", err, out)
	}
}

func TestVersionFromBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	binary := filepath.Join(t.TempDir(), "usemine")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=0.1.0", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	if out, err := exec.Command(binary, "--version").CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "usemine 0.1.0" {
		t.Fatalf("release version: %v\n%s", err, out)
	}
}
