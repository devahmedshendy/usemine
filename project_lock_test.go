package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Pause a real installation after it reads the manifest but before it writes.
// The parent kills this process so deferred cleanup cannot release the lock.
func runInstallLockHolder(t *testing.T, dir string) {

	_, err := install(dir, "c/lib", []file{{Name: "new.md", SHA: strings.Repeat("c", 40)}}, func(file) (string, error) {
		fmt.Println("ready")
		_, err := io.Copy(io.Discard, os.Stdin)
		if err != nil {
			return "", err
		}
		return "", errors.New("test input closed unexpectedly")
	})
	t.Fatal(err)
}

func TestProjectLockAcrossProcesses(t *testing.T) {
	if dir := os.Getenv("USEMINE_TEST_LOCK_DIR"); dir != "" {
		runInstallLockHolder(t, dir)
		return
	}
	t.Attr("capability", "Project locking")
	t.Attr("property", "A running install blocks competing operations only in its project and releases the lock on process exit.")
	dir, b := removalFixture(t)
	before := readText(t, dir, "usemine.json")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProjectLockAcrossProcesses$")
	cmd.Env = append(os.Environ(), "USEMINE_TEST_LOCK_DIR="+dir)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("install did not start: %q %v", line, err)
	}
	victim := b.files[0]
	if err := uninstall(dir, b.local, []file{victim}); !errors.Is(err, errProjectBusy) {
		t.Fatalf("concurrent removal: %v", err)
	}
	if err := listInstructions(dir, io.Discard); !errors.Is(err, errProjectBusy) {
		t.Fatalf("concurrent list: %v", err)
	}
	if err := outdated(t.Context(), dir, github{}, io.Discard); !errors.Is(err, errProjectBusy) {
		t.Fatalf("concurrent outdated: %v", err)
	}
	if readText(t, dir, "usemine.json") != before || readText(t, dir, ".usemine", victim.Name) != "edited" {
		t.Fatal("blocked operation changed project")
	}
	if _, err := install(t.TempDir(), "other/lib", []file{{Name: "other.md", SHA: victim.SHA}}, func(file) (string, error) { return "other", nil }); err != nil {
		t.Fatalf("unrelated project: %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := uninstall(dir, b.local, []file{victim}); err != nil {
		t.Fatalf("retry after process exit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".usemine", victim.Name)); !os.IsNotExist(err) {
		t.Fatalf("retry did not remove file: %v", err)
	}
}

func TestFailedInstallReleasesProjectLock(t *testing.T) {
	dir := t.TempDir()
	files := []file{{Name: "role.md", SHA: strings.Repeat("a", 40)}}
	_, err := install(dir, "owner/lib", files, func(file) (string, error) { return "", io.ErrUnexpectedEOF })
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := install(dir, "owner/lib", files, func(file) (string, error) { return "retry", nil }); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsRemovalUntilCommit(t *testing.T) {
	dir, b := removalFixture(t)
	victim := b.files[0]
	fresh := file{Name: "new.md", SHA: strings.Repeat("c", 40)}
	_, err := install(dir, "c/lib", []file{fresh}, func(file) (string, error) {
		if err := uninstall(dir, b.local, []file{victim}); !errors.Is(err, errProjectBusy) {
			t.Fatalf("removal during fetch: %v", err)
		}
		return "new", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := uninstall(dir, b.local, []file{victim}); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Instructions[victim.Name]; ok || m.Instructions["c/lib/new.md"].SHA != fresh.SHA {
		t.Fatal("lost change", m)
	}
}
