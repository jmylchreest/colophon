package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
	"github.com/jmylchreest/colophon/internal/render"
	"github.com/jmylchreest/colophon/internal/source"
)

// DoctorCmd validates the project: config structure (via config.Load), then drivers, themes,
// publisher readiness, credentials, env refs and content. Errors exit non-zero; warnings don't.
type DoctorCmd struct {
	Fix              bool   `aliases:"modernise,modernize" help:"Move legacy publisher settings and overrides under variables in colophon.yaml"`
	DryRun           bool   `help:"Preview --fix without writing colophon.yaml"`
	Env              string `help:"Limit publisher checks to this environment"`
	CheckCredentials bool   `help:"Inspect remote destination access for --env without writing"`
	CheckDNS         bool   `help:"Also check DNS for --env and its public URLs (implies --check-credentials)"`
	SEO              bool   `name:"seo" help:"Audit public/ after building the site"`
	Prune            bool   `help:"Delete orphaned generated assets, retaining lossless WAV recordings"`
	RemoveWAV        bool   `name:"remove-wav" help:"Also delete orphaned generated WAV masters with --prune"`
}

// report accumulates findings. Errors are problems that will break a build/publish; warnings are
// things worth knowing (a fall-back kicked in, a credential isn't set yet) but not fatal.
type report struct {
	errs, warns []string
}

func (r *report) err(format string, a ...any)  { r.errs = append(r.errs, fmt.Sprintf(format, a...)) }
func (r *report) warn(format string, a ...any) { r.warns = append(r.warns, fmt.Sprintf(format, a...)) }

func (c *DoctorCmd) Run() error {
	root, err := findRoot()
	if err != nil {
		return err
	}
	// config.Load already validates structure + cross-references (unknown publisher/persona
	// refs, missing ids/drivers, malformed author/persona yaml). A failure here is a hard stop.
	cfg, err := config.Load(root)
	if err != nil {
		fmt.Printf("✗ %s\n  config: %v\n", root, err)
		return fmt.Errorf("config invalid")
	}

	if c.RemoveWAV && !c.Prune {
		return fmt.Errorf("--remove-wav requires --prune")
	}
	if c.DryRun && !c.Fix {
		return fmt.Errorf("--dry-run requires --fix")
	}
	if c.Fix {
		if c.Env != "" || c.Prune || c.CheckCredentials || c.CheckDNS || c.SEO {
			return fmt.Errorf("--fix applies to the whole config and accepts only --dry-run")
		}
		changes, err := config.Modernise(root, !c.DryRun)
		if err != nil {
			return err
		}
		for _, change := range changes {
			fmt.Println(change)
		}
		if len(changes) == 0 {
			fmt.Println("Publisher settings are up to date.")
		} else if c.DryRun {
			fmt.Println("Preview only. Run colophon doctor --fix to apply.")
		} else {
			fmt.Println("Updated colophon.yaml.")
		}
		return nil
	}
	if c.CheckCredentials || c.CheckDNS {
		if c.Env == "" || c.Prune || c.SEO {
			return fmt.Errorf("remote checks require --env and cannot be combined with --prune or --seo")
		}
		return inspectEnvironment(cfg, c.Env, false, true, c.CheckDNS)
	}
	r := &report{}
	if len(cfg.LegacyPublisherSettings) > 0 {
		sort.Strings(cfg.LegacyPublisherSettings)
		r.warn("legacy publisher settings (%s), preview migration with colophon doctor --fix --dry-run", strings.Join(cfg.LegacyPublisherSettings, ", "))
	}
	if c.Env != "" && cfg.Environment(c.Env) == nil {
		return unknownEnvErr(cfg, c.Env)
	}
	checkPublishers(root, cfg, c.Env, r)
	checkSources(root, cfg, r)
	checkThemes(root, cfg, r)
	checkEnvRefs(cfg, r)
	checkSyndication(cfg, r)
	checkContent(cfg, r)
	checkAssets(cfg, r)
	checkAliases(cfg, r)
	checkGeneratedOrphans(cfg, c.Prune, c.RemoveWAV, r)
	if c.SEO {
		checkSEO(filepath.Join(root, "public"), r)
	}

	fmt.Println(root)
	fmt.Printf("  sites %d · publishers %d · environments %d (%s) · personas %d · authors %d\n",
		len(cfg.Sites), len(cfg.Publishers), len(cfg.Environments),
		strings.Join(cfg.EnvironmentNames(), ", "), len(cfg.Personas), len(cfg.Authors))
	for _, w := range r.warns {
		fmt.Printf("  ⚠ %s\n", w)
	}
	for _, e := range r.errs {
		fmt.Printf("  ✗ %s\n", e)
	}
	if len(r.errs) == 0 && len(r.warns) == 0 {
		fmt.Println("  ✓ all checks passed")
	}
	if len(r.errs) > 0 {
		return fmt.Errorf("%d problem(s) found", len(r.errs))
	}
	return nil
}

