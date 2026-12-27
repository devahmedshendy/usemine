package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

type localSelection struct {
	root    *os.Root
	missing map[string]bool
	titles  headings
}

func (l *localSelection) preview(key string) string {
	if l.missing[key] {
		return "Missing locally. Only the tracking entry will be removed."
	}
	unlock, err := tryProjectLock(l.root.Name())
	if err != nil {
		return clean(err.Error())
	}
	defer unlock()
	f, err := l.root.Open(filepath.Join(".usemine", key))
	if err != nil {
		return "Preview unavailable."
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return "Preview unavailable."
	}
	return clean(string(data))
}

func newUninstallBrowser(ctx context.Context, root *os.Root, m manifest, missing map[string]bool) *browser {
	local := &localSelection{root: root, missing: missing}
	var files []file
	for _, key := range slices.Sorted(maps.Keys(m.Instructions)) {
		files = append(files, file{Name: key, SHA: m.Instructions[key].SHA})
	}
	b := newBrowser(ctx, github{}, "Uninstall", files)
	local.titles = repositoryHeadings(slices.Collect(maps.Keys(m.Instructions)))
	b.local = local
	return b
}

func (m *browser) reviewKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "y", "Y":
		if m.width < 48 || m.height < 10 {
			return nil
		}
		m.confirmed = true
		return tea.Quit
	case "n", "N", "esc", "enter", "ctrl+c":
		return tea.Quit
	case "up":
		m.pane.ScrollUp(1)
	case "down":
		m.pane.ScrollDown(1)
	case "pgup":
		m.pane.ScrollUp(m.pane.Height())
	case "pgdown":
		m.pane.ScrollDown(m.pane.Height())
	}
	return nil
}

func runUninstall(ctx context.Context, dir string) error {
	m, missing, err := readInventory(dir)
	if err != nil {
		return err
	}
	if len(m.Instructions) == 0 {
		fmt.Println("No instructions installed.")
		return nil
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("uninstall requires an interactive terminal")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	b := newUninstallBrowser(ctx, root, m, missing)
	if _, err = tea.NewProgram(b).Run(); err != nil || !b.confirmed {
		return err
	}
	chosen := b.chosen()
	if err := uninstall(dir, b.local, chosen); err != nil {
		return err
	}
	return b.local.reportUninstall(os.Stdout, chosen)
}

func (l *localSelection) reportUninstall(out io.Writer, chosen []file) error {
	labels := map[string]string{}
	for _, f := range chosen {
		labels[f.Name] = "Uninstalled"
	}
	var b strings.Builder
	l.titles.render(&b, labels, nil)
	fmt.Fprintf(&b, "%d uninstalled\n", len(chosen))
	_, err := io.WriteString(out, b.String())
	return err
}

// Stage files until the manifest is committed so a failed batch can be restored.
func uninstall(dir string, local *localSelection, chosen []file) error {
	if len(chosen) == 0 {
		return nil
	}
	return withProjectChange(dir, func(state *projectState) error {
		return state.uninstall(local.missing, chosen)
	})
}

func (s *projectState) uninstall(missingAtReview map[string]bool, chosen []file) error {
	var paths []string
	for _, f := range chosen {
		rev, tracked := s.manifest.Instructions[f.Name]
		missing, seen := missingAtReview[f.Name]
		path, exists, err := localPath(s.root, f.Name)
		if err != nil {
			return err
		}
		if !tracked || !seen || rev.SHA != f.SHA || missing == exists {
			return fmt.Errorf("installation changed for %s; run uninstall again", f.Name)
		}
		if exists {
			paths = append(paths, path)
		}
		delete(s.manifest.Instructions, f.Name)
	}
	if len(paths) == 0 {
		return s.save()
	}
	return removeBatch(s.dir, s.root, paths, s.save)
}

func removeBatch(dir string, root *os.Root, paths []string, commit func() error) error {
	stage, err := os.MkdirTemp(dir, ".usemine-remove-")
	if err != nil {
		return err
	}
	defer os.Remove(stage)
	var moved []string
	rollback := func(cause error) error {
		for i, tmp := range moved {
			cause = errors.Join(cause, root.Rename(tmp, paths[i]))
		}
		return cause
	}
	for i, path := range paths {
		tmp := filepath.Join(filepath.Base(stage), fmt.Sprint(i))
		if err := root.Rename(path, tmp); err != nil {
			return rollback(err)
		}
		moved = append(moved, tmp)
	}
	if err := commit(); err != nil {
		return rollback(err)
	}
	for _, tmp := range moved {
		err = errors.Join(err, root.Remove(tmp))
	}
	return err
}
