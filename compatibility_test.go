package main_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// Attribute each property to its own CLI executions, including during shrinking.
func listCLI(t *testing.T) func(string) ([]byte, error) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	bin := filepath.Join(t.TempDir(), "usemine")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	args := []string{"build", "-o", bin}
	var cov string
	if root := os.Getenv("USEMINE_COVERAGE"); root != "" {
		var err error
		cov, err = os.MkdirTemp(root, "list-")
		if err != nil {
			t.Fatal(err)
		}
		t.Attr("coverage", cov)
		args = append(args, "-cover")
	}
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return func(dir string) ([]byte, error) {
		cmd := exec.Command(bin, "list")
		cmd.Dir = dir
		if cov != "" {
			cmd.Env = append(os.Environ(), "GOCOVERDIR="+cov)
		}
		return cmd.CombinedOutput()
	}
}

// Ignore presentation order and alignment, but count duplicate rows.
func listRows(out []byte) map[string]int {
	rows := map[string]int{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && (fields[0] == "Installed" || fields[0] == "Missing") {
			rows[strings.Join(fields, " ")]++
		}
	}
	return rows
}

// Keep this fixture independent of the current installer and manifest types.
func TestCLIListsV010ProjectWithoutChangingIt(t *testing.T) {
	t.Attr("capability", "List")
	t.Attr("property", "Listing a v0.1.0 project preserves its files and reports missing instructions.")
	list := listCLI(t)
	dir := t.TempDir()
	roles := filepath.Join(dir, ".usemine", "demo", "library", "roles")
	if err := os.MkdirAll(roles, 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(dir, "usemine.json"): `{
  "instructions": {
    "demo/library/roles/reader.md": {"sha":"aa2b5022943c16ab0f55f131584d7c7602a10976"},
    "demo/library/roles/reviewer.md": {"sha":"212414ea5d29ded4afffca57f6e8640943574056"}
  }
}`,
		filepath.Join(roles, "reader.md"): "Read the brief.\n",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := list(dir)
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	want := map[string]int{"Installed roles/reader": 1, "Missing roles/reviewer": 1}
	if got := listRows(out); !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for path, want := range files {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("list changed %s or made it unreadable: %v", path, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(roles, "reviewer.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected reviewer.md to remain missing, got %v", err)
	}
}

func TestCLIListStatus(t *testing.T) {
	t.Attr("capability", "List")
	t.Attr("property", "List reports only tracked instructions, each once with its correct local status, preserving the manifest and untracked files.")
	list := listCLI(t)
	cases := 0
	rapid.Check(t, func(rt *rapid.T) {
		dir := t.TempDir()
		untracked := filepath.Join(dir, ".usemine", "sample", "library", "local.md")
		if err := os.MkdirAll(filepath.Dir(untracked), 0755); err != nil {
			rt.Fatal(err)
		}
		if err := os.WriteFile(untracked, []byte("local notes"), 0644); err != nil {
			rt.Fatal(err)
		}
		count := rapid.IntRange(0, 10).Draw(rt, "count")
		tracked := map[string]map[string]string{}
		want := map[string]int{}
		for i := 0; i < count; i++ {
			folder := rapid.SampledFrom([]string{"", "roles/", "roles/team/"}).Draw(rt, "folder")
			name := fmt.Sprintf("%srule%d", folder, i)
			key := "sample/library/" + name + ".md"
			// Git blob ID of an empty file in a v0.1.0 manifest.
			tracked[key] = map[string]string{"sha": "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"}
			status := "Missing"
			if rapid.Bool().Draw(rt, "exists") {
				path := filepath.Join(dir, ".usemine", key)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					rt.Fatal(err)
				}
				if err := os.WriteFile(path, nil, 0644); err != nil {
					rt.Fatal(err)
				}
				status = "Installed"
			}
			want[status+" "+name] = 1
		}
		data, err := json.Marshal(map[string]any{"instructions": tracked})
		if err != nil {
			rt.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "usemine.json"), data, 0644); err != nil {
			rt.Fatal(err)
		}
		out, err := list(dir)
		if err != nil {
			rt.Fatalf("list: %v\n%s", err, out)
		}
		if got := listRows(out); !maps.Equal(got, want) {
			rt.Fatalf("got %v, want %v", got, want)
		}
		for path, expected := range map[string]string{untracked: "local notes", filepath.Join(dir, "usemine.json"): string(data)} {
			if body, err := os.ReadFile(path); err != nil || string(body) != expected {
				rt.Fatalf("list changed %s: %v", path, err)
			}
		}
		cases++
	})
	if !t.Failed() {
		t.Attr("scenarios", fmt.Sprint(cases))
	}
}
