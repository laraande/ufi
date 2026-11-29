package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDocsUpToDate fails when docs/cli no longer matches the commands.
func TestDocsUpToDate(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	if err := generate(tmp); err != nil {
		t.Fatal(err)
	}
	committed := filepath.Join("..", "..", "..", "docs", "cli")
	gen, _ := filepath.Glob(filepath.Join(tmp, "*.md"))
	have, _ := filepath.Glob(filepath.Join(committed, "*.md"))
	if len(gen) != len(have) {
		t.Fatalf("docs/cli has %d files, generator makes %d; run: go run ./internal/tools/gendocs", len(have), len(gen))
	}
	for _, g := range gen {
		want, err := os.ReadFile(g)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(committed, filepath.Base(g)))
		if err != nil || string(got) != string(want) {
			t.Errorf("docs/cli/%s is stale; run: go run ./internal/tools/gendocs", filepath.Base(g))
		}
	}
}
