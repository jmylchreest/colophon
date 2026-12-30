package build

import (
	"fmt"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/manual"
)

// The edition path is relative to the publication root, including for routed deployments.
type editionInfo struct {
	Version        string               `json:"version"`
	Kind           string               `json:"kind"`
	Path           string               `json:"path"`
	Ref            string               `json:"ref,omitempty"`
	Commit         string               `json:"commit,omitempty"`
	ImportedFrom   *manual.ImportSource `json:"imported_from,omitempty"`
	SearchManifest string               `json:"search_manifest,omitempty"`
}

func (r manualRelease) info() editionInfo {
	kind := "release"
	if r.branch != "" {
		kind = "branch"
	}
	return editionInfo{Version: r.version, Kind: kind, Path: r.route(""), Ref: r.ref, Commit: r.commit, ImportedFrom: r.importedFrom}
}

type planPage struct {
	Slug     string `json:"slug"`
	Since    string `json:"since,omitempty"`
	BodyHash string `json:"body_sha256"`
}

type plannedEdition struct {
	editionInfo
	Pages []planPage `json:"pages"`
}

type DocumentationPlan struct {
	Default  string           `json:"default"`
	Editions []plannedEdition `json:"editions"`
}

func edition(r manual.Release) manualRelease {
	return manualRelease{pinned: r.Pinned, version: r.Version, branch: r.Branch, ref: r.Ref, commit: r.Commit, importedFrom: r.ImportedFrom}
}

// PlanDocumentation resolves the same committed pages as a build without writing site output.
func PlanDocumentation(cfg *config.Config) (DocumentationPlan, error) {
	if len(cfg.Sites) == 0 || cfg.Sites[0].Documentation == nil {
		return DocumentationPlan{}, fmt.Errorf("configure documentation on the site before running docs plan")
	}
	releases, cleanup, err := manualSources(cfg, cfg.Sites[0], "")
	if err != nil {
		return DocumentationPlan{}, err
	}
	defer cleanup()
	var collection manualCollection
	var plan DocumentationPlan
	for _, r := range releases {
		ed := edition(r)
		item := plannedEdition{editionInfo: ed.info(), Pages: make([]planPage, 0, len(r.Pages))}
		for _, p := range r.Pages {
			item.Pages = append(item.Pages, planPage{Slug: p.Slug, Since: p.Since, BodyHash: p.Hash})
		}
		plan.Editions = append(plan.Editions, item)
		collection.releases = append(collection.releases, ed)
	}
	plan.Default = collection.latest().version
	return plan, nil
}
