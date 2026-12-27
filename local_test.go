package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidTrackedPathsAgree(t *testing.T) {
	for _, kind := range []string{"directory", "symlink", "parent symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir, b := removalFixture(t)
			path := filepath.Join(dir, ".usemine/b/lib/two.md")
			switch kind {
			case "directory":
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink("absent.md", path); err != nil {
					t.Skip(err)
				}
			case "parent symlink":
				parent := filepath.Dir(path)
				if err := os.Rename(parent, parent+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("lib-old", parent); err != nil {
					t.Skip(err)
				}
			}
			before := readText(t, dir, "usemine.json")
			var out strings.Builder
			listErr := listInstructions(dir, &out)
			if listErr == nil || out.Len() != 0 {
				t.Fatalf("invalid path listed: %s", out.String())
			}
			m, err := readManifest(filepath.Join(dir, "usemine.json"))
			if err != nil {
				t.Fatal(err)
			}
			_, removeErr := uninstallBrowser(t.Context(), b.local.root, m)
			_, installErr := install(dir, "b/lib", []file{{Name: "two.md"}}, func(file) (string, error) { t.Fatal("unexpected fetch"); return "", nil })
			for _, err := range []error{removeErr, installErr} {
				if err == nil || err.Error() != listErr.Error() {
					t.Fatalf("got %v, want %v", err, listErr)
				}
			}
			if before != readText(t, dir, "usemine.json") {
				t.Fatal("tracking changed")
			}
		})
	}
}

func TestUninstallReport(t *testing.T) {
	dir, b := removalFixture(t)
	b.selected["a/lib/roles/one.md"] = true
	b.selected["b/lib/two.md"] = true
	chosen := b.chosen()
	if err := uninstall(dir, b.local, chosen); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := b.local.reportUninstall(&out, chosen); err != nil {
		t.Fatal(err)
	}
	if out.String() != "@a\n\n  Uninstalled  roles/one\n\n@b\n\n  Uninstalled  two\n\n2 uninstalled\n" {
		t.Fatal(out.String())
	}
}
