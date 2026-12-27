package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var errProjectBusy = errors.New("another UseMine operation is using this project; try again when it finishes")

type projectState struct {
	unlock   func()
	dir      string
	root     *os.Root
	manifest manifest
}

func openProjectState(dir string) (*projectState, error) {
	unlock, err := tryProjectLock(dir)
	if err != nil {
		return nil, err
	}
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		unlock()
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		unlock()
		return nil, err
	}
	return &projectState{unlock: unlock, dir: dir, root: root, manifest: m}, nil
}

func (s *projectState) close() {
	s.root.Close()
	s.unlock()
}
func (s *projectState) save() error { return writeManifest(s.dir, s.manifest) }

// Open fresh state only after confirmation. Nested operations such as
// restore reuse the same state instead of starting a second change.
func withProjectChange(dir string, apply func(*projectState) error) error {
	state, err := openProjectState(dir)
	if err != nil {
		return err
	}
	defer state.close()
	return apply(state)
}

// Release local resources before rendering results or contacting GitHub.
func readInventory(dir string) (manifest, map[string]bool, error) {
	s, err := openProjectState(dir)
	if err != nil {
		return manifest{}, nil, err
	}
	defer s.close()
	missing, err := missingFiles(s.root, s.manifest)
	return s.manifest, missing, err
}

func missingFiles(root *os.Root, m manifest) (map[string]bool, error) {
	missing := make(map[string]bool, len(m.Instructions))
	for key := range m.Instructions {
		_, exists, err := localPath(root, key)
		if err != nil {
			return nil, err
		}
		missing[key] = !exists
	}
	return missing, nil
}

func splitKey(key string) (string, string) {
	parts := strings.SplitN(key, "/", 3)
	return parts[0] + "/" + parts[1], parts[2]
}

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

func encodeManifest(m manifest) ([]byte, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func writeManifest(dir string, m manifest) error {
	data, err := encodeManifest(m)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".usemine-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err = errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "usemine.json"))
}
