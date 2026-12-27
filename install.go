package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func install(dir, repo string, files []file, fetch func(file) (string, error)) ([]string, error) {
	return installWithProgress(context.Background(), dir, repo, files, fetch, nil)
}

func installWithProgress(ctx context.Context, dir, repo string, files []file, fetch func(file) (string, error), p *progress) ([]string, error) {
	var added []string
	err := withProjectChange(dir, func(state *projectState) error {
		var err error
		added, err = state.install(ctx, repo, files, fetch, p)
		return err
	})
	return added, err
}

func (s *projectState) install(ctx context.Context, repo string, files []file, fetch func(file) (string, error), p *progress) ([]string, error) {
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
		if _, ok := s.manifest.Instructions[key]; ok {
			_, exists, err := localPath(s.root, key)
			if err != nil {
				return nil, err
			}
			if exists {
				continue
			}
			// Restore the recorded revision, not a newer upstream version.
			f.SHA = s.manifest.Instructions[key].SHA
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
		s.manifest.Instructions[key] = revision{f.SHA}
	}
	if len(batch) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.show("Installing instructions…", 0, 0, "")
	base := filepath.Join(s.dir, ".usemine")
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
	if err := s.save(); err != nil {
		return rollback(err)
	}
	return added, nil
}