// checkPublishers verifies each publisher's driver is registered (error) and that it can be
// constructed from its config (warning — an incomplete field is often an unset {env:} that only
// matters at publish time, so it shouldn't fail a local checkup).
func checkPublishers(root string, cfg *config.Config, only string, r *report) {
	known := toSet(publish.Drivers())
	checked := map[string]string{}
	used := map[string]bool{}
	check := func(pc config.PublisherConfig) string {
		if !known[pc.Driver] {
			r.err("publisher %q: unknown driver %q (have: %s)", pc.ID, pc.Driver, strings.Join(publish.Drivers(), ", "))
			return ""
		}
		p, err := publish.Open(root, pc)
		if err == nil {
			if v, ok := p.(interface{ CheckCredentials() error }); ok {
				err = v.CheckCredentials()
			}
		}
		if err != nil {
			r.warn("publisher %q not deploy-ready: %v", pc.ID, err)
			return ""
		}
		if provider, ok := p.(interface{ ObjectCredentialNames() string }); ok {
			return provider.ObjectCredentialNames()
		}
		return ""
	}
	for _, env := range cfg.Environments {
		if only != "" && only != env.Name {
			continue
		}
		owners := map[string]string{}
		for _, id := range env.Publish {
			pc := cfg.Publisher(id)
			if pc == nil {
				continue
			}
			used[id] = true
			keys, done := checked[id]
			if !done || len(env.Overrides[id]) > 0 {
				keys = check(pc.Merged(env.Overrides[id]))
				if len(env.Overrides[id]) == 0 {
					checked[id] = keys
				}
			}
			if keys != "" {
				if owner := owners[keys]; owner != "" && owner != id {
					r.warn("environment %q: publishers %q and %q share %s, set variables.access_key_id and variables.secret_access_key to use separate accounts", env.Name, owner, id, keys)
				}
				owners[keys] = id
			}
		}
	}
	if only == "" {
		for _, pc := range cfg.Publishers {
			if !used[pc.ID] {
				check(pc)
			}
		}
	}
}

// checkSources verifies each source's driver is registered (error) and that its content is
// actually reachable (warning — a missing path/vault just means the source contributes nothing).
func checkSources(root string, cfg *config.Config, r *report) {
	known := toSet(source.Drivers())
	for _, s := range cfg.Sources {
		if !known[s.Driver] {
			r.err("source %q: unknown driver %q (have: %s)", s.ID, s.Driver, strings.Join(source.Drivers(), ", "))
			continue
		}
		switch s.Driver {
		case "md-dir":
			if p := setting(s.Settings, "path"); p != "" && !pathExists(absUnder(root, p)) {
				r.warn("source %q (md-dir): path %q does not exist — nothing is read from it", s.ID, p)
			}
		case "obsidian":
			switch vault := setting(s.Settings, "vault"); {
			case vault == "":
				r.warn("source %q (obsidian): no vault set — source is inert", s.ID)
			case !pathExists(vault):
				r.warn("source %q (obsidian): vault %q does not exist — source is inert", s.ID, vault)
			}
		}
	}
}

