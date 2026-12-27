// Package journal stores one filesystem change plan. The caller supplies an
// exclusively locked storage directory and authorizes the targets separately.
// No function here executes changes or accesses paths named in a plan.
package journal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type Phase string

const (
	Empty     Phase = ""
	Pending   Phase = "pending.json"
	Committed Phase = "committed.json"
)

// A nil image means absent. A non-nil image can represent an empty file.
type Image struct {
	Data []byte      `json:"data"`
	Mode fs.FileMode `json:"mode"`
}

type Change struct {
	Path      string `json:"path"`
	Before    *Image `json:"before,omitempty"`
	After     *Image `json:"after,omitempty"`
	CreateDir bool   `json:"createDir,omitempty"`
}

type record struct {
	Version int      `json:"version"`
	Changes []Change `json:"changes"`
}

func validate(changes []Change) error {
	if len(changes) == 0 {
		return errors.New("empty journal")
	}
	seen := map[string]bool{}
	for _, c := range changes {
		path := c.Path
		if !utf8.ValidString(path) || !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:\x00\r\n") || !filepath.IsLocal(filepath.FromSlash(path)) || seen[path] {
			return fmt.Errorf("invalid or duplicate journal path %q", path)
		}
		seen[path] = true
		if c.CreateDir != (c.Before == nil && c.After == nil) {
			return fmt.Errorf("invalid journal change for %q", path)
		}
		for _, img := range []*Image{c.Before, c.After} {
			if img != nil && img.Mode != img.Mode.Perm() {
				return fmt.Errorf("invalid permissions for %q", path)
			}
		}
	}
	return nil
}

// Read never treats a damaged or ambiguous journal as an empty one.
func Read(root *os.Root) (Phase, []Change, error) {
	phase := Empty
	for _, name := range []Phase{Pending, Committed} {
		info, err := root.Lstat(string(name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Empty, nil, err
		}
		if !info.Mode().IsRegular() || phase != Empty {
			return Empty, nil, errors.New("invalid journal state")
		}
		phase = name
	}
	if phase == Empty {
		return Empty, nil, nil
	}
	data, err := root.ReadFile(string(phase))
	if err != nil {
		return Empty, nil, err
	}
	var r record
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !utf8.Valid(data) || !json.Valid(data) || dec.Decode(&r) != nil || r.Version != 1 {
		return Empty, nil, errors.New("invalid or unsupported journal")
	}
	if err := validate(r.Changes); err != nil {
		return Empty, nil, err
	}
	return phase, r.Changes, nil
}

// Prepare publishes the complete plan before the caller may touch any target.
// A leftover draft can only predate publication.
func Prepare(root *os.Root, changes []Change) error {
	if err := validate(changes); err != nil {
		return err
	}
	phase, _, err := Read(root)
	if err != nil {
		return err
	}
	if phase != Empty {
		return errors.New("unfinished journal")
	}
	data, err := json.Marshal(record{1, changes})
	if err != nil {
		return err
	}
	const draft = "preparing.tmp"
	if info, err := root.Lstat(draft); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("invalid journal draft")
		}
		if err := root.Remove(draft); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(draft, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Rename(draft, string(Pending))
}

// Commit retains the original images until cleanup finishes.
func Commit(root *os.Root) error {
	phase, _, err := Read(root)
	if err != nil {
		return err
	}
	if phase != Pending {
		return errors.New("expected a pending journal")
	}
	return root.Rename(string(Pending), string(Committed))
}

// Clear is called only after successful rollback or committed cleanup.
func Clear(root *os.Root, expected Phase) error {
	phase, _, err := Read(root)
	if err != nil {
		return err
	}
	if phase == Empty {
		return nil
	}
	if phase != expected {
		return errors.New("journal phase changed")
	}
	return root.Remove(string(phase))
}
