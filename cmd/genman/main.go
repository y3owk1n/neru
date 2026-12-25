// Package main is the main entry point for the genman command.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra/doc"

	"github.com/y3owk1n/neru/v2/internal/buildinfo"
	"github.com/y3owk1n/neru/v2/internal/cli"
)

func main() {
	if len(os.Args) < 2 { //nolint:mnd
		fmt.Fprintf(os.Stderr, "Usage: genman <output-dir>\n")
		os.Exit(1)
	}

	outputDir := os.Args[1]

	err := os.MkdirAll(outputDir, 0o755) //nolint:mnd
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
		os.Exit(1)
	}

	now := time.Now()
	if epoch := os.Getenv("SOURCE_DATE_EPOCH"); epoch != "" {
		sec, err := strconv.ParseInt(epoch, 10, 64)
		if err == nil {
			now = time.Unix(sec, 0).UTC()
		}
	}

	header := &doc.GenManHeader{
		Title:   "NERU",
		Section: "1",
		Date:    &now,
		Manual:  "Neru Manual",
		Source:  "Neru " + buildinfo.Version,
	}

	err = doc.GenManTree(cli.RootCmd, header, outputDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error generating man pages: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Man pages generated in %s/\n", outputDir) //nolint:forbidigo
}
