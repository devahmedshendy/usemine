package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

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

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	labels := map[string]string{}
	for key := range m.Instructions {
		_, exists, err := localPath(root, key)
		if err != nil {
			return err
		}
		labels[key] = "Installed"
		if !exists {
			labels[key] = "Missing"
		}
	}
	var b strings.Builder
	titles := repositoryHeadings(slices.Collect(maps.Keys(labels)))
	titles.render(&b, labels, nil)
	total := len(titles)
	instructions, repositories := "instructions", "repositories"
	if count == 1 {
		instructions = "instruction"
	}
	if total == 1 {
		repositories = "repository"
	}
	fmt.Fprintf(&b, "%d %s from %d %s\n", count, instructions, total, repositories)
	_, err = io.WriteString(out, b.String())
	return err
}
