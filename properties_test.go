package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

const testRepo = "owner/library.usemine"

func readText(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A selection is a set of paths, independent of order or repeated picks.
func FuzzInstallSelection(f *testing.F) {
	f.Add([]byte{2, 0, 1}, "# Heading\r\n\tHello")
	f.Add([]byte{1, 1}, "")
	f.Add([]byte{3, 1, 2, 0, 2}, "🍋\x00\xff")
	f.Fuzz(func(t *testing.T, picks []byte, content string) {
		if len(picks) == 0 || len(picks) > 16 || len(content) > 8192 {
			return
		}
		names := []string{"notes.md", "roles/notes.md", "roles/team lead.md", "nested/a/b.md"}
		var files []file
		expected := map[string]revision{}
		for _, p := range picks {
			i := int(p) % len(names)
			entry := file{Name: names[i], SHA: fmt.Sprintf("%040x", i+1)}
			files = append(files, entry)
			expected[testRepo+"/"+entry.Name] = revision{entry.SHA}
		}
		fetch := func(entry file) (string, error) { return entry.Name + "\n" + content, nil }
		var first string
		for pass := range 2 {
			dir := t.TempDir()
			added, err := install(dir, testRepo, files, fetch)
			if err != nil || len(added) != len(expected) {
				t.Fatalf("install: %v, %v", added, err)
			}
			path := filepath.Join(dir, "usemine.json")
			manifest, err := readManifest(path)
			if err != nil || len(manifest.Instructions) != len(expected) {
				t.Fatalf("unexpected manifest: %v %v", manifest, err)
			}
			for key, rev := range expected {
				if manifest.Instructions[key] != rev {
					t.Fatalf("wrong revision for %s", key)
				}
				if readText(t, dir, ".usemine", key) != strings.TrimPrefix(key, testRepo+"/")+"\n"+content {
					t.Fatal("content changed", key)
				}
			}
			raw := readText(t, path)
			if pass == 1 && raw != first {
				t.Fatal("manifest depends on order")
			}
			first = raw
			slices.Reverse(files)
			added, err = install(dir, testRepo, files, func(file) (string, error) { t.Fatal("fetched an installed file"); return "", nil })
			if err != nil || len(added) != 0 || readText(t, path) != raw {
				t.Fatal("reinstall changed state", err)
			}
		}
	})
}

func TestInstallRollbackAtEveryPosition(t *testing.T) {
	for _, failure := range []string{"download", "collision", "invalid path"} {
		for position := range 5 {
			t.Run(fmt.Sprintf("%s/%d", failure, position), func(t *testing.T) {
				dir := t.TempDir()
				fetch := func(f file) (string, error) { return f.Name, nil }
				original := file{Name: "original.md", SHA: strings.Repeat("a", 40)}
				if _, err := install(dir, testRepo, []file{original}, fetch); err != nil {
					t.Fatal(err)
				}
				prior := readText(t, dir, "usemine.json")
				base := filepath.Join(dir, ".usemine", testRepo)
				var batch []file
				for i := range 5 {
					batch = append(batch, file{Name: fmt.Sprintf("%d.md", i), SHA: fmt.Sprintf("%040x", i+1)})
				}
				target := batch[position].Name
				switch failure {
				case "download":
					fetch = func(f file) (string, error) {
						if f.Name == target {
							return "", errors.New("offline")
						}
						return f.Name, nil
					}
				case "collision":
					if err := os.WriteFile(filepath.Join(base, target), []byte("mine"), 0644); err != nil {
						t.Fatal(err)
					}
				case "invalid path":
					batch[position].Name = "../../../outside.md"
				}
				if _, err := install(dir, testRepo, batch, fetch); err == nil {
					t.Fatal("expected error")
				}
				if readText(t, dir, "usemine.json") != prior || readText(t, base, original.Name) != original.Name {
					t.Fatal("previous installation changed")
				}
				for i, entry := range batch {
					if failure == "collision" && i == position {
						if readText(t, base, target) != "mine" {
							t.Fatal("local file changed")
						}
					} else if _, err := os.Stat(filepath.Join(base, entry.Name)); !os.IsNotExist(err) {
						t.Fatal("unexpected write", entry.Name)
					}
				}
			})
		}
	}
}

func FuzzBrowserSelection(f *testing.F) {
	f.Add([]byte{2, 1, 2, 3, 4, 2, 0})
	f.Add([]byte{3, 3, 2, 4, 4, 2, 2})
	f.Fuzz(func(t *testing.T, actions []byte) {
		if len(actions) > 96 {
			return
		}
		files := []file{{Name: "alpha.md", SHA: "a"}, {Name: "beta.md", SHA: "b"}, {Name: "roles/book.md", SHA: "c"}}
		m := newBrowser(t.Context(), github{}, testRepo, files)
		m.Init()
		keys := []rune{tea.KeyUp, tea.KeyDown, tea.KeySpace, 'b', tea.KeyBackspace}
		selected := map[string]bool{}
		for _, action := range actions {
			k := keys[int(action)%len(keys)]
			msg := tea.KeyPressMsg{Code: k}
			if k == 'b' {
				msg.Text = "b"
			}
			if k == tea.KeySpace && len(m.results) > 0 {
				name := m.results[m.cursor].Name
				selected[name] = !selected[name]
			}
			m.Update(msg)
			if m.cursor < 0 || m.cursor >= max(1, len(m.results)) {
				t.Fatal("invalid cursor", m.cursor)
			}
			for _, entry := range files {
				if m.selected[entry.Name] != selected[entry.Name] {
					t.Fatal("changed selection", entry.Name)
				}
			}
		}
	})
}

// Invalid paths must fail before any fetch or creation of project files.
func FuzzRejectUnsafePaths(f *testing.F) {
	f.Add("roles", "manager")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, parent, leaf string) {
		if len(parent)+len(leaf) > 256 {
			return
		}
		dir := t.TempDir()
		for _, bad := range []string{"..", ".", ".GiT", "folder\\file", "x\x00y"} {
			name := parent + "/" + bad + "/" + leaf + ".md"
			_, err := install(dir, testRepo, []file{{Name: name}}, func(file) (string, error) {
				t.Fatalf("requested unsafe path %q", name)
				return "", nil
			})
			if err == nil {
				t.Fatalf("accepted unsafe path %q", name)
			}
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatal("project changed", entries, err)
		}
	})
}
