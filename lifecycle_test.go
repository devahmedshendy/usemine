package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

func TestSearchFallback(t *testing.T) {
	t.Attr("capability", "Search")
	t.Attr("property", "Search falls back to the plain repository only when the preferred repository returns 404.")
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		wantRepo string
	}{
		{"preferred exists", 200, `{"tree":[]}`, "owner/lib.usemine"},
		{"not found", 404, "", "owner/lib"},
		{"access denied", 403, "", ""},
		{"rate limited", 429, "", ""},
		{"server failure", 500, "", ""},
		{"incomplete results", 200, `{"tree":[],"truncated":true}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plainRequested := false
			gh := github{&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/repos/owner/lib.usemine/git/trees/HEAD":
					return treeResponse(tc.status, tc.body), nil
				case "/repos/owner/lib/git/trees/HEAD":
					plainRequested = true
					return treeResponse(200, `{"tree":[]}`), nil
				default:
					return nil, fmt.Errorf("unexpected request: %s", req.URL)
				}
			})}, "https://example.test"}
			repo, _, err := gh.list(t.Context(), "owner/lib")
			if plainRequested != (tc.wantRepo == "owner/lib") || repo != tc.wantRepo || (err != nil) != (tc.wantRepo == "") {
				t.Fatalf("resolved %q, requested plain repository: %t, error: %v", repo, plainRequested, err)
			}
		})
	}
}

// A missing file is still pinned. An uninstalled file has no pin.
func TestPropertyReinstallAfterRemoval(t *testing.T) {
	t.Attr("capability", "Install / Uninstall")
	t.Attr("property", "Reinstall takes new revisions only for uninstalled instructions, restoring missing copies at their recorded revision.")
	cases := 0
	rapid.Check(t, func(rt *rapid.T) {
		dir := t.TempDir()
		root, err := os.OpenRoot(dir)
		if err != nil {
			rt.Fatal(err)
		}
		defer root.Close()
		repos := []string{"a/lib", "b/lib"}
		names := []string{"one.md", "roles/one.md", "roles/team/one.md"}
		want := map[string]revision{}
		fetch := func(f file) (string, error) { return f.SHA, nil }
		batch := func(repo string, epoch int) {
			var files []file
			for i, name := range names {
				sha := fmt.Sprintf("%040x", epoch*10+i)
				files = append(files, file{Name: name, SHA: sha})
				key := repo + "/" + name
				if _, ok := want[key]; !ok {
					want[key] = revision{SHA: sha}
				}
			}
			if _, err := install(dir, repo, files, fetch); err != nil {
				rt.Fatal(err)
			}
		}
		for i, repo := range repos {
			batch(repo, i+1)
		}
		removed := map[string]bool{}
		absent := map[string]bool{}
		for _, repo := range repos {
			for _, name := range names {
				key := repo + "/" + name
				if rapid.Bool().Draw(rt, "missing "+key) {
					absent[key] = true
					if err := os.Remove(filepath.Join(dir, ".usemine", key)); err != nil {
						rt.Fatal(err)
					}
				}
				if rapid.Bool().Draw(rt, "uninstall "+key) {
					removed[key] = true
					absent[key] = true
					delete(want, key)
				}
			}
		}
		path := filepath.Join(dir, "usemine.json")
		m, err := readManifest(path)
		if err != nil {
			rt.Fatal(err)
		}
		b, err := uninstallBrowser(rt.Context(), root, m)
		if err != nil {
			rt.Fatal(err)
		}
		b.selected = removed
		if err := uninstall(dir, b.local, b.chosen()); err != nil {
			rt.Fatal(err)
		}
		checkProject := func() {
			var state struct{ Instructions map[string]revision }
			raw, err := os.ReadFile(path)
			if err != nil {
				rt.Fatal(err)
			}
			if err := json.Unmarshal(raw, &state); err != nil {
				rt.Fatal(err)
			}
			if !maps.Equal(state.Instructions, want) {
				rt.Fatalf("pins: got %v, want %v", state.Instructions, want)
			}
			for key := range absent {
				if _, err := os.Lstat(filepath.Join(dir, ".usemine", key)); !os.IsNotExist(err) {
					rt.Fatalf("%s should be absent, got %v", key, err)
				}
			}
			for key, pin := range want {
				if absent[key] {
					continue
				}
				data, err := os.ReadFile(filepath.Join(dir, ".usemine", key))
				if err != nil || string(data) != pin.SHA {
					rt.Fatalf("%s: got %q, want %s, err %v", key, data, pin.SHA, err)
				}
			}
		}
		checkProject()
		for i, repo := range repos {
			batch(repo, i+3)
		}
		clear(absent)
		checkProject()
		cases++
	})
	if !t.Failed() {
		t.Attr("scenarios", fmt.Sprint(cases))
	}
}
