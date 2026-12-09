package build

import (
	"flag"
	"strings"

	compiler "tetra_language/compiler"
)

type NativeLinkFlags struct {
	linker, script string
	libs, dirs     MultiFlag
	objects        MultiFlag
	noStdlib       bool
}

func (flags *NativeLinkFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&flags.linker, "linker", "", "linker: internal, lld, ld, or cc")
	fs.StringVar(&flags.script, "linker-script", "", "system linker script")
	fs.Var(&flags.libs, "l", "library name (repeatable)")
	fs.Var(&flags.dirs, "L", "library search directory (repeatable)")
	fs.Var(&flags.objects, "link-obj", "native object or library to link (repeatable)")
	fs.BoolVar(&flags.noStdlib, "nostdlib", false, "omit system startup and default libraries")
}

func (flags NativeLinkFlags) Apply(opt *compiler.BuildOptions) {
	opt.Linker = flags.linker
	opt.LinkerScript = flags.script
	opt.Libraries = []string(flags.libs)
	opt.LibraryPaths = []string(flags.dirs)
	opt.NativeLinkObjects = []string(flags.objects)
	opt.NoStdlib = flags.noStdlib
}

// The flag package accepts -l foo and -l=foo. Also accept the usual
// compiler forms -lfoo and -Ldir without changing any flag values.
func ExpandNativeLinkFlags(fs *flag.FlagSet, args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "-" || !strings.HasPrefix(arg, "-") {
			return append(out, args[i:]...)
		}
		name, _, assigned := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if f := fs.Lookup(name); f != nil {
			out = append(out, arg)
			b, boolean := f.Value.(interface{ IsBoolFlag() bool })
			if !assigned && !(boolean && b.IsBoolFlag()) && i+1 < len(args) {
				i++
				out = append(out, args[i])
			}
			continue
		}
		if len(arg) > 2 && (arg[1] == 'l' || arg[1] == 'L') {
			arg = arg[:2] + "=" + arg[2:]
		}
		out = append(out, arg)
	}
	return out
}

type MultiFlag []string

func (m *MultiFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *MultiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
