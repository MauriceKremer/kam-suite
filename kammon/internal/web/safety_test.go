package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Radio text is untrusted (AGENTS.md rule 5): template.HTML and template.URL may only appear in
// chart.go, which builds markup from numbers. template.JS may only appear in island.go, which
// renders the JSON island of client strings (D74) from KAMmon's own catalogs — no radio data
// ever enters it.
func TestTemplateHTMLOnlyInTheChart(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if filepath.Base(path) == "chart.go" {
			return nil
		}
		name := filepath.Base(path)
		if strings.Contains(string(data), "template.HTML") || strings.Contains(string(data), "template.URL") {
			t.Errorf("%s uses an unescaped template type; only chart.go may", path)
		}
		if strings.Contains(string(data), "template.JS") && name != "island.go" {
			t.Errorf("%s uses unescaped template.JS; only island.go may", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
