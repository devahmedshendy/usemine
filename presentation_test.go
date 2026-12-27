package main

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestRepositoryHeadings(t *testing.T) {
	keys := []string{"alice/library.useMine/a.md", "alice/library.useMine/b.md", "bob/roles.useMine/a.md", "bob/other/a.md", "eve/lib/a.md", "eve/lib.usemine/a.md"}
	titles := repositoryHeadings(keys)
	if titles["alice/library.useMine"] != "@alice" || titles["bob/roles.useMine"] != "@bob / roles" || titles["bob/other"] != "@bob / other" || titles["eve/lib"] == titles["eve/lib.usemine"] {
		t.Fatal(titles)
	}
	var b strings.Builder
	titles.render(&b, map[string]string{keys[2]: "Missing"}, nil)
	if b.String() != "@bob / roles\n\n  Missing  a\n\n" {
		t.Fatal(b.String())
	}
}

func TestSearchAndInstallPresentation(t *testing.T) {
	repo := "alice/instructions.useMine"
	files := []file{{Name: "roles/Lead.MD", SHA: "a"}, {Name: "two.md", SHA: "b"}}
	m := newBrowser(t.Context(), github{}, repo, files)
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	view := ansi.Strip(m.View().Content)
	for _, part := range []string{"@alice", "[✓] roles/Lead", "[ ] two", "Preview  roles/Lead"} {
		if !strings.Contains(view, part) {
			t.Fatal(view)
		}
	}
	if strings.Contains(view, repo) || strings.Contains(strings.ToLower(view), ".md") || m.chosen()[0].Name != "roles/Lead.MD" {
		t.Fatal(view)
	}
	var b strings.Builder
	if err := reportInstall(&b, repo, files, []string{repo + "/two.md"}); err != nil {
		t.Fatal(err)
	}
	if b.String() != `@alice

  Already installed  roles/Lead
  Installed          two

1 installed · 1 already installed
` {
		t.Fatal(b.String())
	}
}
