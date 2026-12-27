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

// Reviewing a change does not reserve the project. Confirmation must preserve
// installations made after the report was displayed.
func TestInspectPreservesInstallDuringReview(t *testing.T) {
	t.Attr("capability", "Outdated")
	t.Attr("property", "Changes confirmed after review preserve instructions installed while the review was open.")
	for _, tc := range []struct{ action, key, done string }{
		{"Update", "a/lib/roles/one.md", "Updated"},
		{"Uninstall", "a/lib/two.md", "Uninstalled"},
		{"Restore", "b/lib/two.md", "Restored"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			dir, b, _ := inspectFixture(t)
			focusInspection(t, b, tc.key)
			if tc.action == "Uninstall" {
				press(b, tea.KeyEnter)
			} else {
				loadFocused(t, b)
			}
			fresh := file{Name: "roles/one.md", SHA: strings.Repeat("d", 40)}
			if _, err := install(dir, "c/lib", []file{fresh}, func(file) (string, error) { return "new arrival", nil }); err != nil {
				t.Fatal(err)
			}
			if tc.action == "Uninstall" {
				press(b, 'y')
			} else {
				press(b, tea.KeyEnter)
			}
			if b.previewText != tc.done {
				t.Fatalf("expected %s, got %q", tc.done, b.previewText)
			}
			m, err := readManifest(filepath.Join(dir, "usemine.json"))
			key := "c/lib/" + fresh.Name
			if err != nil || m.Instructions[key].SHA != fresh.SHA || readText(t, dir, ".usemine", key) != "new arrival" {
				t.Fatalf("installation changed during %s: %v, %v", tc.action, m, err)
			}
		})
	}
}
