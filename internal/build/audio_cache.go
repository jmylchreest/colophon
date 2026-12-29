package build

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A sidecar identifies the renderer and whether the Ogg came directly from
// the provider. Never truncate a working recording while writing its replacement.
type audioCachePair struct {
	name       string
	data, meta []byte
}

// A delivery and its new master must both succeed or both be restored.
func replaceAudioCache(output audioCachePair, masters ...audioCachePair) (err error) {
	dst := output.name
	// Stage on the same filesystem. An exclusive directory keeps two refreshes
	// of the same clip from interleaving their renames.
	dir := filepath.Join(filepath.Dir(dst), "."+strings.TrimSuffix(filepath.Base(dst), filepath.Ext(dst))+".refresh")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	type move struct{ from, to string }
	var moves []move
	rename := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		moves = append(moves, move{from, to})
		return nil
	}
	defer func() {
		if err != nil {
			for _, m := range slices.Backward(moves) {
				if undo := os.Rename(m.to, m.from); undo != nil {
					// Leave the backups in place if the filesystem also fails
					// during recovery.
					err = errors.Join(err, fmt.Errorf("restore audio cache from %s: %w", dir, undo))
					return
				}
			}
		}
		err = errors.Join(err, os.RemoveAll(dir))
	}()

	for _, pair := range append(masters, output) {
		next := filepath.Join(dir, "next-"+filepath.Base(pair.name))
		if err := writeNewCachePair(next, pair.data, pair.meta); err != nil {
			return err
		}
		// Take the old audio out of circulation before changing its metadata,
		// and make the new audio visible only after its sidecar is in place.
		for _, suffix := range []string{"", ".json"} {
			current := pair.name + suffix
			info, err := os.Lstat(current)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Mode().Perm()&0o222 == 0 {
				return fmt.Errorf("cannot replace read-only or non-regular audio cache file %s", current)
			}
			// A rename only checks directory permissions. Respect the file's
			// own access policy too, without truncating it.
			f, err := os.OpenFile(current, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			if err := os.Chmod(next+suffix, info.Mode().Perm()); err != nil {
				return err
			}
			if err := rename(current, filepath.Join(dir, "previous-"+filepath.Base(pair.name)+suffix)); err != nil {
				return err
			}
		}

		if err := rename(next+".json", pair.name+".json"); err != nil {
			return err
		}
		if err := rename(next, pair.name); err != nil {
			return err
		}
	}
	return nil
}

// Create the metadata first so the build cannot adopt an incomplete pair.
// Exclusive creation also protects files created after the dry-run checks.
func writeNewCachePair(dst string, audio, metadata []byte) error {
	if err := writeNewCacheFile(dst+".json", metadata); err != nil {
		return err
	}
	if err := writeNewCacheFile(dst, audio); err != nil {
		return errors.Join(err, os.Remove(dst+".json"))
	}
	return nil
}

func writeNewCacheFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
