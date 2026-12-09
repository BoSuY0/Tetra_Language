package workspace

import (
	"fmt"
	"io"
)

type Handler func([]string, io.Writer, io.Writer) int

func Run(args []string, stdout, stderr io.Writer, handlers map[string]Handler) int {
	if len(args) == 0 {
		fmt.Fprintln(
			stderr,
			"usage: tetra workspace <init|add|remove|list|check|graph|sync|build|test|run> [options]",
		)
		return 2
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(
			stdout,
			"usage: tetra workspace <init|add|remove|list|check|graph|sync|build|test|run> [options]",
		)
		return 0
	}
	handler, ok := handlers[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "unknown workspace command %q\n", args[0])
		return 2
	}
	return handler(args[1:], stdout, stderr)
}
