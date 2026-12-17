package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/publish/compat"
)

func TestPublishCompatibility(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("COLOPHON_TELEMETRY", "off")
	const cfg = `sites: [{id: blog, title: Blog}]
publishers:
  - {id: first, driver: local, path: first}
  - {id: last, driver: local, path: last}
environments:
  - {name: one, publish: [first]}
  - {name: two, publish: [last]}
  - {name: both, publish: [first, last]}
`
	if err := os.MkdirAll("content/posts", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("last/.well-known", 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("colophon.yaml", cfg)
	write("content/posts/example.md", "---\ntitle: Example\n---\nHello.")
	dest := "last/" + compat.Path
	newer := compat.Current().Format + 1
	manifest := func(minimum int) string {
		return fmt.Sprintf(`{"generator":"colophon","version":"future","format":%d,"minimum_writer":%d,"extra":"preserve"}`, newer, minimum)
	}
	write(dest, manifest(newer))
	for _, envs := range [][]string{{"one", "two"}, {"both"}} {
		cmd := PublishCmd{Env: envs, AllowPublish: true}
		if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "--force-downgrade") {
			t.Fatalf("expected downgrade refusal, got %v", err)
		}
		if _, err := os.Stat("first"); !os.IsNotExist(err) {
			t.Fatal("first destination modified", err)
		}
	}
	cmd := PublishCmd{Env: []string{"both"}, AllowPublish: true, ForceDowngrade: true}
	write(dest, "invalid")
	if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatal(err)
	}
	write(dest, manifest(newer))
	if err := os.Mkdir("last/index.html", 0755); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "index.html") {
		t.Fatalf("expected upload failure, got %v", err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != manifest(newer) {
		t.Fatalf("failed downgrade changed guard: %s %v", data, err)
	}
	if err := os.Remove("last/index.html"); err != nil {
		t.Fatal(err)
	}
	cmd.ForceDowngrade = false
	if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "--force-downgrade") {
		t.Fatalf("unguarded retry: %v", err)
	}
	cmd.ForceDowngrade = true
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"first/" + compat.Path, dest} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		remote, err := compat.Decode(data)
		if err != nil || remote.Compatibility != compat.Current() || remote.Version != resolveVersion() {
			t.Fatal(remote, err)
		}
	}
	cmd.ForceDowngrade = false
	write(dest, manifest(1))
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || !strings.Contains(string(data), "preserve") {
		t.Fatal(string(data), err)
	}
	cmd.mentionsOnly = true
	write(dest, manifest(newer))
	if err := cmd.Run(); err == nil {
		t.Fatal("partial publish bypassed preflight")
	}
	write(dest, manifest(1))
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != manifest(1) {
		t.Fatal("partial publish changed manifest", err)
	}
}
