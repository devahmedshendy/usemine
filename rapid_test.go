package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"pgregory.net/rapid"
)

// Each batch sees a newer upstream revision. A path stays pinned to the
// first revision installed, even if its local copy needs restoring.
func TestPropertyInstallKeepsPinnedRevisions(t *testing.T) {
	names := rapid.SampledFrom([]string{"notes.md", "roles/notes.md", "roles/team lead.md", "nested/a/b.md"})
	rapid.Check(t, func(rt *rapid.T) {
		dir := t.TempDir()
		pinned := map[string]revision{}
		batches := rapid.IntRange(2, 6).Draw(rt, "batches")
		for step := 1; step <= batches; step++ {
			picks := rapid.SliceOfNDistinct(names, 1, 4, rapid.ID[string]).Draw(rt, "selection")
			var files []file
			for _, name := range picks {
				key := testRepo + "/" + name
				sha := fmt.Sprintf("%040x", step*10+len(files))
				files = append(files, file{Name: name, SHA: sha})
				if _, exists := pinned[key]; !exists {
					pinned[key] = revision{SHA: sha}
				} else if rapid.Bool().Draw(rt, "delete "+name) {
					if err := os.Remove(filepath.Join(dir, ".usemine", key)); err != nil {
						rt.Fatal(err)
					}
				}
			}

			_, err := install(dir, testRepo, files, func(f file) (string, error) {
				return f.SHA, nil
			})
			if err != nil {
				rt.Fatal(err)
			}
			got, err := readManifest(filepath.Join(dir, "usemine.json"))
			if err != nil {
				rt.Fatal(err)
			}
			if !maps.Equal(got.Instructions, pinned) {
				rt.Fatalf("batch %d: manifest %v, want %v", step, got.Instructions, pinned)
			}
			for key, rev := range pinned {
				data, err := os.ReadFile(filepath.Join(dir, ".usemine", key))
				if err != nil {
					rt.Fatal(err)
				}
				if string(data) != rev.SHA {
					rt.Fatalf("batch %d: %s contains %q, want %q", step, key, data, rev.SHA)
				}
			}
		}
	})
}

// Navigation, filtering and asynchronous responses can interleave freely.
func TestPropertyBrowserPreview(t *testing.T) {
	files := []file{{Name: "Alpha.md", SHA: "a"}, {Name: "roles/beta.md", SHA: "b"}, {Name: "roles/Book.md", SHA: "c"}}
	rapid.Check(t, func(rt *rapid.T) {
		m := newBrowser(rt.Context(), github{}, testRepo, files)
		m.Init()
		ready := map[string]bool{}
		query := ""
		cursor := 0
		matches := files
		rt.Repeat(map[string]func(*rapid.T){
			"move": func(rt *rapid.T) {
				key := rapid.SampledFrom([]rune{tea.KeyUp, tea.KeyDown}).Draw(rt, "direction")
				if key == tea.KeyUp && cursor > 0 {
					cursor--
				}
				if key == tea.KeyDown && cursor+1 < len(matches) {
					cursor++
				}
				m.Update(tea.KeyPressMsg{Code: key})
			},
			"filter": func(rt *rapid.T) {
				if query != "" && rapid.Bool().Draw(rt, "erase") {
					query = query[:len(query)-1]
					m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
				} else {
					r := rapid.SampledFrom([]rune("aBo/z")).Draw(rt, "letter")
					query += string(r)
					m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
				}
				cursor = 0
				matches = nil
				for _, f := range files {
					if strings.Contains(strings.ToLower(f.Name), strings.ToLower(query)) {
						matches = append(matches, f)
					}
				}
			},
			"response": func(rt *rapid.T) {
				f := rapid.SampledFrom(files).Draw(rt, "response")
				ready[f.SHA] = true
				m.Update(loaded{sha: f.SHA, text: f.Name})
			},
			"": func(rt *rapid.T) {
				if m.cursor != cursor || len(m.results) != len(matches) {
					rt.Fatalf("query %q: cursor/results %d/%d, want %d/%d", query, m.cursor, len(m.results), cursor, len(matches))
				}
				want := "No matching instructions."
				if len(matches) > 0 {
					current := matches[cursor]
					want = "Loading…"
					if ready[current.SHA] {
						want = current.Name
					}
				}
				if m.previewText != want {
					rt.Fatalf("preview %q, want %q", m.previewText, want)
				}
			},
		})
	})
}

func TestPropertyCleanTerminalText(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		text := rapid.String().Draw(rt, "text")
		control := rapid.SampledFrom([]string{"\x1b[31m", "\r", "\x00", "\u009b", "\t", "\n"}).Draw(rt, "control")
		got := clean(text + control + text)
		if clean(got) != got {
			rt.Fatal("cleaning twice changed the preview")
		}
		for _, r := range got {
			if r != '\n' && unicode.IsControl(r) {
				rt.Fatalf("control character %U in preview", r)
			}
		}
		if strings.Count(got, "\n") != strings.Count(text+control+text, "\n") {
			rt.Fatal("line breaks changed")
		}
	})
}
