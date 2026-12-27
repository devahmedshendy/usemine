package main

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
)

func TestPlanInstructions(t *testing.T) {
	t.Attr("capability", "Change planning")
	t.Attr("property", "Planning preserves project files and includes the manifest together with the requested changes.")
	dir, b := removalFixture(t)
	original := readText(t, dir, "usemine.json")
	m, err := readManifest(dir + "/usemine.json")
	if err != nil {
		t.Fatal(err)
	}
	const edit = "a/lib/roles/one.md"
	const remove = "a/lib/two.md"
	const first = "a/lib/new/team/a.md"
	const second = "a/lib/new/team/b.md"
	delete(m.Instructions, remove)
	for _, key := range []string{first, second, edit} {
		m.Instructions[key] = revision{SHA: strings.Repeat("c", 40)}
	}
	changes, err := planInstructions(b.local.root, m, []instructionMutation{
		{replaceInstruction, edit, "replacement"}, {removeInstruction, remove, ""}, {createInstruction, first, "new"}, {createInstruction, second, "new"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".usemine/" + edit, ".usemine/" + remove, ".usemine/a/lib/new", ".usemine/a/lib/new/team", ".usemine/" + first, ".usemine/" + second, "usemine.json"}
	if len(changes) != len(want) {
		t.Fatal(changes)
	}
	for i, c := range changes {
		if c.Path != want[i] || c.CreateDir != (i == 2 || i == 3) {
			t.Fatal(i, c)
		}
	}
	if string(changes[0].Before.Data) != "edited" || string(changes[0].After.Data) != "replacement" || changes[1].After != nil || changes[4].Before != nil {
		t.Fatal("wrong file images")
	}
	last := changes[len(changes)-1]
	var after manifest
	if string(last.Before.Data) != original || json.Unmarshal(last.After.Data, &after) != nil || !maps.Equal(after.Instructions, m.Instructions) {
		t.Fatal("wrong manifest images")
	}
	if readText(t, dir, "usemine.json") != original || readText(t, dir, ".usemine", edit) != "edited" || readText(t, dir, ".usemine", remove) != "a/libtwo.md" {
		t.Fatal("planning changed files")
	}
	if _, err := b.local.root.Lstat(".usemine/a/lib/new"); !os.IsNotExist(err) {
		t.Fatal("created directory")
	}
	// Missing-only removal has no file operation.
	m, err = readManifest(dir + "/usemine.json")
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Instructions, "b/lib/two.md")
	only, err := planInstructions(b.local.root, m, nil)
	if err != nil || len(only) != 1 || only[0].Path != "usemine.json" {
		t.Fatal(only, err)
	}
}

func TestRejectConflictingPlan(t *testing.T) {
	dir, b := removalFixture(t)
	m, err := readManifest(dir + "/usemine.json")
	if err != nil {
		t.Fatal(err)
	}
	create := func(key string) instructionMutation {
		m.Instructions[key] = revision{SHA: strings.Repeat("a", 40)}
		return instructionMutation{createInstruction, key, "value"}
	}
	a := create("a/lib/new.md")
	child := create(a.key + "/child.md")
	for _, items := range [][]instructionMutation{{a, a}, {child, a}, {a, child}, {create("a/lib/two.md")}, {create("../escape.md")}, {create(".usemine/../x")}, {create(".recovery/lib/file.md")}} {
		if _, err := planInstructions(b.local.root, m, items); err == nil {
			t.Fatal(items)
		}
	}
}
