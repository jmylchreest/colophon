package manual

import (
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

type history struct {
	repo          *git.Repository
	tags          map[plumbing.Hash]int
	parents       map[plumbing.Hash][]plumbing.Hash
	previousAlias map[int]int
}

// Derive the start of the current run of equal bodies from release snapshots
// on the commit graph. An earlier numeric tag on an unrelated release branch
// cannot establish when a page first shipped on this line of development.
func deriveSince(repo *git.Repository, refs []candidate) error {
	h := history{repo: repo, tags: make(map[plumbing.Hash]int), parents: make(map[plumbing.Hash][]plumbing.Hash), previousAlias: make(map[int]int)}
	for i, r := range refs {
		hash := r.commit.Hash
		h.parents[hash] = r.commit.ParentHashes
		if r.Branch == "" {
			// Imports can give two tags on one software commit different manuals.
			// Compare aliases in release order, and use the newest published alias
			// as the baseline for descendants or a branch at the same commit.
			if prev, found := h.tags[hash]; found && refs[prev].Root != "" {
				if r.Root == "" {
					continue
				}
				h.previousAlias[i] = prev
			}
			h.tags[hash] = i
		}
	}
	inherited := make([]map[string]Page, len(refs))
	var resolve func(int) error
	resolve = func(i int) error {
		if inherited[i] != nil {
			return nil
		}
		from, err := h.baseline(refs[i].commit.Hash, i, refs[i].Branch != "")
		if err != nil {
			return fmt.Errorf("resolve release ancestry for %s: %w", refs[i].Ref, err)
		}
		var previous map[string]Page
		if from >= 0 {
			if err = resolve(from); err != nil {
				return err
			}
			previous = inherited[from]
		}
		current := make(map[string]Page, len(refs[i].Pages))
		for n := range refs[i].Pages {
			p := &refs[i].Pages[n]
			p.Since = refs[i].Version
			if prev, ok := previous[p.Slug]; ok && prev.Hash == p.Hash {
				p.Since = prev.Since
			}
			current[p.Slug] = *p
		}
		inherited[i] = current
		return nil
	}
	for i := range refs {
		if err := resolve(i); err != nil {
			return err
		}
	}
	return nil
}

func (h *history) baseline(commit plumbing.Hash, index int, branch bool) (int, error) {
	if len(h.tags) == 0 {
		return -1, nil
	}
	if previous, ok := h.previousAlias[index]; ok {
		return previous, nil
	}
	if same, ok := h.tags[commit]; branch && ok {
		return same, nil
	}
	level := h.parents[commit]
	seen := map[plumbing.Hash]bool{commit: true}
	for len(level) > 0 {
		// When both parents of a merge are equally close releases, use the
		// higher stable version. Discovery orders stable tags numerically.
		match := -1
		for _, parent := range level {
			if i, ok := h.tags[parent]; ok && i > match {
				match = i
			}
		}
		if match >= 0 {
			return match, nil
		}
		var next []plumbing.Hash
		for _, parent := range level {
			if seen[parent] {
				continue
			}
			seen[parent] = true
			parents, ok := h.parents[parent]
			if !ok {
				c, err := h.repo.CommitObject(parent)
				if err != nil {
					return -1, err
				}
				parents = c.ParentHashes
				h.parents[parent] = parents
			}
			next = append(next, parents...)
		}
		level = next
	}
	return -1, nil
}
