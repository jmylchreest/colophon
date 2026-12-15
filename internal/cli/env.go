package cli

import (
	"fmt"
	"sort"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/publish"
)

// EnvCmd lists every environment variable the project depends on: the {env:VAR}
// placeholders the config interpolates, plus the deploy secrets read by its configured
// publishers. Tooling (e.g. fixtures/mixed/gen-dotenv.sh) uses this instead of a hard-coded
// list, so adding a publisher or a new {env:VAR} is picked up automatically.
type EnvCmd struct{}

func (c *EnvCmd) Run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	set := map[string]struct{}{}
	for _, v := range cfg.EnvRefs {
		set[v] = struct{}{}
	}
	add := func(pc config.PublisherConfig) {
		for _, v := range publish.PublisherEnv(pc) {
			set[v] = struct{}{}
		}
	}
	used := map[string]bool{}
	for _, e := range cfg.Environments {
		for _, id := range e.Publish {
			if p := cfg.Publisher(id); p != nil {
				used[id] = true
				add(p.Merged(e.Overrides[id]))
			}
		}
	}
	for _, p := range cfg.Publishers {
		if !used[p.ID] {
			add(p)
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	for _, v := range out {
		fmt.Println(v)
	}
	return nil
}
