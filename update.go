package main

import (
	"context"
	"errors"
)

var errStaleInspection = errors.New("installation changed since inspection")

func (s *projectState) restore(f file, recorded revision, text string) error {
	if s.manifest.Instructions[f.Name] != recorded {
		return errStaleInspection
	}
	_, exists, err := localPath(s.root, f.Name)
	if err != nil {
		return err
	}
	if exists {
		return errStaleInspection
	}
	repo, name := splitKey(f.Name)
	_, err = s.install(context.Background(), repo, []file{{Name: name, SHA: f.SHA}}, func(request file) (string, error) {
		if request.SHA != f.SHA {
			return "", errStaleInspection
		}
		return text, nil
	}, nil)
	return err
}

func (s *projectState) update(f file, recorded revision, original, text string) error {
	if s.manifest.Instructions[f.Name] != recorded {
		return errStaleInspection
	}
	path, current, err := readCurrent(s.root, f.Name)
	if err != nil {
		return err
	}
	if current != original {
		return errStaleInspection
	}
	s.manifest.Instructions[f.Name] = revision{SHA: f.SHA}
	return replaceFile(s.dir, s.root, path, text, s.save)
}
