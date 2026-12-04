package manual

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const importDirectory = ".releases"

// ImportSource identifies the separately committed manual for a software tag.
type ImportSource struct {
	Ref       string `json:"ref"`
	Commit    string `json:"commit"`
	Directory string `json:"directory"`
}

type releaseImports struct {
	source ImportSource
	trees  map[string]plumbing.Hash
}

func loadImports(repo *git.Repository, branch, dir string, refs []candidate) (*releaseImports, error) {
	if branch == "" {
		return nil, nil
	}
	ref, err := branchRef(repo, branch)
	if err != nil {
		return nil, err
	}
	c, err := repo.CommitObject(ref.Hash())
	if err != nil {
		return nil, err
	}
	location := path.Join(dir, importDirectory)
	archive, err := manualTree(repo, c, location)
	if err != nil {
		return nil, err
	}
	if archive == nil {
		return nil, fmt.Errorf("documentation.git.imports_from: commit %s on %s has no %s directory", c.Hash, ref.Name(), location)
	}
	tags := make(map[string]bool)
	for _, r := range refs {
		if r.Branch == "" {
			tags[r.Version] = true
		}
	}
	out := &releaseImports{source: ImportSource{Ref: ref.Name().String(), Commit: c.Hash.String(), Directory: location}, trees: make(map[string]plumbing.Hash)}
	for _, e := range archive.Entries {
		if strings.HasPrefix(e.Name, ".") {
			continue
		}
		if e.Mode != filemode.Dir || !tags[e.Name] {
			return nil, fmt.Errorf("%s/%s must be a directory named for an existing stable release (without its tag prefix)", location, e.Name)
		}
		out.trees[e.Name] = e.Hash
	}
	return out, nil
}

func (imports *releaseImports) sourceTree(repo *git.Repository, r *candidate, dir string) (*object.Tree, error) {
	if imports == nil || r.Branch != "" {
		return manualTree(repo, r.commit, dir)
	}
	if hash, ok := imports.trees[r.Version]; ok {
		source := imports.source
		source.Directory = path.Join(source.Directory, r.Version)
		r.ImportedFrom = &source
		return repo.TreeObject(hash)
	}
	tree, err := manualTree(repo, r.commit, dir)
	if tree == nil || err != nil {
		return tree, err
	}
	// The archive directory marks the migration in a tag. An older tag can already
	// contain a full Docusaurus project at the same path as the new manual.
	marker, err := tree.FindEntry(importDirectory)
	if errors.Is(err, object.ErrEntryNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if marker.Mode != filemode.Dir {
		return nil, fmt.Errorf("%s must be a directory", path.Join(dir, importDirectory))
	}
	return tree, nil
}
