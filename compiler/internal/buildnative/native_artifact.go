package buildnative

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/nativeobj"
	"tetra_language/compiler/internal/format/tobj"
)

func WriteNativeArtifact(
	output string, target string, opt buildapi.BuildOptions, objects []*tobj.Object,
) error {
	raw, err := nativeobj.MarshalUnits(target, objects)
	if err != nil {
		return err
	}
	return withNativeOutput(output, func(dir, out string) error {
		if opt.Emit == buildapi.EmitNativeObject {
			return os.WriteFile(out, raw, 0o644)
		}
		member, err := writeNativeMember(dir, target, raw)
		if err != nil {
			return err
		}
		switch opt.Emit {
		case buildapi.EmitStaticLib:
			return archiveNativeObject(dir, out, member, target)
		case buildapi.EmitSharedLib:
			return linkNativeSharedLibrary(dir, out, member, target, objects, opt)
		default:
			return fmt.Errorf("unexpected native artifact mode %d", opt.Emit)
		}
	})
}

func writeNativeMember(dir, target string, raw []byte) (string, error) {
	inputDir := filepath.Join(dir, "input")
	if err := os.Mkdir(inputDir, 0o700); err != nil {
		return "", err
	}
	member := filepath.Join(inputDir, "module"+nativeObjectSuffix(target))
	return member, os.WriteFile(member, raw, 0o644)
}

func withNativeOutput(output string, write func(dir, out string) error) error {
	path, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".tetra-link-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	built := filepath.Join(dir, filepath.Base(path))
	if err := write(dir, built); err != nil {
		return err
	}
	return os.Rename(built, path)
}

func archiveNativeObject(dir, out, member, target string) error {
	if path, err := exec.LookPath("llvm-ar"); err == nil {
		format := "gnu"
		switch target {
		case "windows-x64":
			format = "coff"
		case "macos-x64":
			format = "darwin"
		}
		return runNativeTool(dir, path, "--format="+format, "rcsD", out, member)
	}
	if target != "linux-x64" {
		return fmt.Errorf("static library output for %s requires llvm-ar", target)
	}
	return runNativeTool(dir, "ar", "rcsD", out, member)
}

func linkNativeSharedLibrary(
	dir, out, member, target string, objects []*tobj.Object,
	opt buildapi.BuildOptions,
) error {
	inputs, err := readNativeLinkInputs(opt)
	if err != nil {
		return err
	}
	if target != "linux-x64" && inputs.script != "" {
		return fmt.Errorf("--linker-script requires an ELF target")
	}
	switch target {
	case "linux-x64":
		tool := opt.Linker
		if tool == "" {
			tool = "cc"
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				tool = "lld"
			}
		}
		args := []string{"-shared", "-o", out, member}
		if tool == "lld" {
			tool = "ld.lld"
		}
		if tool == "cc" {
			if err := requireNativeHost(target); err != nil {
				return err
			}
			if opt.Linker == "" && hasLLD() {
				args = append(args, "-fuse-ld=lld")
			}
			if opt.NoStdlib {
				args = append(args, "-nostdlib")
			}
		} else {
			args = append([]string{"-m", "elf_x86_64"}, args...)
		}
		return runNativeTool(dir, tool, append(args, inputs.args(tool == "cc", false)...)...)
	case "macos-x64":
		tool := "ld64.lld"
		if opt.Linker == "cc" {
			if err := requireNativeHost(target); err != nil {
				return err
			}
			args := []string{"-dynamiclib", "-arch", "x86_64", "-o", out, member}
			if opt.NoStdlib {
				args = append(args, "-nostdlib")
			}
			return runNativeTool(dir, "cc", append(args, inputs.args(true, false)...)...)
		}
		if opt.Linker == "ld" {
			if err := requireNativeHost(target); err != nil {
				return err
			}
			tool = "ld"
		}
		args := []string{
			"-dylib", "-arch", "x86_64", "-platform_version", "macos", "10.15", "10.15",
			"-install_name", "@rpath/" + filepath.Base(out), "-o", out, member,
		}
		return runNativeTool(dir, tool, append(args, inputs.args(false, false)...)...)
	case "windows-x64":
		if opt.Linker == "cc" || opt.Linker == "ld" {
			return fmt.Errorf("COFF shared library emission uses lld-link")
		}
		args := []string{"/nologo", "/dll", "/noentry", "/noimplib", "/out:" + out, member}
		if opt.NoStdlib {
			args = append(args, "/nodefaultlib")
		}
		for _, obj := range objects {
			for _, sym := range obj.Symbols {
				if sym.NativeExport {
					args = append(args, "/export:"+sym.Name)
				}
			}
		}
		return runNativeTool(dir, "lld-link", append(args, inputs.args(false, true)...)...)
	default:
		return fmt.Errorf("shared library output is not supported for %s", target)
	}
}

func runNativeTool(dir, tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "TMPDIR="+dir, "TEMP="+dir, "TMP="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", filepath.Base(tool), err, output)
	}
	return nil
}
