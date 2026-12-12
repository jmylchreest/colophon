package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Run the documented commands in a clean project so existing slugs and
// personal settings cannot change the example.
func draftExample(bin string) (string, error) {
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "colophon-example-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, args := range [][]string{{"init", "."}, {"new", "post", "First leaves", "--tag", "garden"}} {
		cmd := exec.Command(path, args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("%s: %w: %s", args[0], err, output)
		}
	}
	post, err := os.ReadFile(filepath.Join(dir, "content", "posts", "first-leaves.md"))
	if err != nil {
		return "", err
	}
	draft, err := draftFrontmatter(string(post))
	if err != nil {
		return "", err
	}
	guide, err := os.ReadFile(filepath.Join(docsDir, "writing.md"))
	if err != nil {
		return "", err
	}
	sample, err := postBody(string(guide))
	if err != nil {
		return "", err
	}
	if err := buildExample(path, dir, draft, sample); err != nil {
		return "", err
	}
	return draft, nil
}

func draftFrontmatter(post string) (string, error) {
	post = strings.ReplaceAll(post, "\r\n", "\n")
	header, _, ok := strings.Cut(post, "\n---\n")
	if !ok || !strings.HasPrefix(header, "---\n") {
		return "", fmt.Errorf("expected frontmatter in the generated post")
	}
	// Keep builds reproducible while showing the date format used by the CLI.
	date := regexp.MustCompile(`(?m)^date: [0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	if !date.MatchString(header) {
		return "", fmt.Errorf("expected a date in the generated post")
	}
	return "```markdown\n" + date.ReplaceAllString(header, "date: 2026-06-15") + "\n---\n```", nil
}

// Use the same Markdown in the source fence, the rendered guide and the example project.
func postBody(guide string) (string, error) {
	_, after, ok := strings.Cut(guide, "## Add a picture")
	_, after, start := strings.Cut(after, "```markdown\n")
	sample, _, end := strings.Cut(after, "\n```")
	if !ok || !start || !end || !strings.Contains(sample, "(assets/first-leaves.webp)") {
		return "", fmt.Errorf("missing illustrated post in writing.md")
	}
	return sample, nil
}

func buildExample(bin, dir, draft, sample string) error {
	posts := filepath.Join(dir, "content", "posts")
	if err := os.MkdirAll(filepath.Join(posts, "assets"), 0755); err != nil {
		return err
	}
	image, err := os.ReadFile(filepath.Join(docsDir, "assets", "examples", "first-leaves", "images", "hero.webp"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(posts, "assets", "first-leaves.webp"), image, 0644); err != nil {
		return err
	}
	header := strings.TrimSuffix(strings.TrimPrefix(draft, "```markdown\n"), "```")
	if !strings.Contains(header, "draft: true") {
		return fmt.Errorf("new post should start as a draft")
	}
	article := strings.Replace(header, "draft: true", "draft: false", 1) + "\n" + sample + "\n"
	if err := os.WriteFile(filepath.Join(posts, "first-leaves.md"), []byte(article), 0644); err != nil {
		return err
	}
	cmd := exec.Command(bin, "build", "--env", "production")
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build: %w: %s", err, output)
	}
	for _, file := range []string{"index.html", "posts/first-leaves/index.html", "tags/garden/index.html", "feed.json"} {
		data, err := os.ReadFile(filepath.Join(dir, "public", file))
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), "First leaves") {
			return fmt.Errorf("missing First leaves in %s", file)
		}
		if file == "posts/first-leaves/index.html" && !strings.Contains(string(data), "first-leaves.webp") {
			return fmt.Errorf("missing illustration in %s", file)
		}
	}
	return nil
}
