package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type fileWrite struct{ key, text string }

// Record only successful mkdir calls. Existing directories belong to the project.
type createdDir struct {
	path string
	info os.FileInfo
}

func ensureParents(root *os.Root, dir string, created *[]createdDir) error {
	if dir == "." {
		return nil
	}
	path := ""
	for _, part := range strings.Split(dir, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, err := root.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			if err := root.Mkdir(path, 0755); err != nil {
				return err
			}
			info, err = root.Lstat(path)
			if err == nil && info.IsDir() {
				*created = append(*created, createdDir{path, info})
			}
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %s", path)
		}
	}
	return nil
}

// Only remove files created by this batch if writing or committing fails.
func createBatch(ctx context.Context, root *os.Root, base string, batch []fileWrite, commit func() error) ([]string, error) {
	var added []string
	var dirs []createdDir
	rollback := func(cause error) ([]string, error) {
		for _, key := range added {
			cause = errors.Join(cause, root.Remove(filepath.Join(base, filepath.FromSlash(key))))
		}
		// Children first. Remove never recursively deletes unrelated files.
		for i := len(dirs) - 1; i >= 0; i-- {
			d := dirs[i]
			info, err := root.Lstat(d.path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				cause = errors.Join(cause, err)
				continue
			}
			if info.IsDir() && os.SameFile(info, d.info) {
				cause = errors.Join(cause, root.Remove(d.path))
			}
		}
		return nil, cause
	}
	for _, entry := range batch {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		path := filepath.Join(base, filepath.FromSlash(entry.key))
		if err := ensureParents(root, filepath.Dir(path), &dirs); err != nil {
			return rollback(err)
		}
		dst, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return rollback(fmt.Errorf("cannot create %s: %w", entry.key, err))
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
	if err := commit(); err != nil {
		return rollback(err)
	}
	return added, nil
}

func replaceFile(dir string, root *os.Root, path, text string, commit func() error) error {
	return removeBatch(dir, root, []string{path}, func() error {
		_, err := createBatch(context.Background(), root, "", []fileWrite{{path, text}}, commit)
		return err
	})
}

// Stage originals until the replacement or removal is committed.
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
