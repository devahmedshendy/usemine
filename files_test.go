package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFileRestoresOriginalOnCommitFailure(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	path := filepath.Join("roles", "manager.md")
	if err := root.Mkdir("roles", 0755); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(path, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	err = replaceFile(dir, root, path, "replacement", func() error {
		if got := readText(t, dir, path); got != "replacement" {
			t.Fatalf("before commit: %q", got)
		}
		return os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	if got := readText(t, dir, path); got != "original" {
		t.Fatalf("after rollback: %q", got)
	}
}

func TestInstallRollbackRestoresDirectories(t *testing.T) {
	t.Attr("capability", "Install")
	t.Attr("property", "A failed install removes newly created empty directories and keeps existing ones.")
	for _, existing := range []string{".", ".usemine", ".usemine/owner/library.usemine/roles"} {
		t.Run(existing, func(t *testing.T) {
			dir := t.TempDir()
			prior := filepath.Join(dir, existing)
			if err := os.MkdirAll(prior, 0755); err != nil {
				t.Fatal(err)
			}
			// An instruction blocks a later instruction's parent directory.
			files := []file{{Name: "roles/team/one.md"}, {Name: "roles/two.md"}, {Name: "roles/two.md/child.md"}}
			_, err := install(dir, testRepo, files, func(file) (string, error) { return "content", nil })
			if err == nil {
				t.Fatal("expected path collision")
			}
			if entries, err := os.ReadDir(prior); err != nil || len(entries) != 0 {
				t.Fatalf("expected original empty directory, got %v, %v", entries, err)
			}
		})
	}
}

func TestRollbackPreservesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, err = createBatch(t.Context(), root, ".usemine", []fileWrite{{"roles/one.md", "one"}, {"other/two.md", "two"}}, func() error {
		if err := root.WriteFile(".usemine/roles/local.md", []byte("mine"), 0644); err != nil {
			t.Fatal(err)
		}
		return os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	if readText(t, dir, ".usemine/roles/local.md") != "mine" {
		t.Fatal("lost local file")
	}
	for _, path := range []string{".usemine/other", ".usemine/roles/one.md"} {
		if _, err := root.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s: %v", path, err)
		}
	}
}
