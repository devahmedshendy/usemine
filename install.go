package main

import (
	"context"
	"fmt"
	"io/fs"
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
	batch := make([]fileWrite, 0, len(needed))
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
		batch = append(batch, fileWrite{key, text})
		s.manifest.Instructions[key] = revision{f.SHA}
	}
	if len(batch) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.show("Installing instructions…", 0, 0, "")
	return createBatch(ctx, s.root, ".usemine", batch, s.save)
}
