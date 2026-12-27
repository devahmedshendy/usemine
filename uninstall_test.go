package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"
)

func removalFixture(t *testing.T) (string, *browser) {
	t.Helper()
	dir := t.TempDir()
	for _, repo := range []string{"a/lib", "b/lib"} {
		files := []file{{Name: "roles/one.md", SHA: strings.Repeat("a", 40)}, {Name: "two.md", SHA: strings.Repeat("b", 40)}}
		if _, err := install(dir, repo, files, func(f file) (string, error) { return repo + f.Name, nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".usemine/a/lib/roles/one.md"), []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ".usemine/b/lib/two.md")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := uninstallBrowser(t.Context(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	b.Init()
	b.Update(tea.WindowSizeMsg{Width: 100, Height: 25})
	return dir, b
}

func TestUninstallReview(t *testing.T) {
	dir, b := removalFixture(t)
	if b.previewText != "edited" || !strings.Contains(b.View().Content, "Missing") {
		t.Fatal(b.View().Content)
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	for _, r := range "b/lib" {
		b.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if !strings.Contains(b.previewText, "Missing locally") {
		t.Fatal(b.previewText)
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	b.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	review := b.View().Content
	if b.confirmed || !strings.Contains(review, "@a") || !strings.Contains(review, "roles/one") || !strings.Contains(review, "Untrack missing  two") {
		t.Fatal(review)
	}
	b.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if !b.confirmed {
		t.Fatal("not confirmed")
	}
	if err := uninstall(dir, b.local, b.chosen()); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil || len(m.Instructions) != 2 {
		t.Fatal(m, err)
	}
	for _, f := range b.files {
		_, tracked := m.Instructions[f.Name]
		_, exists, err := localPath(b.local.root, f.Name)
		if err != nil || tracked == b.selected[f.Name] || exists != tracked {
			t.Fatal(f, err)
		}
	}
}

func TestUninstallCancel(t *testing.T) {
	for _, key := range []rune{tea.KeyEnter, tea.KeyEsc, 'n'} {
		dir, b := removalFixture(t)
		before := readText(t, dir, "usemine.json")
		b.Update(tea.KeyPressMsg{Code: tea.KeySpace})
		b.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		_, cmd := b.Update(tea.KeyPressMsg{Code: key})
		if cmd == nil {
			t.Fatal("expected quit")
		}
		if b.confirmed || readText(t, dir, "usemine.json") != before || readText(t, dir, ".usemine/a/lib/roles/one.md") != "edited" {
			t.Fatal("cancellation changed state")
		}
	}
}

func TestUninstallRejectsChangedSelection(t *testing.T) {
	dir, b := removalFixture(t)
	before := readText(t, dir, "usemine.json")
	if err := os.WriteFile(filepath.Join(dir, ".usemine/b/lib/two.md"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := uninstall(dir, b.local, b.files); err == nil {
		t.Fatal("expected stale selection error")
	}
	if readText(t, dir, "usemine.json") != before || readText(t, dir, ".usemine/a/lib/roles/one.md") != "edited" {
		t.Fatal("partial removal")
	}
}

func TestUninstallRejectsLinks(t *testing.T) {
	dir, b := removalFixture(t)
	if err := os.Symlink(filepath.Join(dir, ".usemine/a/lib"), filepath.Join(dir, ".usemine/b/link")); err != nil {
		t.Skip(err)
	}
	if _, _, err := localPath(b.local.root, "b/link/two.md"); err == nil {
		t.Fatal("accepted linked directory")
	}
}

func TestPropertyUninstallOnlySelected(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		dir, b := removalFixture(t)
		for _, f := range b.files {
			if rapid.Bool().Draw(rt, f.Name) {
				b.selected[f.Name] = true
			}
		}
		if err := uninstall(dir, b.local, b.chosen()); err != nil {
			rt.Fatal(err)
		}
		m, err := readManifest(filepath.Join(dir, "usemine.json"))
		if err != nil {
			rt.Fatal(err)
		}
		for _, f := range b.files {
			_, tracked := m.Instructions[f.Name]
			_, exists, err := localPath(b.local.root, f.Name)
			if err != nil || tracked == b.selected[f.Name] || exists != (tracked && !b.local.missing[f.Name]) {
				rt.Fatal(f.Name, err)
			}
		}
	})
}

func TestUninstallMissingOnly(t *testing.T) {
	dir, b := removalFixture(t)
	b.selected["b/lib/two.md"] = true
	if err := uninstall(dir, b.local, b.chosen()); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil || len(m.Instructions) != 3 {
		t.Fatal(m, err)
	}
	if _, ok := m.Instructions["b/lib/two.md"]; ok {
		t.Fatal("still tracked")
	}
}
func TestUninstallRollback(t *testing.T) {
	dir, b := removalFixture(t)
	paths := []string{".usemine/a/lib/roles/one.md", ".usemine/b/lib/roles/one.md"}
	err := removeBatch(dir, b.local.root, paths, func() error { return os.ErrPermission })
	if err == nil {
		t.Fatal("expected failure")
	}
	if readText(t, dir, paths[0]) != "edited" || readText(t, dir, paths[1]) != "b/libroles/one.md" {
		t.Fatal("failed to restore originals")
	}
}

func TestGroupedInstructions(t *testing.T) {
	_, b := removalFixture(t)
	rows := func(h int) string { return strings.Join(b.instructionRows(48, h), "\n") }
	got := rows(12)
	if strings.Count(got, "@a") != 1 || strings.Count(got, "@b") != 1 ||
		strings.Count(got, "roles/one") != 2 || strings.Contains(got, "lib/roles") ||
		!strings.Contains(got, "Missing  two") {
		t.Fatal(got)
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if strings.Contains(rows(4), "@b") {
		t.Fatal("orphan header", rows(4))
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if !strings.Contains(rows(4), "@b") || !strings.Contains(rows(4), "› [ ] roles/one") ||
		b.previewText != "b/libroles/one.md" {
		t.Fatal(rows(4), b.previewText)
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	for _, r := range "a/lib" {
		b.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if strings.Contains(rows(12), "@b") || !strings.Contains(rows(12), "[✓] roles/one") ||
		len(b.chosen()) != 2 {
		t.Fatal(rows(12), b.chosen())
	}
	b.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	if rows(12) != "" {
		t.Fatal(rows(12))
	}
}

func uninstallBrowser(ctx context.Context, root *os.Root, m manifest) (*browser, error) {
	missing, err := missingFiles(root, m)
	if err != nil {
		return nil, err
	}
	return newUninstallBrowser(ctx, root, m, missing), nil
}
