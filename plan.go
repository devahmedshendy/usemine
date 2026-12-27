package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/devahmedshendy/usemine/internal/journal"
)

type mutationKind uint8

const (
	createInstruction mutationKind = iota + 1
	replaceInstruction
	removeInstruction
)

type instructionMutation struct {
	kind mutationKind
	key  string
	text string
}

// planInstructions snapshots the on-disk state under the project lock.
// The caller supplies the final manifest, including manifest-only removals.
func planInstructions(root *os.Root, next manifest, requests []instructionMutation) ([]journal.Change, error) {
	var changes []journal.Change
	targets := map[string]bool{}
	for _, req := range requests {
		key := req.key
		if !validInstructionKey(key) || !utf8.ValidString(key) || !filepath.IsLocal(filepath.FromSlash(key)) || strings.EqualFold(strings.SplitN(key, "/", 2)[0], ".recovery") {
			return nil, fmt.Errorf("invalid instruction path %q", key)
		}
		if targets[key] {
			return nil, fmt.Errorf("duplicate target %q", key)
		}
		targets[key] = true
	}
	dirs := map[string]bool{}
	for _, req := range requests {
		for parent := path.Dir(req.key); parent != "."; parent = path.Dir(parent) {
			if targets[parent] {
				return nil, fmt.Errorf("file also required as directory: %s", parent)
			}
		}
		target := ".usemine/" + req.key
		before, err := snapshotFile(root, target, dirs, &changes)
		if err != nil {
			return nil, err
		}
		_, tracked := next.Instructions[req.key]
		c := journal.Change{Path: target, Before: before}
		switch req.kind {
		case createInstruction, replaceInstruction:
			if !tracked || (req.kind == createInstruction) != (before == nil) {
				return nil, fmt.Errorf("unexpected state for %s", target)
			}
			c.After = &journal.Image{Data: []byte(req.text), Mode: 0644}
		case removeInstruction:
			if tracked || before == nil {
				return nil, fmt.Errorf("unexpected removal target %s", target)
			}
		default:
			return nil, errors.New("unknown instruction change")
		}
		changes = append(changes, c)
	}
	before, err := snapshotFile(root, "usemine.json", dirs, &changes)
	if err != nil {
		return nil, err
	}
	data, err := encodeManifest(next)
	if err != nil {
		return nil, err
	}
	return append(changes, journal.Change{Path: "usemine.json", Before: before, After: &journal.Image{Data: data, Mode: 0600}}), nil
}

// Record missing parents once, in creation order, without following links.
func snapshotFile(root *os.Root, target string, dirs map[string]bool, changes *[]journal.Change) (*journal.Image, error) {
	current := ""
	for _, part := range strings.Split(target, "/") {
		current = path.Join(current, part)
		name := filepath.FromSlash(current)
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			if current == target {
				return nil, nil
			}
			if !dirs[current] {
				*changes = append(*changes, journal.Change{Path: current, CreateDir: true})
				dirs[current] = true
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if current != target && info.IsDir() {
			continue
		}
		if current != target || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unexpected file type at %s", current)
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, err
		}
		return &journal.Image{Data: data, Mode: info.Mode().Perm()}, nil
	}
	return nil, errors.New("empty target")
}
