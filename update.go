package main

import (
	"context"
	"errors"
	"os"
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
	// Keep the old file until the new content and manifest have both been written.
	return removeBatch(s.dir, s.root, []string{path}, func() error {
		dst, err := s.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, writeErr := dst.WriteString(text)
		err = errors.Join(writeErr, dst.Close())
		if err == nil {
			s.manifest.Instructions[f.Name] = revision{SHA: f.SHA}
			err = s.save()
		}
		if err != nil {
			return errors.Join(err, s.root.Remove(path))
		}
		return nil
	})
}
