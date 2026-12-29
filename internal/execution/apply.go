// Package execution applies caller-authorized changes under an existing project lock.
package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/devahmedshendy/usemine/internal/journal"
)

// Apply requires a dedicated, already initialized storage directory inside root.
// After a failure, consult the journal before attempting another operation.
func Apply(ctx context.Context, root *os.Root, storage string, plan []journal.Change) error {
	return apply(ctx, root, storage, plan, publishWithoutReplacing, nil)
}

func apply(ctx context.Context, root *os.Root, storage string, plan []journal.Change, publish publishNew, afterWrite func(int)) error {
	if err := journal.Validate(plan); err != nil {
		return err
	}
	if !fs.ValidPath(storage) || storage == "." || strings.ContainsAny(storage, "\\:") {
		return errors.New("invalid storage path")
	}
	if err := checkDirs(root, storage, nil); err != nil {
		return err
	}
	store, err := root.OpenRoot(filepath.FromSlash(storage))
	if err != nil {
		return err
	}
	defer store.Close()
	dirs := map[string]bool{}
	needsPublish := false
	for _, c := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := strings.ToLower(c.Path)
		reserved := strings.ToLower(storage)
		if target == reserved || strings.HasPrefix(target, reserved+"/") || strings.HasPrefix(reserved, target+"/") {
			return fmt.Errorf("target overlaps recovery storage: %s", c.Path)
		}
		if err := checkDirs(root, path.Dir(c.Path), dirs); err != nil {
			return err
		}
		if err := checkBefore(root, c); err != nil {
			return err
		}
		if c.CreateDir {
			dirs[c.Path] = true
		} else if c.Before == nil || c.After == nil {
			// Removing a file also needs safe publication during rollback.
			needsPublish = true
		}
	}
	if needsPublish {
		if err := checkPublishing(store, publish); err != nil {
			return err
		}
	}
	if err := journal.Prepare(store, plan); err != nil {
		return err
	}
	for i, c := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.After != nil {
			if err := stage(store, i, c.After); err != nil {
				return err
			}
		}
	}
	for i, c := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := checkDirs(root, path.Dir(c.Path), nil); err != nil {
			return err
		}
		if err := checkBefore(root, c); err != nil {
			return err
		}
		name := filepath.FromSlash(c.Path)
		staged := filepath.Join(filepath.FromSlash(storage), stageName(i))
		switch {
		case c.CreateDir:
			err = root.Mkdir(name, 0755)
		case c.After == nil:
			err = root.Remove(name)
		case c.Before == nil:
			// Publish without overwriting a file created since the preflight check.
			err = publish(root, staged, name)
			if err == nil {
				err = store.Remove(stageName(i))
			}
		default:
			err = root.Rename(staged, name)
		}
		if err != nil {
			return fmt.Errorf("apply %s: %w", c.Path, err)
		}
		if afterWrite != nil {
			afterWrite(i)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := journal.Commit(store); err != nil {
		return fmt.Errorf("check journal before recovery: %w", err)
	}
	if err := journal.Clear(store, journal.Committed); err != nil {
		return fmt.Errorf("changes committed; cleanup required: %w", err)
	}
	return nil
}

func checkDirs(root *os.Root, dir string, planned map[string]bool) error {
	if dir == "." {
		return nil
	}
	current := ""
	for _, part := range strings.Split(dir, "/") {
		current = path.Join(current, part)
		if planned[current] {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(current))
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected directory at %s", current)
		}
	}
	return nil
}

func checkBefore(root *os.Root, c journal.Change) error {
	name := filepath.FromSlash(c.Path)
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && c.Before == nil {
		return nil
	}
	if err != nil {
		return err
	}
	mismatch := fmt.Errorf("target changed since planning: %s", c.Path)
	if c.Before == nil || !info.Mode().IsRegular() || info.Mode().Perm() != c.Before.Mode || info.Size() != int64(len(c.Before.Data)) {
		return mismatch
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, c.Before.Data) {
		return mismatch
	}
	return nil
}

func stageName(index int) string { return fmt.Sprintf("stage-%d", index) }

func stage(store *os.Root, index int, image *journal.Image) error {
	f, err := store.OpenFile(stageName(index), os.O_WRONLY|os.O_CREATE|os.O_EXCL, image.Mode)
	if err != nil {
		return err
	}
	_, err = f.Write(image.Data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
