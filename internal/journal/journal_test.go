package journal

import (
	"os"
	"reflect"
	"testing"
)

func storage(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}
func plan() []Change {
	return []Change{
		{Path: "roles", CreateDir: true},
		{Path: "roles/new.md", After: &Image{Data: []byte{}, Mode: 0644}},
		{Path: "edit.md", Before: &Image{Data: []byte{0, 255}, Mode: 0600}, After: &Image{Data: []byte("new"), Mode: 0644}},
		{Path: "gone.md", Before: &Image{Mode: 0644}},
	}
}

func TestJournalReopen(t *testing.T) {
	t.Attr("capability", "Recovery journal")
	t.Attr("property", "Reopening preserves original content and distinguishes pending changes from committed changes.")
	dir := t.TempDir()
	check := func(want Phase, changes []Change) {
		t.Helper()
		phase, got, err := Read(storage(t, dir))
		if err != nil || phase != want || !reflect.DeepEqual(changes, got) {
			t.Fatalf("phase %q, changes %#v, error %v", phase, got, err)
		}
	}
	r := storage(t, dir)
	check(Empty, nil)
	if Commit(r) == nil {
		t.Fatal("committed empty journal")
	}
	if err := r.WriteFile("preparing.tmp", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	check(Empty, nil)
	if err := Prepare(r, plan()); err != nil {
		t.Fatal(err)
	}
	r.Close()
	check(Pending, plan())
	r = storage(t, dir)
	if Prepare(r, plan()[:1]) == nil || Clear(r, Committed) == nil {
		t.Fatal("overwrote pending journal")
	}
	check(Pending, plan())
	if err := Commit(r); err != nil {
		t.Fatal(err)
	}
	r.Close()
	check(Committed, plan())
	r = storage(t, dir)
	if Clear(r, Pending) == nil || Prepare(r, plan()) == nil {
		t.Fatal("discarded committed journal")
	}
	check(Committed, plan())
	if err := Clear(r, Committed); err != nil {
		t.Fatal(err)
	}
	check(Empty, nil)
	if err := Prepare(r, plan()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Clear(r, Pending); err != nil {
			t.Fatal(err)
		}
	}
	check(Empty, nil)
}

func TestInvalidJournalBlocksChanges(t *testing.T) {
	for _, body := range []string{"{", `{"version":2,"changes":[{"path":"dir","createDir":true}]}`, `{"version":1,"changes":[{"path":"../x","createDir":true}]}`, "both"} {
		t.Run(body, func(t *testing.T) {
			r := storage(t, t.TempDir())
			if body == "both" {
				if err := Prepare(r, plan()); err != nil {
					t.Fatal(err)
				}
				data, err := r.ReadFile(string(Pending))
				if err != nil {
					t.Fatal(err)
				}
				if err := r.WriteFile(string(Committed), data, 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := r.WriteFile(string(Pending), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Read(r); err == nil || Prepare(r, plan()) == nil || Commit(r) == nil || Clear(r, Pending) == nil {
				t.Fatal("accepted damaged journal")
			}
		})
	}
}

func TestRejectInvalidPlan(t *testing.T) {
	r := storage(t, t.TempDir())
	for _, path := range []string{"", "..", ".", "/tmp/x", "x/../y", "x\\y", "C:/a", "a\x00b"} {
		if Prepare(r, []Change{{Path: path, CreateDir: true}}) == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	for _, changes := range [][]Change{nil, {plan()[0], plan()[0]}, {{Path: "a"}}, {{Path: "a", CreateDir: true, After: &Image{}}}} {
		if Prepare(r, changes) == nil {
			t.Fatal("accepted invalid changes")
		}
	}
}
