package execution

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

// Publishing a new target must never replace an existing file.
type publishNew func(root *os.Root, source, target string) error

func publishWithoutReplacing(root *os.Root, source, target string) error {
	return root.Link(source, target)
}

// Probe in private storage, never in the user's target directories.
// A particular target can still fail, e.g. if it is on a separate mount.
func checkPublishing(store *os.Root, publish publishNew) (err error) {
	source := "probe-" + rand.Text()
	target := source + "-link"
	f, err := store.OpenFile(source, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Remove(source)) }()
	if err = f.Close(); err != nil {
		return err
	}
	if err = publish(store, source, target); err != nil {
		return fmt.Errorf("cannot safely publish new files on this filesystem: %w", err)
	}
	return store.Remove(target)
}
