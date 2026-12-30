package core

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
)

type SearchStorage struct {
	Format      string         `yaml:"format,omitempty"`
	InlineBytes int64          `yaml:"inline_bytes,omitempty"`
	Passages    *bool          `yaml:"passages,omitempty"`
	Unknown     map[string]any `yaml:",remain" json:"-"`
}

type SearchSnippets struct {
	Strategy string         `yaml:"strategy,omitempty"`
	Unknown  map[string]any `yaml:",remain" json:"-"`
}

type SearchRanking struct {
	Profile string         `yaml:"profile,omitempty"`
	Pages   SearchScope    `yaml:"pages,omitempty"`
	Manual  SearchScope    `yaml:"manual,omitempty"`
	Unknown map[string]any `yaml:",remain" json:"-"`
}

type SearchScope struct {
	Engine        string             `yaml:"engine,omitempty"`
	Weights       map[string]float64 `yaml:"weights,omitempty"`
	Engines       []SearchEngine     `yaml:"engines,omitempty"`
	K1            *float64           `yaml:"k1,omitempty"`
	B             *float64           `yaml:"b,omitempty"`
	Fusion        string             `yaml:"fusion,omitempty"`
	FusionWeights []float64          `yaml:"fusion_weights,omitempty"`
	Unknown       map[string]any     `yaml:",remain" json:"-"`
}

type SearchEngine struct {
	Engine  string             `yaml:"engine,omitempty"`
	Weights map[string]float64 `yaml:"weights,omitempty"`
	Unknown map[string]any     `yaml:",remain" json:"-"`
}

func (s SearchConfig) ValidateTuning() error {
	for _, unknown := range []map[string]any{s.Unknown, s.Storage.Unknown, s.Snippets.Unknown, s.Ranking.Unknown} {
		if len(unknown) > 0 {
			return fmt.Errorf("unknown settings %v", slices.Sorted(maps.Keys(unknown)))
		}
	}
	if s.Storage.InlineBytes < 0 || s.Storage.InlineBytes > math.MaxUint32 {
		return fmt.Errorf("storage.inline_bytes must be between 0 and 4294967295")
	}
	switch s.Storage.Format {
	case "", "compact":
	case "paged":
		if s.Storage.InlineBytes != 0 {
			return fmt.Errorf("storage.inline_bytes requires compact storage")
		}
	default:
		return fmt.Errorf("unknown storage.format %q", s.Storage.Format)
	}
	switch s.Snippets.Strategy {
	case "", "density", "coverage", "first":
	default:
		return fmt.Errorf("unknown snippets.strategy %q", s.Snippets.Strategy)
	}
	if _, err := s.Ranking.Resolve(false); err != nil {
		return fmt.Errorf("ranking.pages: %w", err)
	}
	if _, err := s.Ranking.Resolve(true); err != nil {
		return fmt.Errorf("ranking.manual: %w", err)
	}
	return nil
}

type SearchPlan struct {
	Engines       []SearchEngine
	K1, B         float64
	Fusion        string
	FusionWeights []float64
}

func positive(n float64) bool { return n > 0 && !math.IsInf(n, 0) }

