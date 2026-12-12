package cloudflare

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestDeploymentAttachmentRules(t *testing.T) {
	const file = "posts/sample data.csv"
	const path = "/journal/posts/sample%20data.csv"
	h := core.AttachmentHeaders{ContentType: "text/csv", ContentDisposition: "attachment; filename=sample.csv"}
	for _, tc := range []struct {
		name, operator string
		bad            bool
	}{
		{"new", "/*\n  X-Test: keep\n", false},
		{"duplicate", path + "\n  Content-Disposition: " + h.ContentDisposition, false},
		{"conflict", "/journal/*\n  Content-Disposition: inline", true},
		{"type conflict", "/journal/:section/*\n  Content-Type: text/plain", true},
		{"too many", strings.Repeat("/other\n  X-Test: value\n", 100), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := core.DeliveryTree{FS: fstest.MapFS{"_headers": {Data: []byte(tc.operator)}}, Headers: map[string]core.AttachmentHeaders{file: h}, PublicPaths: map[string]string{file: "/journal/" + file}}
			got, err := deploymentHeaders(tree)
			if (err != nil) != tc.bad {
				t.Fatalf("error=%v rules=%q", err, got)
			}
			if !tc.bad && (!strings.HasPrefix(got, tc.operator) || strings.Count(got, path) != 1 || strings.Count(got, h.ContentDisposition) != 1) {
				t.Fatal(got)
			}
		})
	}
}

func TestEquivalentHostRuleAlsoAppliesToAliases(t *testing.T) {
	tree := core.DeliveryTree{FS: fstest.MapFS{"_headers": {Data: []byte("https://example.com/*\n  Content-Disposition: inline\n")}}, Headers: map[string]core.AttachmentHeaders{"sample.txt": {ContentDisposition: "inline"}}}
	got, err := deploymentHeaders(tree)
	if err != nil || !strings.Contains(got, "/sample.txt\n  ! Content-Disposition\n  Content-Disposition: inline") {
		t.Fatalf("rules=%q error=%v", got, err)
	}
}

func TestAttachmentRulesRespectOperatorHostname(t *testing.T) {
	const operator = "https://:project.pages.dev/*\n  Content-Disposition: inline\n  Content-Type: text/plain\n"
	tree := core.DeliveryTree{
		FS: fstest.MapFS{"_headers": {Data: []byte(operator)}},
		Headers: map[string]core.AttachmentHeaders{"sample.csv": {
			ContentDisposition: "attachment", ContentType: "text/csv",
		}},
		PublicHosts: map[string]string{"sample.csv": "example.com"},
	}
	got, err := deploymentHeaders(tree)
	want := operator + "\nhttps://example.com/sample.csv\n  Content-Disposition: attachment\n"
	if err != nil || got != want {
		t.Fatalf("rules=%q, want %q, error=%v", got, want, err)
	}
	tree.PublicHosts["sample.csv"] = "preview.pages.dev"
	if _, err := deploymentHeaders(tree); err == nil {
		t.Fatal("expected a conflict on a matching hostname")
	}
}
