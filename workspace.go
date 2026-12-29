package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const recoveryStorage = ".usemine/.recovery"

// The caller holds the project lock. Bootstrap before planning so these
// directories never become rollback targets inside their own journal.
func prepareWorkspace(root *os.Root) error {
	for _, dir := range []string{".usemine", filepath.FromSlash(recoveryStorage)} {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			if err := root.Mkdir(dir, 0700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %s", dir)
		}
	}
	return nil
}
