package build

import (
	"flag"
	"io"
	"slices"
	"testing"
)

func TestNativeLinkFlagsAcceptCompilerSpellings(t *testing.T) {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var options NativeLinkFlags
	options.Register(fs)
	out := fs.String("o", "", "")
	legacy := fs.Bool("legacy-memory-runtime", false, "")
	args := []string{
		"-legacy-memory-runtime", "--linker", "lld", "-L/root a",
		"-lfirst", "-l", "second", "-o", "-literal", "--link-obj", "unit.o",
		"--linker-script=layout.ld", "--nostdlib", "--", "main.tetra",
	}
	if err := fs.Parse(ExpandNativeLinkFlags(fs, args)); err != nil {
		t.Fatal(err)
	}
	if options.linker != "lld" || options.script != "layout.ld" || !options.noStdlib || !*legacy ||
		*out != "-literal" || !slices.Equal(fs.Args(), []string{"main.tetra"}) ||
		!slices.Equal(options.libs, []string{"first", "second"}) ||
		!slices.Equal(options.dirs, []string{"/root a"}) ||
		!slices.Equal(options.objects, []string{"unit.o"}) {
		t.Fatalf("wrong parsed options: %+v", options)
	}
}
