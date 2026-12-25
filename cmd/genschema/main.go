// Package main is the genschema command. It writes the published JSON Schemas
// for config.toml and the IPC wire format. Run it when the
// internal/architecture guardrails say a schema is stale.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/y3owk1n/neru/v2/internal/configschema"
	"github.com/y3owk1n/neru/v2/internal/ipcschema"
)

func main() {
	if len(os.Args) < 2 { //nolint:mnd
		fmt.Fprintf(os.Stderr, "Usage: genschema <repository-root>\n")
		os.Exit(1)
	}

	schemas := []struct {
		path   string
		render func() ([]byte, error)
	}{
		{configschema.Path, configschema.Render},
		{ipcschema.Path, ipcschema.Render},
	}

	for _, schema := range schemas {
		out, err := schema.render()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error rendering %s: %v\n", schema.path, err)
			os.Exit(1)
		}

		path := filepath.Join(os.Args[1], schema.path)

		err = os.WriteFile(path, out, 0o644) //nolint:gosec,mnd // a published file
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", path, err)
			os.Exit(1)
		}

		fmt.Printf("✓ Schema: written to %s\n", path) //nolint:forbidigo
	}
}
