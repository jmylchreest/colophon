package manual

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/jmylchreest/colophon/internal/core"
)

type candidate struct {
	Release
	commit *object.Commit
}

var stableTag = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// LoadGit reads committed manual sources from the nearest local repository.
// Call cleanup after rendering all references and assets from the snapshot Roots.
func LoadGit(root string, options core.DocumentationGit) ([]Release, func(), error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, nil, err
	}
	if !fi.IsDir() {
		return nil, nil, fmt.Errorf("manual source %q must be a directory", dir)
	}
	repo, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{DetectDotGit: true, EnableDotGitCommonDir: true})
	if err != nil {
		return nil, nil, fmt.Errorf("open local Git repository for %s: %w", dir, err)
	}
	shallow, err := repo.Storer.Shallow()
	if err != nil {
		return nil, nil, err
	}
	if len(shallow) > 0 {
		return nil, nil, fmt.Errorf("documentation history requires a full checkout with tags; this Git repository is shallow")
	}
	worktree, err := repo.Worktree()
	if err != nil {
		return nil, nil, err
	}
	relative, err := filepath.Rel(worktree.Filesystem.Root(), dir)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, nil, fmt.Errorf("manual directory %q is outside its Git worktree", dir)
	}
	knownTags := make(map[string]bool)
	refs, err := discover(repo, options, knownTags)
	if err != nil {
		return nil, nil, err
	}
	dirPath := filepath.ToSlash(relative)
	imports, err := loadImports(repo, options.ImportsFrom, dirPath, knownTags)
	if err != nil {
		return nil, nil, err
	}
	tmp, err := os.MkdirTemp("", "colophon-manual-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	releases, err := readSnapshots(repo, refs, dirPath, tmp, imports)
	if err == nil && options.Latest != "" {
		i := slices.IndexFunc(releases, func(r Release) bool { return r.Version == options.Latest })
		if i < 0 {
			err = fmt.Errorf("documentation.git.latest %q is not a published edition", options.Latest)
		} else {
			releases[i].Pinned = true
		}
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return releases, cleanup, nil
}

func discover(repo *git.Repository, options core.DocumentationGit, knownTags map[string]bool) ([]candidate, error) {
	rules, err := compileTagRules(options)
	if err != nil {
		return nil, fmt.Errorf("documentation.git: %w", err)
	}
	branches := options.Branches
	iter, err := repo.Tags()
	if err != nil {
		return nil, err
	}
	var tags []candidate
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := strings.TrimPrefix(ref.Name().String(), "refs/tags/")
		label, excluded, err := rules.match(name)
		if err != nil || label == "" {
			return err
		}
		knownTags[label] = true
		if excluded {
			return nil
		}
		c, err := readCandidate(repo, ref, label, "")
		if err != nil {
			return err
		}
		tags = append(tags, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(tags, rules.compare)
	seen := make(map[string]bool, len(branches)+len(tags))
	for _, tag := range tags {
		key := strings.ToLower(tag.Version)
		if seen[key] {
			return nil, fmt.Errorf("duplicate documentation version %q from %s", tag.Version, tag.Ref)
		}
		seen[key] = true
	}
	refs := make([]candidate, 0, len(branches)+len(tags))
	for _, branch := range branches {
		if !versionID.MatchString(branch.Name) {
			return nil, fmt.Errorf("invalid documentation branch name %q", branch.Name)
		}
		key := strings.ToLower(branch.Name)
		if seen[key] {
			return nil, fmt.Errorf("duplicate documentation version or branch name %q", branch.Name)
		}
		seen[key] = true
		ref, err := branchRef(repo, branch.Ref)
		if err != nil {
			return nil, err
		}
		c, err := readCandidate(repo, ref, branch.Name, branch.Ref)
		if err != nil {
			return nil, err
		}
		refs = append(refs, c)
	}
	if len(refs)+len(tags) == 0 {
		if rules.prefix != "" {
			return nil, fmt.Errorf("no stable %q-prefixed documentation tags or configured branches", rules.prefix)
		}
		return nil, fmt.Errorf("no matching documentation tags or configured branches")
	}
	return append(refs, tags...), nil
}

func branchRef(repo *git.Repository, short string) (*plumbing.Reference, error) {
	name := plumbing.NewBranchReferenceName(short)
	if err := name.Validate(); err != nil || strings.HasPrefix(short, "refs/") || short == "HEAD" {
		return nil, fmt.Errorf("invalid documentation branch ref %q, expected a short branch name", short)
	}
	ref, err := repo.Reference(name, false)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		ref, err = repo.Reference(plumbing.NewRemoteReferenceName("origin", short), false)
	}
	if err != nil {
		return nil, fmt.Errorf("documentation branch %q: %w", short, err)
	}
	return ref, nil
}

func readCandidate(repo *git.Repository, ref *plumbing.Reference, label, branch string) (candidate, error) {
	hash := ref.Hash()
	for {
		obj, err := repo.Object(plumbing.AnyObject, hash)
		if err != nil {
			return candidate{}, fmt.Errorf("read documentation ref %s: %w", ref.Name(), err)
		}
		switch o := obj.(type) {
		case *object.Tag:
			hash = o.Target
		case *object.Commit:
			return candidate{Release: Release{Version: label, Ref: ref.Name().String(), Commit: o.Hash.String(), Branch: branch}, commit: o}, nil
		default:
			return candidate{}, fmt.Errorf("documentation ref %s must point to a commit", ref.Name())
		}
	}
}

func readSnapshots(repo *git.Repository, refs []candidate, dir, temp string, imports *releaseImports) ([]Release, error) {
	type snapshot struct {
		root  string
		pages []Page
	}
	trees := make(map[plumbing.Hash]snapshot)
	files := make(map[plumbing.Hash]string)
	for i := range refs {
		ref := &refs[i]
		t, err := imports.sourceTree(repo, ref, dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ref.Ref, err)
		}
		if t == nil {
			if ref.Branch != "" {
				return nil, fmt.Errorf("manual directory %q is missing in configured branch %s", dir, ref.Ref)
			}
			continue
		}
		s, ok := trees[t.Hash]
		if !ok {
			s.root = filepath.Join(temp, t.Hash.String())
			if err = materializeTree(repo, t, s.root, files); err != nil {
				return nil, fmt.Errorf("%s: %w", ref.Ref, err)
			}
			resolved, err := load(s.root, []string{ref.Version}, true)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ref.Ref, err)
			}
			s.pages = resolved[0].Pages
			trees[t.Hash] = s
		}
		if ref.ImportedFrom != nil && len(s.pages) == 0 {
			return nil, fmt.Errorf("imported documentation for %s contains no publishable Markdown pages in %s", ref.Ref, ref.ImportedFrom.Directory)
		}
		ref.Root = s.root
		ref.Pages = slices.Clone(s.pages)
	}
	if err := deriveSince(repo, refs); err != nil {
		return nil, err
	}
	releases := make([]Release, 0, len(refs))
	for _, ref := range refs {
		if ref.Root != "" {
			releases = append(releases, ref.Release)
		}
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("manual directory %q is absent from all selected Git refs", dir)
	}
	return releases, nil
}

// A missing directory in an old tag is expected. Wrong types and missing Git
// objects are build errors, including a symlink where the manual should be.
func manualTree(repo *git.Repository, commit *object.Commit, dir string) (*object.Tree, error) {
	tree, err := commit.Tree()
	if err != nil {
		return nil, err
	}
	if dir == "." {
		return tree, nil
	}
	for part := range strings.SplitSeq(dir, "/") {
		entry, err := tree.FindEntry(part)
		if errors.Is(err, object.ErrEntryNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if entry.Mode != filemode.Dir {
			return nil, fmt.Errorf("expected directory for manual path %q at %q", dir, part)
		}
		tree, err = repo.TreeObject(entry.Hash)
		if err != nil {
			return nil, err
		}
	}
	return tree, nil
}