// checkThemes verifies every site/environment theme resolves to a built-in or themes/<name>/ on
// disk; an unknown theme silently falls back to the default, so it's a warning.
func checkThemes(root string, cfg *config.Config, r *report) {
	builtin := toSet(render.BuiltinThemes())
	ok := func(theme string) bool {
		if theme == "" || theme == "default" { // default → the canonical default theme
			return true
		}
		if builtin[theme] {
			return true
		}
		fi, err := os.Stat(filepath.Join(root, "themes", theme))
		return err == nil && fi.IsDir()
	}
	for _, s := range cfg.Sites {
		if !ok(s.Theme) {
			r.warn("site %q: theme %q not found (built-in or themes/%s/) — falls back to the default", s.ID, s.Theme, s.Theme)
		}
	}
	for _, e := range cfg.Environments {
		if e.Theme != "" && !ok(e.Theme) {
			r.warn("environment %q: theme %q not found — falls back to the default", e.Name, e.Theme)
		}
	}
}

// checkSyndication warns about a syndicator whose `lang:` names a language the site doesn't
// publish — the target would silently never receive a post.
func checkSyndication(cfg *config.Config, r *report) {
	for _, s := range cfg.Sites {
		published := []string{core.DefaultLang(s.Lang)}
		for _, l := range s.Languages {
			if !contains(published, l) {
				published = append(published, l)
			}
		}
		for _, sc := range s.Federation.Syndication {
			for _, want := range sc.Lang {
				if strings.TrimSpace(want) == "*" || matchesAny(want, published) {
					continue
				}
				r.warn("syndicator %q targets language %q, which site %q doesn't publish (%s) — it will never receive a post",
					sc.ID, want, s.ID, strings.Join(published, ", "))
			}
		}
	}
}

func matchesAny(want string, langs []string) bool {
	for _, l := range langs {
		if core.LangMatches(want, l) {
			return true
		}
	}
	return false
}

// checkEnvRefs warns about {env:VAR} references the config makes that aren't set. Being unset is
// not necessarily wrong (a default may apply, or it's a target you're not using), hence a warning.
func checkEnvRefs(cfg *config.Config, r *report) {
	var unset []string
	for _, v := range cfg.EnvRefs {
		if _, set := os.LookupEnv(v); !set {
			unset = append(unset, v)
		}
	}
	if len(unset) > 0 {
		sort.Strings(unset)
		r.warn("config references unset env vars: %s (a default applies where given; may be intentional)", strings.Join(unset, ", "))
	}
}

// checkAssets warns about any DEFINED file reference — an author avatar, a post hero/image, a
// markdown image embed — that can't be sourced (a likely broken link, no silent 404). An
// undefined reference is fine: it just means none was wanted. data:/http(s) refs pass through.
func checkAssets(cfg *config.Config, r *report) {
	missing, err := build.MissingAssets(cfg)
	if err != nil {
		r.warn("asset checks skipped: %v", err)
		return
	}
	for _, m := range missing {
		r.warn("%s for %q references a file that can't be sourced: %q", m.Kind, m.Owner, m.Ref)
	}
}

// checkAliases warns about alias redirects that can't be honoured cleanly — one that shadows a
// real page, or the same alias claimed by several posts. The build resolves these deterministically
// (the page wins; otherwise the oldest post), so they are warnings, not errors.
func checkAliases(cfg *config.Config, r *report) {
	conflicts, err := build.AliasConflicts(cfg)
	if err != nil {
		r.warn("alias checks skipped: %v", err)
		return
	}
	for _, c := range conflicts {
		if c.Page != "" {
			r.warn("alias %q collides with page %q — the page wins, the alias is dropped", c.Alias, c.Page)
		}
		if len(c.Posts) > 1 {
			r.warn("alias %q is claimed by %d posts (%s) — the oldest wins", c.Alias, len(c.Posts), strings.Join(c.Posts, ", "))
		}
	}
}

// checkGeneratedOrphans reports cached generated assets (AI images/audio) that no content
// references — and deletes them when --prune is set. A scan failure is a warning, not fatal.
func checkGeneratedOrphans(cfg *config.Config, prune, removeWAV bool, r *report) {
	orphans, err := build.OrphanedGenerated(cfg)
	if err != nil {
		r.warn("generated-asset orphan check skipped: %v", err)
		return
	}
	if len(orphans) == 0 {
		return
	}
	if prune {
		pruned, err := build.PruneGeneratedWithOptions(orphans, removeWAV)
		if err != nil {
			r.warn("pruning generated orphans failed: %v", err)
			return
		}
		fmt.Printf("  ✓ pruned %d orphaned generated asset(s)\n", pruned)
		if kept := len(orphans) - pruned; kept > 0 {
			if removeWAV {
				r.warn("retained %d WAV recording(s) without verifiable ownership", kept)
			} else {
				r.warn("retained %d WAV recording(s). Use --prune --remove-wav to include orphaned generated masters", kept)
			}
		}
		return
	}
	for _, p := range orphans {
		if strings.EqualFold(filepath.Ext(p), ".wav") {
			r.warn("unreferenced WAV recording %s is retained by default. Use `doctor --prune --remove-wav` to include generated masters", filepath.Base(p))
		} else {
			r.warn("orphaned generated asset (no content references it): %s — run `doctor --prune` to delete", filepath.Base(p))
		}
	}
}

