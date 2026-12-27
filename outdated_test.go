package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func treeResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}

func treeItem(path, sha string) string {
	return fmt.Sprintf(`{"path":%q,"mode":"100644","type":"blob","sha":%q}`, path, sha)
}

func TestOutdatedPartialReport(t *testing.T) {
	dir, b := removalFixture(t)
	before := readText(t, dir, "usemine.json")
	calls := 0
	gh := github{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Query().Get("recursive") != "1" {
			t.Fatal(r.URL)
		}
		switch r.URL.Path {
		case "/repos/a/lib/git/trees/HEAD":
			return treeResponse(404, ""), nil
		case "/repos/b/lib/git/trees/HEAD":
			return treeResponse(200, `{"tree":[`+treeItem("roles/one.md", strings.Repeat("d", 40))+","+treeItem("two.md", strings.Repeat("c", 40))+`]}`), nil
		default:
			t.Fatalf("unexpected request: %s", r.URL)
			return nil, nil
		}
	})}, "https://example.test"}
	var out strings.Builder
	err := outdated(t.Context(), dir, gh, &out)
	const want = `@a

  Unable to check · Repository unavailable

@b

  Update available  roles/one
  Missing           two

1 update available · 1 missing
1 repository could not be checked
`
	if !errors.Is(err, errIncomplete) || calls != 2 || out.String() != want {
		t.Fatalf("%v (%d requests)\n%s", err, calls, out.String())
	}
	if before != readText(t, dir, "usemine.json") {
		t.Fatal("manifest changed")
	}
	for _, f := range b.files {
		path, exists, err := localPath(b.local.root, f.Name)
		if err != nil || exists == b.local.missing[f.Name] {
			t.Fatal(f, err)
		}
		if exists {
			want := strings.Replace(f.Name, "/lib/", "/lib", 1)
			if f.Name == "a/lib/roles/one.md" {
				want = "edited"
			}
			if readText(t, dir, path) != want {
				t.Fatal("content changed", f.Name)
			}
		}
	}
}

func TestOutdatedEmptyAndMissing(t *testing.T) {
	dir := t.TempDir()
	var out strings.Builder
	if err := outdated(t.Context(), dir, github{}, &out); err != nil || out.String() != "No instructions installed.\n" {
		t.Fatal(err, out.String())
	}
	if err := writeManifest(dir, manifest{Instructions: map[string]revision{"a/lib/gone.md": {SHA: strings.Repeat("a", 40)}}}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := outdated(t.Context(), dir, github{}, &out); err != nil || out.String() != "@a\n\n  Missing  gone\n\n1 missing\n" {
		t.Fatal(err, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".usemine")); !os.IsNotExist(err) {
		t.Fatal("created installation directory")
	}
}

// Vary availability and revisions independently across repositories.
func TestPropertyOutdated(t *testing.T) {
	dir := t.TempDir()
	sha := strings.Repeat("a", 40)
	for _, owner := range []string{"a", "b", "c"} {
		if _, err := install(dir, owner+"/lib", []file{{Name: owner + ".md", SHA: sha}}, func(file) (string, error) { return "original", nil }); err != nil {
			t.Fatal(err)
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		states := map[string]string{}
		failures, changes := 0, 0
		for _, owner := range []string{"a", "b", "c"} {
			state := rapid.SampledFrom([]string{"same", "new", "gone", "timeout", "truncated", "invalid", "limited", "offline"}).Draw(rt, owner)
			states[owner] = state
			switch state {
			case "same":
			case "new", "gone":
				changes++
			default:
				failures++
			}
		}
		gh := github{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			owner := strings.Split(r.URL.Path, "/")[2]
			rev := sha
			switch states[owner] {
			case "timeout":
				return nil, context.DeadlineExceeded
			case "offline":
				return nil, errors.New("offline")
			case "limited":
				return treeResponse(429, ""), nil
			case "truncated":
				return treeResponse(200, `{"tree":[],"truncated":true}`), nil
			case "invalid":
				return treeResponse(200, `{"tree":[{}]}`), nil
			case "gone":
				return treeResponse(200, `{"tree":[]}`), nil
			case "new":
				rev = strings.Repeat("b", 40)
			}
			return treeResponse(200, `{"tree":[`+treeItem(owner+".md", rev)+`]}`), nil
		})}, "https://example.test"}
		var out strings.Builder
		err := outdated(rt.Context(), dir, gh, &out)
		got := out.String()
		if (failures > 0) != errors.Is(err, errIncomplete) || strings.Count(got, "Unable to check") != failures ||
			strings.Contains(got, "up to date") != (failures+changes == 0) {
			rt.Fatal(err, got)
		}
		for owner, state := range states {
			label := map[string]string{"new": "Update available", "gone": "Removed upstream"}[state]
			if label != "" && !strings.Contains(got, "@"+owner+"\n\n  "+label+"  "+owner+"\n") {
				rt.Fatal(got)
			}
			if label == "" && strings.Contains(got, "  "+owner+"\n") {
				rt.Fatal(got)
			}
		}
	})
}

func FuzzOutdatedTree(f *testing.F) {
	f.Add(`{"tree":[]}`)
	f.Add(`{"tree":[],"truncated":true}`)
	f.Add(`{"tree":[` + treeItem("test.md", strings.Repeat("a", 40)) + `]}`)
	f.Fuzz(func(t *testing.T, body string) {
		files, err := decodeTree(strings.NewReader(body))
		if err != nil && len(files) != 0 {
			t.Fatal("partial tree returned")
		}
		for _, file := range files {
			if file.Type != "blob" || !strings.HasSuffix(strings.ToLower(file.Name), ".md") ||
				(file.Mode != "100644" && file.Mode != "100755") {
				t.Fatal(file)
			}
		}
	})
}
