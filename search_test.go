package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type transport func(*http.Request) (*http.Response, error)

func (r transport) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func TestRepositoryAndPreview(t *testing.T) {
	for _, name := range []string{"owner/lib", "owner/lib.usemine", "owner/plain"} {
		t.Run(name, func(t *testing.T) {
			gh := github{&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Path, "/trees/") && req.URL.Query().Get("recursive") != "1" {
					t.Fatal("expected recursive search")
				}
				status := 200
				text := ""
				switch req.URL.Path {
				case "/repos/owner/plain.usemine/git/trees/HEAD":
					status = 404
				case "/repos/owner/lib.usemine/git/trees/HEAD", "/repos/owner/plain/git/trees/HEAD":
					text = `{"tree":[{"path":"roles/test.MD","type":"blob","mode":"100644","sha":"abc"},{"path":"x.md","type":"tree"},{"path":"link.md","type":"blob","mode":"120000"},{"path":"go.mod","type":"blob","mode":"100644"}]}`
				case "/repos/owner/lib.usemine/git/blobs/abc", "/repos/owner/plain/git/blobs/abc":
					if req.Header.Get("Accept") != "application/vnd.github.raw+json" {
						t.Error("expected raw Markdown")
					}
					text = "Hello\x1b[2J\a"
				default:
					t.Fatalf("unexpected URL %s", req.URL)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(text))}, nil
			})}, "https://example.test"}
			repo, files, err := gh.list(t.Context(), name)
			if err != nil || len(files) != 1 || files[0].Name != "roles/test.MD" {
				t.Fatal(repo, files, err)
			}
			s, err := gh.blob(t.Context(), repo, files[0])
			if err != nil || strings.ContainsAny(clean(s), "\x1b\a") || !strings.Contains(s, "Hello") {
				t.Fatal(s, err)
			}
		})
	}
}

func TestBrowser(t *testing.T) {
	files := []file{{Name: "first.md", SHA: "a"}, {Name: "second.md", SHA: "b"}}
	m := newBrowser(t.Context(), github{}, "owner/lib", files)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 15})
	m.Init()
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(loaded{sha: "b", text: "second preview"})
	m.Update(loaded{sha: "a", text: "first preview"})
	if m.previewText != "second preview" {
		t.Fatal("stale preview replaced the current file")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.previewText != "first preview" {
		t.Fatal("did not restore cached preview")
	}
	for _, r := range "SEC" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if len(m.results) != 1 || m.previewText != "second preview" {
		t.Fatal("filter did not update preview")
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if len(m.results) != 0 || !strings.Contains(m.View().Content, "No matching") {
		t.Fatal("missing empty state")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m.show(strings.Repeat("word ", 100))
	for _, width := range []int{48, 80, 120} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 15})
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) > 15 {
			t.Fatalf("overflow: %d lines", len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > width {
				t.Error(fmt.Sprintf("overflow at %d: %q", width, line))
			}
		}
	}
}
