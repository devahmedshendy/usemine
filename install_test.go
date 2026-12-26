package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestChooseAcrossFilters(t *testing.T) {
	m := newBrowser(t.Context(), github{}, "owner/lib", []file{{Name: "one.md"}, {Name: "roles/two.md"}})
	m.Init()
	key := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	key(tea.KeyEnter)
	if m.confirmed {
		t.Fatal("empty selection should not install")
	}
	key(tea.KeySpace)
	for _, r := range "roles/" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	key(tea.KeySpace)
	key(tea.KeySpace)
	if len(m.selected) != 1 || !m.selected["one.md"] {
		t.Fatal(m.selected)
	}
	key(tea.KeySpace)
	key(tea.KeyEnter)
	if !m.confirmed || len(m.selected) != 2 {
		t.Fatal(m.selected)
	}
}

func TestInstallPreservesContentAndRevisions(t *testing.T) {
	dir := t.TempDir()
	repo := "owner/lib.usemine"
	a := file{Name: "roles/team/a.md", SHA: strings.Repeat("a", 40)}
	b := file{Name: "b.md", SHA: strings.Repeat("b", 40)}
	raw := "hello\tworld\r\n"
	fetch := func(f file) (string, error) { return raw, nil }
	run := func(files ...file) {
		t.Helper()
		added, err := install(dir, repo, files, fetch)
		if err != nil || len(added) != 1 {
			t.Fatal(added, err)
		}
	}
	run(a)
	path := filepath.Join(dir, ".usemine", repo, a.Name)
	if data, err := os.ReadFile(path); err != nil || string(data) != raw {
		t.Fatal(string(data), err)
	}
	if err := os.WriteFile(path, []byte("local"), 0644); err != nil {
		t.Fatal(err)
	}
	newer := file{Name: a.Name, SHA: b.SHA}
	run(newer, b)
	if data, _ := os.ReadFile(path); string(data) != "local" {
		t.Fatal("overwrote existing file")
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil || len(m.Instructions) != 2 || m.Instructions[repo+"/"+a.Name].SHA != a.SHA {
		t.Fatal(m, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	fetch = func(f file) (string, error) {
		if f.SHA != a.SHA {
			t.Fatal("must restore recorded revision")
		}
		return raw, nil
	}
	run(newer)
}

func TestInstallFailure(t *testing.T) {
	for _, problem := range []string{"download", "collision", "invalid manifest", "traversal", "symlink"} {
		t.Run(problem, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "usemine.json")
			root := filepath.Join(dir, ".usemine")
			conflict := filepath.Join(root, "owner/lib/b.md")
			files := []file{{Name: "a.md"}, {Name: "b.md"}}
			var err error
			switch problem {
			case "invalid manifest":
				err = os.WriteFile(path, []byte("oops"), 0644)
			case "collision":
				if err = os.MkdirAll(filepath.Dir(conflict), 0755); err != nil {
					t.Fatal(err)
				}
				err = os.WriteFile(conflict, []byte("local"), 0644)
			case "traversal":
				files[1].Name = "../outside.md"
			case "symlink":
				err = os.Symlink(t.TempDir(), root)
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = install(dir, "owner/lib", files, func(f file) (string, error) {
				if problem == "download" && f.Name == "b.md" {
					return "", errors.New("offline")
				}
				return "content", nil
			})
			if err == nil {
				t.Fatal("expected failure")
			}
			if _, err = os.Stat(filepath.Join(root, "owner/lib/a.md")); !os.IsNotExist(err) {
				t.Fatal("left partial file")
			}
			if problem == "collision" {
				if data, _ := os.ReadFile(conflict); string(data) != "local" {
					t.Fatal("overwrote untracked file")
				}
			}
			data, err := os.ReadFile(path)
			if problem == "invalid manifest" {
				if string(data) != "oops" {
					t.Fatal("changed malformed manifest")
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("unexpected manifest")
			}
		})
	}
}
