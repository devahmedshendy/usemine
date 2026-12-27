package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestListEmptyProject(t *testing.T) {
	dir := t.TempDir()
	var out strings.Builder
	if err := listInstructions(dir, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "No instructions installed.\n" {
		t.Fatal(out.String())
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestListTrackedInstructions(t *testing.T) {
	dir := t.TempDir()
	for repo, names := range map[string][]string{
		"z/library":         {"notes.md"},
		"a/library.useMine": {"team lead.md", "roles/notes.md", "roles/sub/manager.md"},
	} {
		var files []file
		for _, name := range names {
			files = append(files, file{Name: name, SHA: strings.Repeat("a", 40)})
		}
		if _, err := install(dir, repo, files, func(file) (string, error) { return "example", nil }); err != nil {
			t.Fatal(err)
		}
	}
	base := filepath.Join(dir, ".usemine", "a/library.useMine")
	missing := filepath.Join(base, "roles/notes.md")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "untracked.md"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := listInstructions(dir, &out); err != nil {
		t.Fatal(err)
	}
	const want = `@a

  Missing    roles/notes
  Installed  roles/sub/manager
  Installed  team lead

@z

  Installed  notes

4 instructions from 2 repositories
`
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("list restored a missing file")
	}
}

func TestListMissingInstallation(t *testing.T) {
	dir := t.TempDir()
	m := manifest{Instructions: map[string]revision{testRepo + "/one.md": {SHA: strings.Repeat("a", 40)}}}
	if err := writeManifest(dir, m); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := listInstructions(dir, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "@owner\n\n  Missing  one\n\n1 instruction from 1 repository\n" {
		t.Fatal(out.String())
	}
}

func TestListInvalidKey(t *testing.T) {
	for _, key := range []string{"one.md", testRepo + "/../one.md", testRepo + "/a\nb.md"} {
		dir := t.TempDir()
		m := manifest{Instructions: map[string]revision{key: {SHA: strings.Repeat("a", 40)}}}
		if err := writeManifest(dir, m); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := listInstructions(dir, &out); err == nil || out.Len() != 0 {
			t.Fatalf("accepted %q", key)
		}
	}
}

func TestPropertyListMarksOnlyMissingFiles(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		dir := t.TempDir()
		names := rapid.SliceOfNDistinct(rapid.StringMatching("[a-z]{1,8}"), 1, 10, rapid.ID[string]).Draw(rt, "names")
		m := manifest{Instructions: map[string]revision{}}
		missing := map[string]bool{}
		for _, name := range names {
			leaf := name + ".md"
			key := testRepo + "/" + rapid.SampledFrom([]string{"", "roles/", "roles/team/"}).Draw(rt, "folder") + leaf
			m.Instructions[key] = revision{SHA: strings.Repeat("a", 40)}
			missing[key] = rapid.Bool().Draw(rt, "missing")
			if !missing[key] {
				path := filepath.Join(dir, ".usemine", key)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					rt.Fatal(err)
				}
				if err := os.WriteFile(path, nil, 0644); err != nil {
					rt.Fatal(err)
				}
			}
		}
		if err := writeManifest(dir, m); err != nil {
			rt.Fatal(err)
		}
		var out strings.Builder
		if err := listInstructions(dir, &out); err != nil {
			rt.Fatal(err)
		}
		for key, absent := range missing {
			status := "Installed"
			if absent {
				status = "Missing"
			}
			line := strings.TrimSuffix(strings.TrimPrefix(key, testRepo+"/"), ".md")
			matches := 0
			for _, row := range strings.Split(out.String(), "\n") {
				if strings.Join(strings.Fields(row), " ") == status+" "+line {
					matches++
				}
			}
			if matches != 1 {
				rt.Fatalf("expected one %q in %q", line, out.String())
			}
		}
	})
}
