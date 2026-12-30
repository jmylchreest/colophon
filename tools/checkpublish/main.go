// Command checkpublish validates a publishing change against its Git base.
// The same check runs locally and in CI without a hosting-provider API.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/jmylchreest/colophon/internal/publish/compat"
)

const matrix = "internal/publish/compat/history.yaml"

func main() {
	base := flag.String("base", "HEAD", "Git revision to compare with the working tree")
	assessment := flag.String("assessment", "", "compatibility classification or PR description")
	flag.Parse()
	if err := check(*base, *assessment); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func git(args ...string) (string, error) {
	b, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(b), nil
}

func check(base, assessment string) error {
	paths, err := git("diff", "--name-only", "--no-renames", base, "--")
	if err != nil {
		return err
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	relevant := false
	for _, file := range strings.Split(paths+untracked, "\n") {
		if sensitive(file) {
			relevant = true
			break
		}
	}
	if !relevant {
		return nil
	}
	name, err := git("ls-tree", "--name-only", base, "--", matrix)
	if err != nil {
		return err
	}
	var old []compat.Entry
	if name != "" {
		data, err := git("show", base+":"+matrix)
		if err != nil {
			return err
		}
		old, err = compat.Parse([]byte(data))
		if err != nil {
			return err
		}
	}
	if !strings.Contains(assessment, "Publish-Compatibility:") && !valid.MatchString(assessment) {
		assessment, err = git("log", "--format=%B", base+"..HEAD")
		if err != nil {
			return err
		}
	}
	current := compat.History()
	if err := validate(old, current, assessment); err != nil {
		return err
	}
	tags, err := git("tag", "--list", "v*")
	if err != nil {
		return err
	}
	return checkReleases(current[len(old):], strings.Fields(tags))
}

func checkReleases(added []compat.Entry, tags []string) error {
	for _, entry := range added {
		for _, tag := range tags {
			if tag == entry.Introduced || compat.NewerRelease(tag, entry.Introduced) {
				return fmt.Errorf("format %d must target a release after %s", entry.Format, tag)
			}
		}
	}
	return nil
}

func sensitive(file string) bool {
	if strings.HasSuffix(file, "_test.go") {
		return false
	}
	return strings.HasPrefix(file, "internal/publish/") || strings.HasPrefix(file, "internal/cli/publish") ||
		file == "tools/docversions/main.go" || file == "internal/cli/compatibility.go" || file == "internal/cli/routing.go" || file == "internal/cli/webmention.go" ||
		file == "internal/core/route.go" || file == "internal/core/publisher.go" || file == "internal/core/attachment_headers.go" ||
		strings.HasPrefix(file, "internal/build/attachment") || strings.HasPrefix(file, "internal/build/image_variant") ||
		strings.HasPrefix(file, "internal/build/audio") || file == "internal/build/migrate.go" ||
		file == "internal/build/orphan.go" || file == "internal/build/opus.go" || file == "internal/build/waveform.go" ||
		file == "internal/build/preview_images.go" || file == "internal/build/build.go" || file == "internal/build/imagegen.go"
}

var valid = regexp.MustCompile(`^(unchanged|backward-compatible|breaking)$`)
var trailer = regexp.MustCompile(`(?m)^Publish-Compatibility:[ \t]*([^\r\n]+)`)

func validate(old, current []compat.Entry, assessment string) error {
	if len(current) < len(old) || !slices.Equal(old, current[:len(old)]) {
		return fmt.Errorf("%s is append-only", matrix)
	}
	expected := "unchanged"
	if len(current) > len(old) {
		expected = "backward-compatible"
		if len(old) > 0 && current[len(current)-1].MinimumWriter > old[len(old)-1].MinimumWriter {
			expected = "breaking"
		}
	}
	if !valid.MatchString(assessment) {
		matches := trailer.FindAllStringSubmatch(assessment, -1)
		if len(matches) == 0 {
			return fmt.Errorf("declare Publish-Compatibility: unchanged, backward-compatible or breaking")
		}
		assessment = strings.TrimSpace(matches[0][1])
		for _, m := range matches[1:] {
			if strings.TrimSpace(m[1]) != assessment {
				return fmt.Errorf("conflicting compatibility declarations, provide one assessment for the change")
			}
		}
	}
	if assessment != expected {
		return fmt.Errorf("Publish-Compatibility %q disagrees with %s (%s). Append a format for contract changes and raise minimum_writer for breaking changes", assessment, matrix, expected)
	}
	return nil
}
