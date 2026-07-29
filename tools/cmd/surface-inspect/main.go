package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(runSurfaceInspect(os.Args[1:], os.Stdout, os.Stderr))
}

// runSurfaceInspect deliberately cannot read Surface v1 reports. Reconstructing
// a scene/Inspector snapshot from those reports was a synthetic substitute for
// the runtime-owned ResolvedScene and is categorically outside Surface 2.
func runSurfaceInspect(args []string, _ io.Writer, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			fmt.Fprintln(stderr, "surface-inspect was removed; use `tetra surface inspect --frame-packet FILE --host-packet FILE --out FILE`")
			return 0
		}
	}
	fmt.Fprintln(stderr, "surface-inspect report reconstruction was removed; use `tetra surface inspect --frame-packet FILE --host-packet FILE --out FILE` with canonical Surface 2 packets")
	return 1
}
