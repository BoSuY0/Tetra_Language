package buildnative

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/nativeobj"
	"tetra_language/compiler/internal/format/tobj"
	ctarget "tetra_language/compiler/target"
)

type nativeLinkInputs struct {
	objects, search, libraries []string
	script                     string
}

func readNativeLinkInputs(opt buildapi.BuildOptions) (nativeLinkInputs, error) {
	var result nativeLinkInputs
	checkPath := func(name string, directory bool) (string, error) {
		path, err := filepath.Abs(name)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
			return "", fmt.Errorf("invalid native link input type: %s", name)
		}
		return path, nil
	}
	seen := make(map[string]bool)
	for _, path := range opt.NativeLinkObjects {
		value, err := checkPath(path, false)
		if err != nil {
			return result, err
		}
		if seen[value] {
			return result, fmt.Errorf("duplicate native link object %q", value)
		}
		seen[value] = true
		result.objects = append(result.objects, value)
	}
	for _, path := range opt.LibraryPaths {
		value, err := checkPath(path, true)
		if err != nil {
			return result, err
		}
		result.search = append(result.search, value)
	}
	if opt.LinkerScript != "" {
		var err error
		result.script, err = checkPath(opt.LinkerScript, false)
		if err != nil {
			return result, err
		}
	}
	result.libraries = slices.Clone(opt.Libraries)
	return result, nil
}

func (inputs nativeLinkInputs) args(driver, windows bool) []string {
	var args []string
	for _, path := range inputs.search {
		if windows {
			args = append(args, "/libpath:"+path)
		} else {
			args = append(args, "-L"+path)
		}
	}
	if inputs.script != "" {
		if driver {
			args = append(args, "-Xlinker", "-T", "-Xlinker", inputs.script)
		} else {
			args = append(args, "-T", inputs.script)
		}
	}
	args = append(args, inputs.objects...)
	for _, name := range inputs.libraries {
		if windows {
			if !strings.HasSuffix(strings.ToLower(name), ".lib") {
				name += ".lib"
			}
			args = append(args, name)
		} else {
			args = append(args, "-l"+name)
		}
	}
	return args
}

func requireNativeHost(target string) error {
	host, ok := ctarget.Host()
	if !ok || host.Triple != target {
		return fmt.Errorf("cc system linking for %s requires a matching host compiler", target)
	}
	return nil
}

func LinkSystemExecutable(
	output, target string, objects []*tobj.Object, opt buildapi.BuildOptions,
) error {
	inputs, err := readNativeLinkInputs(opt)
	if err != nil {
		return err
	}
	raw, err := nativeobj.MarshalUnits(target, objects)
	if err != nil {
		return err
	}
	return withNativeOutput(output, func(dir, out string) error {
		member, err := writeNativeMember(dir, target, raw)
		if err != nil {
			return err
		}
		var tool string
		var args []string
		switch {
		case opt.NoStdlib && target == "linux-x64" && (opt.Linker == "ld" || opt.Linker == "lld"):
			tool = "ld"
			if opt.Linker == "lld" {
				tool = "ld.lld"
			}
			args = append(args, "-m", "elf_x86_64", "-e", "_start", pieFlag(opt.NoPIE))
			// Explicit libraries still use the platform loader.
			if len(inputs.libraries) != 0 || len(inputs.objects) != 0 {
				args = append(args, "--dynamic-linker", "/lib64/ld-linux-x86-64.so.2")
			} else {
				args = append(args, "--no-dynamic-linker")
			}
		default:
			if err := requireNativeHost(target); err != nil {
				return err
			}
			tool = "cc"
			if target == "linux-x64" {
				args = append(args, pieFlag(opt.NoPIE))
			}
			switch opt.Linker {
			case "ld":
				if target == "linux-x64" {
					args = append(args, "-fuse-ld=bfd")
				}
			case "lld":
				args = append(args, "-fuse-ld=lld")
			}
			if opt.NoStdlib {
				args = append(args, "-nostdlib", "-Xlinker", "-e", "-Xlinker", "_start")
			}
		}
		args = append(args, "-o", out, member)
		args = append(args, inputs.args(tool == "cc", false)...)
		return runNativeTool(dir, tool, args...)
	})
}

func nativeObjectSuffix(target string) string {
	if target == "windows-x64" {
		return ".obj"
	}
	return ".o"
}

func pieFlag(noPIE bool) string {
	if noPIE {
		return "-no-pie"
	}
	return "-pie"
}