// Resolve applies the scope overrides to a fresh plan. Mixed snapshots use
// manual projections so page titles and section headings can rank separately.
func (r SearchRanking) Resolve(manual bool) (SearchPlan, error) {
	scope := r.Pages
	p := SearchPlan{K1: 2.4, B: 0.75}
	profile := cmp.Or(r.Profile, "auto")
	if manual {
		scope = r.Manual
		p.K1, p.B = 0.4, 0.25
		if profile == "auto" {
			profile = "rrf"
		}
	}
	switch profile {
	case "auto":
		p.Engines = []SearchEngine{{Engine: "bm25f"}}
	case "bm25", "bm25f", "fields":
		p.Engines = []SearchEngine{{Engine: profile}}
	case "rrf":
		if manual {
			p.Engines = []SearchEngine{{Engine: "fields"}, {Engine: "fields"}}
		} else {
			// Best page fusion in benchmarks/indicis/relevance/v0.3.2-fields.tsv.
			p.K1 = 4
			p.Engines = []SearchEngine{{Engine: "bm25f", Weights: map[string]float64{"title": 8}}, {Engine: "bm25"}}
		}
	default:
		return p, fmt.Errorf("unknown profile %q", profile)
	}
	if len(scope.Unknown) > 0 {
		return p, fmt.Errorf("unknown settings %v", slices.Sorted(maps.Keys(scope.Unknown)))
	}
	if scope.K1 != nil {
		p.K1 = *scope.K1
	}
	if scope.B != nil {
		p.B = *scope.B
	}
	if !positive(p.K1) || !(p.B >= 0 && p.B <= 1) {
		return p, fmt.Errorf("k1 must be positive and b must be in [0,1]")
	}
	if scope.Engines != nil {
		if scope.Engine != "" || len(scope.Weights) > 0 || len(scope.Engines) < 2 {
			return p, fmt.Errorf("engines requires at least two entries and cannot accompany engine or weights")
		}
		p.Engines = slices.Clone(scope.Engines)
	} else if scope.Engine != "" {
		p.Engines = []SearchEngine{{Engine: scope.Engine}}
	}
	for i, e := range p.Engines {
		if scope.Weights != nil {
			e.Weights = scope.Weights
		}
		resolved, err := e.resolve(manual, i)
		if err != nil {
			return p, err
		}
		p.Engines[i] = resolved
	}
	return p.withFusion(scope)
}

func (e SearchEngine) resolve(manual bool, i int) (SearchEngine, error) {
	if len(e.Unknown) > 0 {
		return e, fmt.Errorf("engine %d has unknown settings %v", i+1, slices.Sorted(maps.Keys(e.Unknown)))
	}
	e.Engine = cmp.Or(e.Engine, "fields")

	switch e.Engine {
	case "bm25":
		if len(e.Weights) > 0 {
			return e, fmt.Errorf("bm25 does not accept field weights")
		}
	case "bm25f", "fields":
		weights := map[string]float64{"title": 4, "body": 1}
		if manual {
			weights = map[string]float64{"title": 5, "heading": 4, "body": 1, "full": 4}
			if i == 1 {
				weights["title"], weights["heading"] = 3, 5
			}
		}
		for key, w := range e.Weights {
			if _, ok := weights[key]; !ok || !positive(w) {
				return e, fmt.Errorf("invalid field or weight %s=%g", key, w)
			}
			weights[key] = w
		}
		e.Weights = weights
	default:
		return e, fmt.Errorf("unknown engine %q", e.Engine)
	}

	return e, nil
}

func (p SearchPlan) withFusion(scope SearchScope) (SearchPlan, error) {
	if len(p.Engines) == 1 {
		if scope.Fusion != "" || scope.FusionWeights != nil {
			return p, fmt.Errorf("fusion requires multiple engines")
		}
		return p, nil
	}
	p.Fusion = cmp.Or(scope.Fusion, "rrf")
	p.FusionWeights = scope.FusionWeights
	switch p.Fusion {
	case "rrf":
		if p.FusionWeights != nil {
			return p, fmt.Errorf("use weighted-rrf with fusion_weights")
		}
		return p, nil
	case "sum", "max":
		if p.FusionWeights == nil {
			for range p.Engines {
				p.FusionWeights = append(p.FusionWeights, 1)
			}
		}
	case "weighted-rrf":
	default:
		return p, fmt.Errorf("unknown fusion %q", p.Fusion)
	}
	if len(p.FusionWeights) != len(p.Engines) || slices.ContainsFunc(p.FusionWeights, func(w float64) bool { return !positive(w) }) {
		return p, fmt.Errorf("fusion_weights requires one positive weight per engine")
	}
	return p, nil
}
