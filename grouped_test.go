package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"
)

// Generate repositories with overlapping filenames. Reconstruct the visible
// keys from the rendered headings and labels, independently of the scroll offset.
func TestPropertyGroupedInstructions(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		b := newBrowser(rt.Context(), github{}, "Uninstall", nil)
		b.local = &localSelection{missing: map[string]bool{}}
		var keys []string
		sizes := rapid.SliceOfN(rapid.IntRange(1, 8), 1, 8).Draw(rt, "group sizes")
		for repo, size := range sizes {
			for i := range size {
				key := fmt.Sprintf("owner/lib%d/roles/file%d.md", repo, i)
				keys = append(keys, key)
				b.results = append(b.results, file{Name: key})
				b.selected[key] = rapid.Bool().Draw(rt, "selected")
				b.local.missing[key] = rapid.Bool().Draw(rt, "missing")
			}
		}
		b.local.titles = repositoryHeadings(keys)
		b.cursor = rapid.IntRange(0, len(keys)-1).Draw(rt, "cursor")
		height := rapid.IntRange(4, 24).Draw(rt, "height")
		rows := b.instructionRows(48, height)
		if len(rows) > height {
			rt.Fatalf("overflow: %v", rows)
		}
		repo := ""
		focused := 0
		previous := -1
		for i, row := range rows {
			line := ansi.Strip(row)
			if header, ok := strings.CutPrefix(line, "@"); ok {
				header = strings.ReplaceAll(header, " / ", "/")
				if header == "owner" {
					header = "owner/lib0"
				}
				if header == repo || i+1 == len(rows) || strings.HasPrefix(ansi.Strip(rows[i+1]), "@") {
					rt.Fatalf("invalid header: %v", rows)
				}
				repo = header
				continue
			}
			fields := strings.Fields(strings.Replace(line, "[ ]", "[_]", 1))
			active := fields[0] == "›"
			if active {
				fields = fields[1:]
				focused++
			}
			key := repo + "/" + fields[len(fields)-1] + ".md"
			index := slices.Index(keys, key)
			if index < 0 || (previous >= 0 && index != previous+1) || active != (index == b.cursor) ||
				(fields[0] == "[✓]") != b.selected[key] || strings.Contains(line, "Missing  ") != b.local.missing[key] {
				rt.Fatalf("unexpected row %q under %q: %v", line, repo, rows)
			}
			previous = index
		}
		if focused != 1 {
			rt.Fatalf("expected one focused instruction: %v", rows)
		}
	})
}

func FuzzGroupedInstructions(f *testing.F) {
	f.Add([]byte{2, 1, 1, 2, 3, 4, 5, 6}, uint8(0), uint8(0))
	f.Add([]byte{1, 1, 1, 3, 3, 2, 5, 5, 2}, uint8(27), uint8(8))
	f.Fuzz(func(t *testing.T, actions []byte, width, height uint8) {
		if len(actions) > 64 {
			return
		}
		files := []file{{Name: "a/lib/roles/one.md"}, {Name: "a/lib/two.md"}, {Name: "b/lib/roles/one.md"}, {Name: "b/lib/two.md"}}
		b := newBrowser(t.Context(), github{}, "Uninstall", files)
		// Missing entries exercise the local UI without reading from disk.
		b.local = &localSelection{missing: map[string]bool{}}
		for _, entry := range files {
			b.local.missing[entry.Name] = true
		}
		b.local.titles = headings{"a/lib": "@a", "b/lib": "@b"}
		b.Init()
		selected := map[string]bool{}
		keys := []rune{tea.KeyUp, tea.KeyDown, tea.KeySpace, 'a', 'b', tea.KeyBackspace, 'z'}
		w, h := 21+int(width)%28, 4+int(height)%12
		for _, action := range actions {
			k := keys[int(action)%len(keys)]
			msg := tea.KeyPressMsg{Code: k}
			if k == 'a' || k == 'b' || k == 'z' {
				msg.Text = string(k)
			}
			if k == tea.KeySpace && len(b.results) > 0 {
				key := b.results[b.cursor].Name
				if selected[key] {
					delete(selected, key)
				} else {
					selected[key] = true
				}
			}
			b.Update(msg)
			rows := b.instructionRows(w, h)
			if !maps.Equal(selected, b.selected) || len(rows) > h || (len(rows) == 0) != (len(b.results) == 0) {
				t.Fatalf("unexpected selection or rows: %v %v", b.selected, rows)
			}
			for _, row := range rows {
				if ansi.StringWidth(row) > w {
					t.Fatalf("row exceeds width %d: %q", w, row)
				}
			}
			if len(rows) > 0 && strings.Count(ansi.Strip(strings.Join(rows, "\n")), "› ") != 1 {
				t.Fatalf("lost focus: %v", rows)
			}
		}
	})
}
