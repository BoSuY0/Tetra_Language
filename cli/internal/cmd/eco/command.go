package ecopm

import (
	"fmt"
	"io"
)

type Handler func([]string, io.Writer, io.Writer) int

func Run(args []string, stdout, stderr io.Writer, handlers map[string]Handler) int {
	if len(args) == 0 {
		fmt.Fprintln(
			stderr,
			("usage: tetra eco " +
				"<verify|artifacts|pack|unpack|vault|seed|needmap|trust|materialize|publi" +
				"sh|download|tetrahub> [options]"),
		)
		return 2
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(
			stdout,
			("usage: tetra eco " +
				"<verify|artifacts|pack|unpack|vault|seed|needmap|trust|materialize|publi" +
				"sh|download|tetrahub> [options]"),
		)
		fmt.Fprintln(
			stdout,
			("lock generation/validation is available through workflows such " +
				"as: tetra eco verify --lock <path> <Capsule.t4>"),
		)
		fmt.Fprintln(stdout, "history: commit branch diff merge log push pull mirror")
		return 0
	}
	handler, ok := handlers[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "unknown eco command %q\n", args[0])
		return 2
	}
	return handler(args[1:], stdout, stderr)
}
