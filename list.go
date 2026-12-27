package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

func listInstructions(dir string, out io.Writer) error {
	m, missing, err := readInventory(dir)
	if err != nil {
		return err
	}
	count := len(m.Instructions)
	if count == 0 {
		_, err := fmt.Fprintln(out, "No instructions installed.")
		return err
	}

	labels := map[string]string{}
	for key := range m.Instructions {
		labels[key] = "Installed"
		if missing[key] {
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
