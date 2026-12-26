package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
}

// Never follow a link in a tracked path, including the .usemine directory.
func localPath(root *os.Root, key string) (string, bool, error) {
	if !fs.ValidPath(key) || strings.Count(key, "/") < 2 || clean(key) != key ||
		strings.ContainsAny(key, "\\:\n\r") || strings.Contains(strings.ToLower("/"+key+"/"), "/.git/") {
		return "", false, fmt.Errorf("invalid instruction path %q", key)
	}
	parts := strings.Split(".usemine/"+key, "/")
	path := ""
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := root.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if i == len(parts)-1 && info.Mode().IsRegular() {
			return path, true, nil
		}
		if !info.IsDir() || i == len(parts)-1 {
			return "", false, fmt.Errorf("unexpected file type at %s", path)
		}
	}
	return "", false, nil
}

func (l *localSelection) label(key string) string {
	if l.missing[key] {
		return key + " (missing)"
	}
	return key
}

func (l *localSelection) preview(key string) string {
	if l.missing[key] {
		return "Missing locally. Only the tracking entry will be removed."
	}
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

func uninstallBrowser(ctx context.Context, root *os.Root, m manifest) (*browser, error) {
	local := &localSelection{root: root, missing: map[string]bool{}}
	var files []file
	for _, key := range slices.Sorted(maps.Keys(m.Instructions)) {
		_, exists, err := localPath(root, key)
		if err != nil {
			return nil, err
		}
		local.missing[key] = !exists
		files = append(files, file{Name: key, SHA: m.Instructions[key].SHA})
	}
	b := newBrowser(ctx, github{}, "Uninstall", files)
	b.local = local
	return b, nil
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
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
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
	b, err := uninstallBrowser(ctx, root, m)
	if err != nil {
		return err
	}
	if _, err = tea.NewProgram(b).Run(); err != nil || !b.confirmed {
		return err
	}
	chosen := b.chosen()
	if err := uninstall(dir, b.local, chosen); err != nil {
		return err
	}
	fmt.Printf("Uninstalled %d\n", len(chosen))
	return nil
}

// Stage files until the manifest is committed so a failed batch can be restored.
func uninstall(dir string, local *localSelection, chosen []file) error {
	if len(chosen) == 0 {
		return nil
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		return err
	}
	var paths []string
	for _, f := range chosen {
		rev, tracked := m.Instructions[f.Name]
		missing, seen := local.missing[f.Name]
		path, exists, err := localPath(local.root, f.Name)
		if err != nil {
			return err
		}
		if !tracked || !seen || rev.SHA != f.SHA || missing == exists {
			return fmt.Errorf("installation changed for %s; run uninstall again", f.Name)
		}
		if exists {
			paths = append(paths, path)
		}
		delete(m.Instructions, f.Name)
	}
	if len(paths) == 0 {
		return writeManifest(dir, m)
	}
	return removeBatch(dir, local.root, paths, func() error { return writeManifest(dir, m) })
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
