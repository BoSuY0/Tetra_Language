package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(runSurfaceRuntimeSmoke(os.Args[1:], os.Stdout, os.Stderr))
}

// The former command reconstructed BlockSceneSnapshot and render commands in
// Go from filenames and v1 reports. That path was never the canonical Tetra
// source to ResolvedScene to DisplayList to pixels pipeline and cannot remain
// as executable Surface 2 evidence.
func runSurfaceRuntimeSmoke(args []string, _ io.Writer, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			fmt.Fprintln(stderr, "surface-runtime-smoke was removed; use canonical tetra surface run, tetra surface inspect, and Surface 2 provenance commands")
			return 0
		}
	}
	fmt.Fprintln(stderr, "surface-runtime-smoke was removed because Go scene enrichment is not Surface 2 evidence; use the canonical tetra surface pipeline")
	return 1
}
