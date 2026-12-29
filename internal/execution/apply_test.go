package execution

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/devahmedshendy/usemine/internal/journal"
)

func fixture(t *testing.T) (*os.Root, []journal.Change) {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	if err := root.Mkdir("store", 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"existing", "removed", "manifest"} {
		if err := root.WriteFile(name, []byte("old"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root, testPlan(t, root)
}
func testPlan(t *testing.T, root *os.Root) []journal.Change {
	info, err := root.Stat("existing")
	if err != nil {
		t.Fatal(err)
	}
	old := &journal.Image{Data: []byte("old"), Mode: info.Mode().Perm()}
	next := &journal.Image{Data: []byte("new"), Mode: 0644}
	return []journal.Change{
		{Path: "existing", Before: old, After: next},
		{Path: "roles", CreateDir: true},
		{Path: "roles/new", After: next},
		{Path: "removed", Before: old},
		{Path: "manifest", Before: old, After: next},
	}
}

func expect(t *testing.T, r *os.Root, name, text string) {
	t.Helper()
	data, err := r.ReadFile(name)
	if err != nil || string(data) != text {
		t.Fatalf("%s: %q %v", name, data, err)
	}
}

func TestApply(t *testing.T) {
	root, plan := fixture(t)
	if err := Apply(t.Context(), root, "store", plan); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"existing", "roles/new", "manifest"} {
		expect(t, root, name, "new")
	}
	if _, err := root.Stat("removed"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(root.Name() + "/store"); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestRejectBeforeWriting(t *testing.T) {
	for _, target := range []string{"manifest", "store/target", "../outside"} {
		t.Run(target, func(t *testing.T) {
			root, plan := fixture(t)
			plan[4].Path = target
			plan[4].Before = nil
			if err := Apply(t.Context(), root, "store", plan); err == nil {
				t.Fatal("accepted invalid plan")
			}
			expect(t, root, "existing", "old")
			if files, err := os.ReadDir(root.Name() + "/store"); err != nil || len(files) != 0 {
				t.Fatal(files, err)
			}
		})
	}
}

func TestProcessExitDuringApply(t *testing.T) {
	if dir := os.Getenv("USEMINE_TEST_APPLY_DIR"); dir != "" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		plan := testPlan(t, root)
		err = apply(context.Background(), root, "store", plan, publishWithoutReplacing, func(i int) {
			if i == 0 {
				os.Exit(42)
			}
		})
		t.Fatal("did not interrupt", err)
	}
	t.Attr("capability", "Change execution")
	t.Attr("property", "An interruption between file and manifest writes leaves a pending plan with the original content.")
	root, plan := fixture(t)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestProcessExitDuringApply$")
	cmd.Env = append(os.Environ(), "USEMINE_TEST_APPLY_DIR="+root.Name())
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 42 {
		t.Fatalf("child: %v %s", err, out)
	}
	expect(t, root, "existing", "new")
	expect(t, root, "manifest", "old")
	store, err := root.OpenRoot("store")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	phase, changes, err := journal.Read(store)
	if err != nil || phase != journal.Pending || len(changes) != len(plan) || string(changes[0].Before.Data) != "old" {
		t.Fatal(phase, changes, err)
	}
}

func TestUnsupportedPublishingStopsBeforeChanges(t *testing.T) {
	t.Attr("capability", "Change execution")
	t.Attr("property", "Unsupported safe publication stops the entire plan before any target changes.")
	for _, index := range []int{2, 3} {
		root, plan := fixture(t)
		unsupported := func(*os.Root, string, string) error { return errors.ErrUnsupported }
		selected := []journal.Change{plan[0], plan[1], plan[index]}
		err := apply(t.Context(), root, "store", selected, unsupported, nil)
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Fatal(err)
		}
		expect(t, root, "existing", "old")
		expect(t, root, "removed", "old")
		if _, err := root.Stat("roles"); !os.IsNotExist(err) {
			t.Fatal("created directory")
		}
		if entries, err := os.ReadDir(root.Name() + "/store"); err != nil || len(entries) != 0 {
			t.Fatal(entries, err)
		}
	}
}

func TestPublishWithoutReplacing(t *testing.T) {
	root, _ := fixture(t)
	if err := publishWithoutReplacing(root, "existing", "removed"); !os.IsExist(err) {
		t.Fatalf("expected collision, got %v", err)
	}
	expect(t, root, "removed", "old")
}
