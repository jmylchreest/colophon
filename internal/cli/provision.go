package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

// ProvisionCmd never invokes a build, upload or publisher command.
type ProvisionCmd struct {
	Env      string `required:"" help:"Environment whose publishers to inspect"`
	Plan     bool   `help:"Show proposed changes without applying them (default)"`
	Apply    bool   `help:"Create missing destinations, including new bucket CORS and explicitly requested r2.dev access"`
	CheckDNS bool   `help:"Resolve public hostnames without changing DNS records"`
}

func (c *ProvisionCmd) Run() error {
	if c.Plan && c.Apply {
		return fmt.Errorf("choose either --plan or --apply")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	return inspectEnvironment(cfg, c.Env, c.Apply, false, c.CheckDNS)
}

func inspectEnvironment(cfg *config.Config, name string, apply, doctor, dns bool) error {
	env := cfg.Environment(name)
	if env == nil {
		return unknownEnvErr(cfg, name)
	}
	targets, err := openTargets(cfg.Root, cfg, env, name, newLogger(false))
	if err != nil {
		return err
	}
	ctx := context.Background()
	if len(targets) == 0 {
		return fmt.Errorf("no publishers configured for %s", name)
	}
	fmt.Printf("Environment %s. Checks establish read access only. DNS records are never modified.\n", name)
	opts := newInspection(cfg, env)
	opts.apply, opts.doctor, opts.dns = apply, doctor, dns
	return opts.run(ctx, targets)
}

func newInspection(cfg *config.Config, env *config.Environment) inspection {
	opts := inspection{routes: map[string][]string{}, site: env.BaseURL, primary: env.Primary}
	if len(cfg.Sites) > 0 {
		opts.fallback = cfg.Sites[0].BaseURL
		for _, r := range cfg.Sites[0].Routing {
			opts.routes[r.Publisher] = append(opts.routes[r.Publisher], r.BaseURL)
		}
	}
	return opts
}

type inspection struct {
	primary, fallback, discovered string
	apply, doctor, dns            bool
	site                          string
	routes                        map[string][]string
}

// Finish all inspections before issuing a single write. The provider then
// rechecks absence before creation, since another operator may have acted.
func (o inspection) run(ctx context.Context, targets []deployTarget) error {
	var pending []deployTarget
	var problems []error
	if o.dns && o.site != "" {
		if err := checkHost(ctx, o.site); err != nil {
			problems = append(problems, err)
		}
	}
	for _, t := range targets {
		fmt.Printf("%s (%s)\n", t.id, t.driver)
		if o.dns {
			for _, address := range o.routes[t.id] {
				if address != "" {
					if err := checkHost(ctx, address); err != nil {
						problems = append(problems, err)
					}
				}
			}
		}
		inspector, ok := t.pub.(core.DestinationInspector)
		if !ok {
			fmt.Println("  Manual setup. No remote check available for this provider.")
			if err := o.reportEndpoint(ctx, t); err != nil {
				problems = append(problems, err)
			}
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 20*time.Second)
		d, err := inspector.InspectDestination(probe)
		cancel()
		if d.Credentials != "" {
			fmt.Println("  Credentials:", d.Credentials)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: cannot confirm access: %w", t.id, err))
			continue
		}
		if !d.Exists {
			fmt.Printf("  Missing %s. Plan to %s.\n", d.Name, d.Setup)
			if o.doctor {
				problems = append(problems, fmt.Errorf("%s: destination missing", t.id))
			}
			pending = append(pending, t)
		} else {
			fmt.Printf("  Keep %s unchanged.\n", d.Name)
			if err := o.reportEndpoint(ctx, t); err != nil {
				problems = append(problems, err)
			}
		}
		if d.Guidance != "" {
			fmt.Println(" ", d.Guidance)
		}
	}
	if o.doctor && o.dns && o.site == "" && o.discovered == "" && o.fallback != "" {
		if err := checkHost(ctx, o.fallback); err != nil {
			problems = append(problems, err)
		}
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	if !o.apply {
		return nil
	}
	for _, t := range pending {
		prov, ok := t.pub.(core.Provisioner)
		if !ok {
			return fmt.Errorf("%s: manual provisioning required", t.id)
		}
		created, err := prov.Provision(ctx)
		if err != nil {
			return fmt.Errorf("%s: create: %w", t.id, err)
		}
		if created {
			fmt.Printf("%s created.\n", t.id)
		} else {
			fmt.Printf("%s already exists. Kept unchanged.\n", t.id)
		}
		if err := o.reportEndpoint(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

func (o *inspection) reportEndpoint(ctx context.Context, t deployTarget) error {
	needsURL := false
	for _, addr := range o.routes[t.id] {
		if strings.TrimSpace(addr) == "" {
			needsURL = true
		}
	}
	if len(o.routes[t.id]) > 0 && !needsURL {
		fmt.Println("  Using configured route base_url.")
		return nil
	}
	c, ok := t.pub.(core.CanonicalURLer)
	if !ok {
		if needsURL && o.doctor {
			return fmt.Errorf("%s: route inactive, configure route base_url for %s", t.id, t.driver)
		}
		return nil
	}
	probe, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	address, err := c.CanonicalURL(probe)
	if err != nil {
		return fmt.Errorf("%s: public URL discovery failed: %w", t.id, err)
	}
	if address == "" {
		if needsURL && o.doctor {
			return fmt.Errorf("%s: route inactive, configure a public domain or set public_url", t.id)
		}
		fmt.Println("  No public URL found. Check provider setup before routing files.")
		return nil
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%s: invalid public URL", t.id)
	}
	if len(o.routes[t.id]) == 0 && o.site == "" && (o.primary == "" || o.primary == t.id) {
		if o.doctor && o.discovered != "" && o.discovered != address {
			return fmt.Errorf("multiple website URLs, select an environment primary publisher or set base_url")
		}
		o.discovered = address
	}
	fmt.Println("  Public host:", parsed.Hostname())
	if o.dns {
		return checkHost(probe, address)
	}
	return nil
}

func checkHost(ctx context.Context, address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("invalid public hostname")
	}
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := net.DefaultResolver.LookupHost(probe, u.Hostname()); err != nil {
		return fmt.Errorf("DNS for %s does not resolve. Check the domain binding and records with the DNS provider: %w", u.Hostname(), err)
	}
	fmt.Printf("  DNS resolves for %s (target and TLS unchecked).\n", u.Hostname())
	return nil
}
