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
	output string, target string, mode buildapi.EmitMode, objects []*tobj.Object,
) error {
	raw, err := nativeobj.MarshalUnits(target, objects)
	if err != nil {
		return err
	}
	return withNativeOutput(output, func(dir, out string) error {
		if mode == buildapi.EmitNativeObject {
			return os.WriteFile(out, raw, 0o644)
		}
		inputDir := filepath.Join(dir, "input")
		if err := os.Mkdir(inputDir, 0o700); err != nil {
			return err
		}
		member := filepath.Join(inputDir, "module.o")
		if target == "windows-x64" {
			member = filepath.Join(inputDir, "module.obj")
		}
		if err := os.WriteFile(member, raw, 0o644); err != nil {
			return err
		}
		switch mode {
		case buildapi.EmitStaticLib:
			return archiveNativeObject(dir, out, member, target)
		case buildapi.EmitSharedLib:
			return linkNativeSharedLibrary(dir, out, member, target, objects)
		default:
			return fmt.Errorf("unexpected native artifact mode %d", mode)
		}
	})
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
) error {
	switch target {
	case "linux-x64":
		if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
			return runNativeTool(dir, "cc", "-shared", "-o", out, member)
		}
		return runNativeTool(dir, "ld.lld", "-m", "elf_x86_64", "-shared", "-o", out, member)
	case "macos-x64":
		args := []string{
			"-dylib", "-arch", "x86_64", "-platform_version", "macos", "10.15", "10.15",
			"-install_name", "@rpath/" + filepath.Base(out), "-o", out, member,
		}
		return runNativeTool(dir, "ld64.lld", args...)
	case "windows-x64":
		args := []string{"/nologo", "/dll", "/noentry", "/noimplib", "/out:" + out, member}
		for _, obj := range objects {
			for _, sym := range obj.Symbols {
				if sym.NativeExport {
					args = append(args, "/export:"+sym.Name)
				}
			}
		}
		return runNativeTool(dir, "lld-link", args...)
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