// checkContent loads the entries and flags slug collisions (error — two posts would overwrite the
// same output path) and posts naming an author/persona that isn't defined (warning — it falls back).
func checkContent(cfg *config.Config, r *report) {
	entries, err := build.Entries(cfg)
	if err != nil {
		r.warn("content checks skipped: %v", err)
		return
	}
	authors, personas := map[string]bool{}, map[string]bool{}
	for _, a := range cfg.Authors {
		authors[a.ID] = true
	}
	for _, p := range cfg.Personas {
		personas[p.ID] = true
	}
	seen := map[string]string{}
	for _, e := range entries {
		if prev, dup := seen[e.URL]; dup {
			r.err("slug collision: %q and %q both render to %q", prev, e.Title, e.URL)
		} else {
			seen[e.URL] = e.Title
		}
		if e.Author != "" && !authors[e.Author] {
			r.warn("post %q names unknown author %q (falls back to the default byline)", e.Title, e.Author)
		}
		if e.Persona != "" && !personas[e.Persona] {
			r.warn("post %q names unknown persona %q", e.Title, e.Persona)
		}
	}
	checkSeries(entries, r)
}

// checkSeries validates post-series `predecessor:` links, matching the build's non-fatal tier:
// an unresolved predecessor, a cycle (A→B→…→A) or a branch (two posts naming the same
// predecessor) all warn — the build warns and recovers from each too.
func checkSeries(entries []build.Entry, r *report) {
	// slug→entry under both the full slug and its bare filename, so `predecessor: hello` and
	// `predecessor: posts/hello` both resolve, mirroring the build's wikilink-style keying.
	bySlug := map[string]*build.Entry{}
	for i := range entries {
		e := &entries[i]
		for _, k := range []string{e.Slug, baseSegment(e.Slug)} {
			k = strings.ToLower(k)
			if k == "" {
				continue
			}
			if _, ok := bySlug[k]; !ok {
				bySlug[k] = e
			}
		}
	}

	prev := map[*build.Entry]*build.Entry{}
	succ := map[*build.Entry][]string{}
	for i := range entries {
		e := &entries[i]
		ref := strings.TrimSpace(e.Predecessor)
		if ref == "" {
			continue
		}
		pred := bySlug[strings.ToLower(ref)]
		switch pred {
		case nil:
			r.warn("post %q names predecessor %q which is not a known post (it won't be part of a series)", e.Title, ref)
		case e:
			r.warn("post %q names itself as predecessor", e.Title)
		default:
			prev[e] = pred
			succ[pred] = append(succ[pred], e.Title)
		}
	}

	// Cycles: walk back from each post; a revisit means a loop.
	for i := range entries {
		e := &entries[i]
		seen := map[*build.Entry]bool{e: true}
		for cur := e; ; {
			n := prev[cur]
			if n == nil {
				break
			}
			if seen[n] {
				r.warn("predecessor cycle in series at %q → %q", cur.Title, n.Title)
				break
			}
			seen[n] = true
			cur = n
		}
	}

	// Branches: two or more posts naming the same predecessor.
	for pred, kids := range succ {
		if len(kids) > 1 {
			sort.Strings(kids)
			r.warn("posts %s share predecessor %q (a branched series)", strings.Join(quoteAll(kids), ", "), pred.Title)
		}
	}
}

// baseSegment returns the last "/"-segment of a slug (its bare filename key).
func baseSegment(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

func toSet(ss []string) map[string]bool {
	m := make(map[string]bool, len(ss))
	for _, s := range ss {
		m[s] = true
	}
	return m
}

func setting(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func absUnder(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
