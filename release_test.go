package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Only local file remotes are allowed in this test.
func TestReleaseTag(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Git and Make")
	}
	for _, tool := range []string{"git", "make", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	dir := t.TempDir()
	remote := t.TempDir()
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("MAKEFLAGS", "")
	run := func(fail bool, args ...string) string {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if (err != nil) != fail {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := func(args ...string) string { return run(false, append([]string{"git"}, args...)...) }
	git("init", "-b", "main")
	git("init", "--bare", remote)
	git("remote", "add", "origin", remote)
	git("config", "user.name", "Release Test")
	git("config", "user.email", "test@example.invalid")
	for _, path := range []string{"Makefile", "scripts/release.sh"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-m", "Initial commit")
	run(true, "make", "release", "0.1.0")
	git("push", "origin", "main")
	for _, bad := range []string{"v0.1.0", "0.1", "1.2.03", "0.1.0-beta"} {
		run(true, "make", "release", bad)
	}
	run(true, "make", "release")
	dirty := filepath.Join(dir, "untracked")
	if err := os.WriteFile(dirty, nil, 0644); err != nil {
		t.Fatal(err)
	}
	run(true, "make", "release", "0.1.0")
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if tags := git("ls-remote", "--tags", "origin"); tags != "" {
		t.Fatal(tags)
	}
	run(false, "make", "release", "0.1.0")
	head := git("rev-parse", "HEAD")
	if tags := git("ls-remote", "--tags", "origin"); tags != head+"\trefs/tags/v0.1.0" {
		t.Fatal(tags)
	}
	git("tag", "-d", "v0.1.0")
	run(true, "make", "release", "0.1.0")
	git("commit", "--allow-empty", "-m", "Not pushed")
	run(true, "make", "release", "0.1.1")
}
