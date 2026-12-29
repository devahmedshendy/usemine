package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/devahmedshendy/usemine/internal/execution"
)

func TestFirstInstallationPlan(t *testing.T) {
	t.Attr("capability", "Workspace")
	t.Attr("property", "A first installation can prepare recovery storage and apply its plan in an empty project.")
	dir := t.TempDir()
	err := withProjectChange(dir, func(s *projectState) error {
		if err := prepareWorkspace(s.root); err != nil {
			return err
		}
		const key = "owner/lib/roles/manager.md"
		s.manifest.Instructions[key] = revision{SHA: strings.Repeat("a", 40)}
		plan, err := planInstructions(s.root, s.manifest, []instructionMutation{{createInstruction, key, "role"}})
		if err != nil {
			return err
		}
		return execution.Apply(t.Context(), s.root, recoveryStorage, plan)
	})
	if err != nil {
		t.Fatal(err)
	}
	if readText(t, dir, ".usemine/owner/lib/roles/manager.md") != "role" {
		t.Fatal("wrong content")
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil || len(m.Instructions) != 1 {
		t.Fatal(m, err)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, recoveryStorage)); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestWorkspacePreservesRecoveryData(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := prepareWorkspace(root); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(recoveryStorage+"/pending.json", []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := prepareWorkspace(root); err != nil {
		t.Fatal(err)
	}
	if readText(t, root.Name(), recoveryStorage, "pending.json") != "pending" {
		t.Fatal("lost recovery data")
	}
}

func TestWorkspaceRejectsLinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, ".usemine")); err != nil {
		t.Skip(err)
	}
	if err := prepareWorkspace(root); err == nil {
		t.Fatal("accepted linked workspace")
	}
}
