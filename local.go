package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Never follow a link in a tracked path, including the .usemine directory.
func localPath(root *os.Root, key string) (string, bool, error) {
	if !validInstructionKey(key) {
		return "", false, fmt.Errorf("invalid instruction path %q", key)
	}
	parts := strings.Split(".usemine/"+key, "/")
	path := ""
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := root.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if i == len(parts)-1 && info.Mode().IsRegular() {
			return path, true, nil
		}
		if !info.IsDir() || i == len(parts)-1 {
			return "", false, fmt.Errorf("unexpected file type at %s", path)
		}
	}
	return "", false, nil
}

func readCurrent(root *os.Root, key string) (string, string, error) {
	path, exists, err := localPath(root, key)
	if err != nil {
		return "", "", err
	}
	if !exists {
		return "", "", errors.New("File missing. Run outdated again.")
	}
	f, err := root.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if len(data) > 1<<20 {
		return "", "", errors.New("Local file exceeds 1 MiB.")
	}
	return path, string(data), err
}

func previewCurrent(root *os.Root, key string) (string, string, error) {
	unlock, err := tryProjectLock(root.Name())
	if err != nil {
		return "", "", err
	}
	defer unlock()
	return readCurrent(root, key)
}

func validInstructionKey(key string) bool {
	return fs.ValidPath(key) && strings.Count(key, "/") >= 2 && clean(key) == key &&
		!strings.ContainsAny(key, "\\:\n\r") && !strings.Contains(strings.ToLower("/"+key+"/"), "/.git/")
}
