package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"
)

func inspectFixture(t *testing.T) (string, *browser, *[]string) {
	t.Helper()
	dir, local := removalFixture(t)
	var calls []string
	newer := strings.Repeat("c", 40)
	gh := github{&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls = append(calls, req.URL.Path)
		switch req.URL.Path {
		case "/repos/a/lib/git/trees/HEAD":
			return treeResponse(200, `{"tree":[`+treeItem("roles/one.md", newer)+`]}`), nil
		case "/repos/b/lib/git/trees/HEAD":
			return treeResponse(200, `{"tree":[`+treeItem("roles/one.md", strings.Repeat("a", 40))+`]}`), nil
		case "/repos/a/lib/git/blobs/" + newer:
			return treeResponse(200, "new\ttext\n"), nil
		case "/repos/b/lib/git/blobs/" + strings.Repeat("b", 40):
			return treeResponse(200, "restored"), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL)
			return nil, nil
		}
	})}, "https://example.test"}
	var report updateReport
	if err := report.check(t.Context(), dir, gh, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	b := report.browser(t.Context(), dir, local.local.root, gh)
	b.Update(tea.WindowSizeMsg{Width: 90, Height: 20})
	b.Init()
	if len(calls) != 2 || len(b.files) != 3 {
		t.Fatal(calls, b.files)
	}
	return dir, b, &calls
}

func press(b *browser, k rune) {
	msg := tea.KeyPressMsg{Code: k}
	if k == 'y' {
		msg.Text = "y"
	}
	b.Update(msg)
}

func loadFocused(t *testing.T, b *browser) {
	t.Helper()
	_, cmd := b.Update(focus(b.results[b.cursor]))
	if cmd == nil {
		t.Fatal("expected fetch")
	}
	b.Update(cmd())
}

func TestInspectActions(t *testing.T) {
	dir, b, calls := inspectFixture(t)
	before := readText(t, dir, "usemine.json")
	press(b, tea.KeyEnter)
	loadFocused(t, b)
	if !strings.Contains(b.previewText, "-edited") || !strings.Contains(b.previewText, "+new") || readText(t, dir, "usemine.json") != before {
		t.Fatal(b.previewText)
	}
	press(b, tea.KeyDown)
	press(b, tea.KeyUp)
	if b.inspect.action != "Update" || len(*calls) != 3 {
		t.Fatal(*calls)
	}
	press(b, tea.KeyEnter)
	press(b, tea.KeyEnter)
	if readText(t, dir, ".usemine", b.files[0].Name) != "new\ttext\n" || b.previewText != "Updated" {
		t.Fatal(b.previewText)
	}
	press(b, tea.KeyDown)
	press(b, tea.KeyEnter)
	press(b, tea.KeyEsc)
	key := b.files[1].Name
	if readText(t, dir, ".usemine", key) == "" {
		t.Fatal("unexpected deletion")
	}
	press(b, tea.KeyEnter)
	press(b, 'y')
	if _, err := os.Stat(filepath.Join(dir, ".usemine", key)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	press(b, tea.KeyDown)
	loadFocused(t, b)
	press(b, tea.KeyEnter)
	if readText(t, dir, ".usemine", b.files[2].Name) != "restored" || len(*calls) != 4 {
		t.Fatal(*calls)
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil || len(m.Instructions) != 3 || m.Instructions[b.files[0].Name].SHA != strings.Repeat("c", 40) || m.Instructions[b.files[2].Name].SHA != strings.Repeat("b", 40) {
		t.Fatal(m, err)
	}
	if _, ok := m.Instructions[key]; ok {
		t.Fatal("still tracked")
	}
}

func TestInspectRejectsStalePreview(t *testing.T) {
	dir, b, _ := inspectFixture(t)
	loadFocused(t, b)
	path := filepath.Join(dir, ".usemine", b.files[0].Name)
	if err := os.WriteFile(path, []byte("concurrent edit"), 0644); err != nil {
		t.Fatal(err)
	}
	before := readText(t, dir, "usemine.json")
	press(b, tea.KeyEnter)
	if readText(t, path) != "concurrent edit" || before != readText(t, dir, "usemine.json") || !strings.Contains(b.previewText, "failed") {
		t.Fatal(b.previewText)
	}
}

func TestInspectLateResponseAndRetry(t *testing.T) {
	_, b, calls := inspectFixture(t)
	press(b, tea.KeyDown)
	press(b, tea.KeyDown)
	_, cmd := b.Update(focus(b.results[2]))
	press(b, tea.KeyUp)
	b.Update(cmd())
	if b.inspect.action != "Uninstall" {
		t.Fatal(b.inspect.action)
	}
	press(b, tea.KeyUp)
	b.Update(loaded{sha: b.files[0].SHA, err: errors.New("offline")})
	if b.inspect.action != "Retry" {
		t.Fatal(b.inspect.action)
	}
	press(b, tea.KeyEnter)
	loadFocused(t, b)
	if len(*calls) != 4 || b.inspect.action != "Update" {
		t.Fatal(*calls)
	}
}

func TestPropertyInspectNavigationReadOnly(t *testing.T) {
	dir, base, _ := inspectFixture(t)
	before := readText(t, dir, "usemine.json")
	rapid.Check(t, func(rt *rapid.T) {
		b := base.inspect.updateReport.browser(context.Background(), dir, base.local.root, github{})
		b.Init()
		b.Update(tea.WindowSizeMsg{Width: rapid.IntRange(48, 120).Draw(rt, "width"), Height: 12})
		for _, k := range rapid.SliceOfN(rapid.SampledFrom([]rune{tea.KeyUp, tea.KeyDown, tea.KeySpace, tea.KeyPgDown}), 1, 30).Draw(rt, "keys") {
			press(b, k)
			if len(b.selected) != 0 || len(b.inspect.completed) != 0 || strings.Contains(b.View().Content, "[ ]") {
				rt.Fatal("inspection selected an item")
			}
		}
		data, err := os.ReadFile(filepath.Join(dir, "usemine.json"))
		if err != nil || string(data) != before {
			rt.Fatal("manifest changed")
		}
	})
}

// Arbitrary navigation and delayed previews must never make an action
// available for a different row, even when responses arrive out of order.
func FuzzInspection(f *testing.F) {
	f.Add([]byte{0, 1, 2, 4, 3, 1, 2, 0})
	f.Add([]byte{2, 0, 2, 1, 2, 3, 2})
	f.Fuzz(func(t *testing.T, events []byte) {
		if len(events) > 64 {
			return
		}
		files := []file{{Name: "a/lib/x.md", SHA: "a"}, {Name: "b/lib/x.md", SHA: "b"}}
		b := newBrowser(t.Context(), github{}, "Outdated", files)
		b.local = &localSelection{titles: headings{"a/lib": "@a", "b/lib": "@b"}}
		b.inspect = &inspection{updateReport: &updateReport{labels: map[string]string{"a/lib/x.md": "Missing", "b/lib/x.md": "Missing"}}}
		b.Init()
		for _, e := range events {
			switch e % 5 {
			case 0:
				press(b, tea.KeyUp)
			case 1:
				press(b, tea.KeyDown)
			case 2, 3:
				sha := files[int(e%5)-2].SHA
				b.Update(loaded{sha: sha, text: "version " + sha})
			case 4:
				press(b, tea.KeySpace)
			}
			current := b.results[b.cursor]
			if b.inspect.action != "" && (b.inspect.action != "Restore" || !strings.HasSuffix(b.previewText, "version "+current.SHA)) {
				t.Fatalf("action on %s with preview %q", current.Name, b.previewText)
			}
		}
	})
}
