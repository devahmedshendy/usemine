package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type revision struct {
	SHA string `json:"sha"`
}

// Keys are the exact GitHub owner/repository/path, including the extension.
type manifest struct {
	Instructions map[string]revision `json:"instructions"`
}

var blobID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func readManifest(path string) (manifest, error) {
	m := manifest{Instructions: make(map[string]revision)}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if !info.Mode().IsRegular() {
		return m, errors.New("expected a regular usemine.json file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	var existing manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !json.Valid(data) || decoder.Decode(&existing) != nil || existing.Instructions == nil {
		return m, errors.New("invalid usemine.json; existing files left unchanged")
	}
	for key, rev := range existing.Instructions {
		if !blobID.MatchString(rev.SHA) {
			return m, fmt.Errorf("invalid SHA in usemine.json for %q", key)
		}
	}
	return existing, nil
}

func writeManifest(dir string, m manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".usemine-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	if err = errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "usemine.json"))
}

func install(dir, repo string, files []file, fetch func(file) (string, error)) ([]string, error) {
	return installWithProgress(context.Background(), dir, repo, files, fetch, nil)
}

func installWithProgress(ctx context.Context, dir, repo string, files []file, fetch func(file) (string, error), p *progress) ([]string, error) {
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		return nil, err
	}
	project, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	// Fetch all missing content before making any project changes.
	type item struct{ key, text string }
	var needed []file
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		key := repo + "/" + f.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		if !fs.ValidPath(key) || !fs.ValidPath(f.Name) || strings.ContainsAny(key, "\\:\n\r") || clean(key) != key || strings.Contains(strings.ToLower(key), "/.git/") {
			return nil, fmt.Errorf("invalid instruction path %q", key)
		}
		if _, ok := m.Instructions[key]; ok {
			_, exists, err := localPath(project, key)
			if err != nil {
				return nil, err
			}
			if exists {
				continue
			}
			// Restore the recorded revision, not a newer upstream version.
			f.SHA = m.Instructions[key].SHA
			f.Size = 0
		}
		needed = append(needed, f)
	}
	batch := make([]item, 0, len(needed))
	for i, f := range needed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := repo + "/" + f.Name
		p.show("Preparing instructions", i+1, len(needed), instructionName(f.Name))
		text, err := fetch(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		batch = append(batch, item{key, text})
		m.Instructions[key] = revision{f.SHA}
	}
	if len(batch) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.show("Installing instructions…", 0, 0, "")
	base := filepath.Join(dir, ".usemine")
	if err := os.Mkdir(base, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return nil, errors.New(".usemine must be a directory, not a symlink")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var added []string
	rollback := func(cause error) ([]string, error) {
		for _, key := range added {
			cause = errors.Join(cause, root.Remove(filepath.FromSlash(key)))
		}
		return nil, cause
	}
	for _, entry := range batch {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		path := filepath.FromSlash(entry.key)
		if err := root.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return rollback(err)
		}
		dst, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return rollback(fmt.Errorf("cannot install %s: %w", entry.key, err))
		}
		added = append(added, entry.key)
		_, err = dst.WriteString(entry.text)
		if err = errors.Join(err, dst.Close()); err != nil {
			return rollback(err)
		}
	}
	if err := ctx.Err(); err != nil {
		return rollback(err)
	}
	if err := writeManifest(dir, m); err != nil {
		return rollback(err)
	}
	return added, nil
}
