// Package main is the gensupportref command. It writes the platform-support
// table into a doc page from the platform declarations. Run it when the
// internal/architecture guardrail says the page is stale.
package main

import (
	"fmt"
	"os"

	"github.com/y3owk1n/neru/v2/internal/docsregion"
	"github.com/y3owk1n/neru/v2/internal/supportref"
)

func main() {
	if len(os.Args) < 2 { //nolint:mnd
		fmt.Fprintf(os.Stderr, "Usage: gensupportref <markdown-file>\n")
		os.Exit(1)
	}

	result, err := docsregion.Generate(os.Args[1], supportref.Rewrite)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error writing the platform-support table: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Platform-support table: %s\n", result) //nolint:forbidigo
}
