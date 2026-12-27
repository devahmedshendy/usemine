package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Each action must preserve the results of earlier actions in the same session.
func TestInspectActionsInAnyOrder(t *testing.T) {
	t.Attr("capability", "Outdated")
	t.Attr("property", "Update, restore and uninstall preserve unrelated files and revisions in all six orders.")
	const update, remove, restore, untouched = "a/lib/roles/one.md", "a/lib/two.md", "b/lib/two.md", "b/lib/roles/one.md"
	for _, order := range []string{
		"Update Restore Uninstall", "Update Uninstall Restore",
		"Restore Update Uninstall", "Restore Uninstall Update",
		"Uninstall Update Restore", "Uninstall Restore Update",
	} {
		t.Run(order, func(t *testing.T) {
			dir, b, _ := inspectFixture(t)
			a, old := strings.Repeat("a", 40), strings.Repeat("b", 40)
			pins := map[string]string{update: a, remove: old, restore: old, untouched: a}
			files := map[string]string{update: "edited", remove: "a/libtwo.md", untouched: "b/libroles/one.md"}
			check := func() {
				t.Helper()
				var state struct {
					Instructions map[string]struct{ SHA string }
				}
				if err := json.Unmarshal([]byte(readText(t, dir, "usemine.json")), &state); err != nil {
					t.Fatal(err)
				}
				got := map[string]string{}
				for key, rev := range state.Instructions {
					got[key] = rev.SHA
				}
				if !maps.Equal(got, pins) {
					t.Fatalf("revisions %v, want %v", got, pins)
				}
				for _, key := range []string{update, remove, restore, untouched} {
					data, err := os.ReadFile(filepath.Join(dir, ".usemine", key))
					if want, present := files[key]; present {
						if err != nil || string(data) != want {
							t.Fatalf("%s: got %q (%v), want %q", key, data, err, want)
						}
					} else if !os.IsNotExist(err) {
						t.Fatalf("%s should be absent, got %v", key, err)
					}
				}
			}
			for _, step := range strings.Fields(order) {
				key := map[string]string{"Update": update, "Restore": restore, "Uninstall": remove}[step]
				focusInspection(t, b, key)
				if key != remove {
					loadFocused(t, b)
				}
				check()
				press(b, tea.KeyEnter)
				switch key {
				case update:
					files[key] = "new\ttext\n"
					pins[key] = strings.Repeat("c", 40)
				case restore:
					files[key] = "restored"
				case remove:
					check()
					press(b, 'y')
					delete(pins, key)
					delete(files, key)
				}
				check()
			}
		})
	}
}

func focusInspection(t *testing.T, b *browser, key string) {
	t.Helper()
	for index, row := range b.results {
		if row.Name != key {
			continue
		}
		delta := index - b.cursor
		for range -delta {
			press(b, tea.KeyUp)
		}
		for range delta {
			press(b, tea.KeyDown)
		}
		if b.results[b.cursor].Name != key {
			t.Fatalf("cannot focus %s", key)
		}
		return
	}
	t.Fatalf("cannot find %s", key)
}
