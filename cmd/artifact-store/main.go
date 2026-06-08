// Package main is the entrypoint for the artifact-store CLI.
// Build-time version information is injected via -ldflags.
package main

import (
	"fmt"
	"os"

	"github.com/sakhaei-wd/artifact-store/internal/cli/handler"
)

// version is set at build time via:
//
//	go build -ldflags="-X main.version=1.0.0" ./cmd/artifact-store
var version = "dev"

func main() {
	root := handler.NewRootCommand(version)

	if err := root.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
