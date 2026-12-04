package manual

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Each distinct documentation tree gets one private directory. Reused blobs
// share an inode where the temporary filesystem supports hard links. No file
// or link from the checkout participates in rendering a committed snapshot.
func materializeTree(repo *git.Repository, tree *object.Tree, dest string, blobs map[plumbing.Hash]string) error {
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	for _, e := range tree.Entries {
		if !fs.ValidPath(e.Name) || e.Name == "." || !filepath.IsLocal(e.Name) || strings.ContainsAny(e.Name, "/\\:\x00") {
			return fmt.Errorf("invalid Git tree entry %q", e.Name)
		}
		if strings.HasPrefix(e.Name, ".") {
			continue
		}
		name := filepath.Join(dest, e.Name)
		switch e.Mode {
		case filemode.Dir:
			child, err := repo.TreeObject(e.Hash)
			if err != nil {
				return err
			}
			if err = materializeTree(repo, child, name, blobs); err != nil {
				return err
			}
		case filemode.Regular, filemode.Executable, filemode.Deprecated:
			if original := blobs[e.Hash]; original != "" {
				if err := os.Link(original, name); err == nil {
					continue
				}
			}
			if err := writeBlob(repo, e.Hash, name); err != nil {
				return err
			}
			blobs[e.Hash] = name
		default:
			return fmt.Errorf("manual snapshot requires regular files and directories, found Git mode %s at %q", e.Mode, e.Name)
		}
	}
	return nil
}

func writeBlob(repo *git.Repository, hash plumbing.Hash, name string) error {
	blob, err := repo.BlobObject(hash)
	if err != nil {
		return err
	}
	in, err := blob.Reader()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
