package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Each key is a directory or a file (nil subtree).
type instructionTree map[string]instructionTree

func listInstructions(dir string, out io.Writer) error {
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		return err
	}
	count := len(m.Instructions)
	if count == 0 {
		_, err := fmt.Fprintln(out, "No instructions installed.")
		return err
	}

	repos := instructionTree{}
	for key := range m.Instructions {
		parts := strings.SplitN(key, "/", 3)
		if len(parts) != 3 || !fs.ValidPath(key) || clean(key) != key || strings.ContainsAny(key, "\\:\n\r") {
			return fmt.Errorf("invalid instruction path in usemine.json: %q", key)
		}
		repo := parts[0] + "/" + parts[1]
		path := append([]string{repo}, strings.Split(parts[2], "/")...)
		tree := repos
		for _, name := range path[:len(path)-1] {
			child, exists := tree[name]
			if !exists {
				child = instructionTree{}
				tree[name] = child
			} else if child == nil {
				return fmt.Errorf("conflicting instruction paths in usemine.json: %q", key)
			}
			tree = child
		}
		leaf := path[len(path)-1]
		if tree[leaf] != nil {
			return fmt.Errorf("conflicting instruction paths in usemine.json: %q", key)
		}
		tree[leaf] = nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	var b strings.Builder
	for _, repo := range slices.Sorted(maps.Keys(repos)) {
		fmt.Fprintln(&b, repo)
		if err := repos[repo].render(&b, root, filepath.Join(".usemine", repo), "  "); err != nil {
			return err
		}
		b.WriteByte('\n')
	}
	instructions, repositories := "instructions", "repositories"
	if count == 1 {
		instructions = "instruction"
	}
	if len(repos) == 1 {
		repositories = "repository"
	}
	fmt.Fprintf(&b, "%d %s from %d %s\n", count, instructions, len(repos), repositories)
	_, err = io.WriteString(out, b.String())
	return err
}

func (tree instructionTree) render(b *strings.Builder, root *os.Root, dir, prefix string) error {
	for i, name := range slices.Sorted(maps.Keys(tree)) {
		branch, indent := "├── ", "│   "
		if i == len(tree)-1 {
			branch, indent = "└── ", "    "
		}
		path := filepath.Join(dir, name)
		b.WriteString(prefix + branch + name)
		if child := tree[name]; child != nil {
			b.WriteString("/\n")
			if err := child.render(b, root, path, prefix+indent); err != nil {
				return err
			}
			continue
		}
		info, err := root.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			b.WriteString(" (missing)")
		case err != nil:
			return err
		case !info.Mode().IsRegular():
			b.WriteString(" (missing)")
		}
		b.WriteByte('\n')
	}
	return nil
}
