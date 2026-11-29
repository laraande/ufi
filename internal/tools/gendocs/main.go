// Command gendocs writes the CLI reference to docs/cli as Markdown.
//
//	go run ./internal/tools/gendocs [dir]
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra/doc"

	"github.com/laraande/ufi/internal/cli"
)

func main() {
	dir := "docs/cli"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := generate(dir); err != nil {
		fmt.Fprintln(os.Stderr, "gendocs:", err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // dev tool; dir is the caller's choice
		return err
	}
	root := cli.NewRootCmd(&cli.App{Out: io.Discard, Err: io.Discard})
	root.DisableAutoGenTag = true // keep output stable
	return doc.GenMarkdownTree(root, dir)
}
