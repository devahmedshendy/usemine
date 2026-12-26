package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Never follow a link in a tracked path, including the .usemine directory.
func localPath(root *os.Root, key string) (string, bool, error) {
	if !fs.ValidPath(key) || strings.Count(key, "/") < 2 || clean(key) != key ||
		strings.ContainsAny(key, "\\:\n\r") || strings.Contains(strings.ToLower("/"+key+"/"), "/.git/") {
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
