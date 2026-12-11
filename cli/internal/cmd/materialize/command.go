package materialize

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"tetra_language/cli/internal/cmd/build"
	native "tetra_language/compiler/driver/materialize"
)

func Run(args []string, resolve func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("materialize", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: tetra materialize app.tdx --target triple -o output [options]")
		fs.PrintDefaults()
	}
	target := fs.String("target", "", "artifact target triple (defaults to host)")
	cpu := fs.String("cpu", "baseline", "CPU selection: baseline or native")
	render := fs.String("render", "auto", "render backend: auto, none, spirv, vulkan, or cpu")
	output := fs.String("o", "", "artifact output path")
	profile := fs.String("pgo-use", "", "profile from an adaptive -O1 Todex run")
	optimization := build.AddOptimizationFlags(fs)
	if err := fs.Parse(InputFirst(args)); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || *output == "" {
		fs.Usage()
		return 2
	}
	level, err := optimization.Level()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	input, dest := resolve(fs.Arg(0)), resolve(*output)
	if err := DistinctOutput(input, dest); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *profile != "" {
		if err := DistinctOutput(resolve(*profile), dest); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	b, _, err := Open(input)
	if err == nil {
		var builder *native.Builder
		builder, err = native.Prepare(native.Options{
			Target: *target, CPU: *cpu, Render: *render, Optimization: level,
		})
		if err == nil {
			err = builder.Build(context.Background(), b, dest,
				native.ProfileOptions{Use: resolve(*profile)})
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, dest)
	return 0
}

// InputFirst accepts the common file-first form in addition to Go's standard
// flag-first form. Program arguments must be split off before calling it.
func InputFirst(args []string) []string {
	if len(args) < 2 || strings.HasPrefix(args[0], "-") {
		return args
	}
	return append(slices.Clone(args[1:]), args[0])
}

func IsTodex(path string) bool { return strings.EqualFold(filepath.Ext(path), ".tdx") }
