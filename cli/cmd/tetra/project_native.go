package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/cli/internal/cmd/capsule"
	"tetra_language/compiler"
)

func applyProjectNative(
	ctx *cliProjectContext, opt *compiler.BuildOptions, target string,
) (func(), error) {
	nop := func() {}
	if ctx == nil || opt.InterfaceOnly {
		return nop, nil
	}
	var active []capsuleManifest
	for _, manifest := range ctx.Manifests {
		if !manifest.Native.Empty() {
			active = append(active, manifest)
		}
	}
	if len(active) == 0 {
		return nop, nil
	}
	if target != "linux-x64" || opt.Freestanding || (opt.Linker != "" && opt.Linker != "cc") {
		return nop, fmt.Errorf("native capsule dependencies require linux-x64 and the cc linker")
	}
	if opt.Emit != compiler.EmitExe && opt.Emit != compiler.EmitSharedLib {
		return nop, fmt.Errorf("native capsule dependencies require executable or shared-library output")
	}
	opt.Linker = "cc"
	cache := filepath.Join(ctx.Root, ".tetra_cache", "native")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nop, err
	}
	stage, err := os.MkdirTemp(cache, "build-")
	if err != nil {
		return nop, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	for _, m := range active {
		if err := nativeBuild(m.Native).apply(filepath.Dir(m.Path), stage, opt); err != nil {
			cleanup()
			return nop, fmt.Errorf("%s: %w", m.Path, err)
		}
	}
	return cleanup, nil
}

func projectHasNative(ctx *cliProjectContext) bool {
	if ctx != nil {
		for _, manifest := range ctx.Manifests {
			if !manifest.Native.Empty() {
				return true
			}
		}
	}
	return false
}

func (cli cliInvocation) buildProjectFile(
	entry, output, target string, opt compiler.BuildOptions, ctx *cliProjectContext,
) (*compiler.BuildStats, error) {
	cleanup, err := applyProjectNative(ctx, &opt, target)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return cli.deps.buildFile(entry, output, target, opt)
}

type nativeBuild capsule.Native

func (n nativeBuild) apply(root, stage string, opt *compiler.BuildOptions) error {
	opt.Libraries = append(opt.Libraries, n.Libraries...)
	var cflags []string
	for _, include := range n.Includes {
		cflags = append(cflags, "-I", filepath.Join(root, filepath.FromSlash(include)))
	}
	if len(n.Packages) != 0 {
		var err error
		cflags, err = applyPkgConfig(root, n.Packages, cflags, opt)
		if err != nil {
			return err
		}
	}
	for _, source := range n.Sources {
		out := filepath.Join(stage, fmt.Sprintf("source-%d.o", len(opt.NativeLinkObjects)))
		args := append([]string{"-fPIC"}, cflags...)
		args = append(args, "-c", filepath.Join(root, filepath.FromSlash(source)), "-o", out)
		cmd := exec.Command("cc", args...)
		cmd.Dir = root
		if raw, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("cc %s: %w\n%s", source, err, raw)
		}
		opt.NativeLinkObjects = append(opt.NativeLinkObjects, out)
	}
	return nil
}

func applyPkgConfig(
	root string, names, cflags []string, opt *compiler.BuildOptions,
) ([]string, error) {
	for _, flag := range []string{"--cflags", "--libs"} {
		cmd := exec.Command("pkg-config", append([]string{flag, "--"}, names...)...)
		cmd.Dir = root
		raw, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("pkg-config %v: %w", names, err)
		}
		fields, err := splitCapsuleFields(string(raw))
		if err != nil {
			return nil, err
		}
		for _, arg := range fields {
			switch {
			case flag == "--cflags" && len(arg) > 2 &&
				(strings.HasPrefix(arg, "-I") || strings.HasPrefix(arg, "-D")):
				cflags = append(cflags, arg)
			case flag == "--libs" && strings.HasPrefix(arg, "-l") &&
				capsule.ValidNativeName.MatchString(arg[2:]):
				opt.Libraries = append(opt.Libraries, arg[2:])
			case flag == "--libs" && strings.HasPrefix(arg, "-L") && len(arg) > 2:
				opt.LibraryPaths = append(opt.LibraryPaths, arg[2:])
			case arg == "-pthread":
				cflags = append(cflags, arg)
				opt.Libraries = append(opt.Libraries, "pthread")
			default:
				return nil, fmt.Errorf("unsupported pkg-config %s option %q", flag, arg)
			}
		}
	}
	return cflags, nil
}
