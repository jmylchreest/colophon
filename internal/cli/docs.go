package cli

import "github.com/jmylchreest/colophon/internal/build"

type DocsCmd struct {
	Plan DocsPlanCmd `cmd:"" help:"Print the documentation publishing plan as JSON"`
}

type DocsPlanCmd struct{}

func (*DocsPlanCmd) Run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	plan, err := build.PlanDocumentation(cfg)
	if err != nil {
		return err
	}
	return writeJSON(plan)
}
