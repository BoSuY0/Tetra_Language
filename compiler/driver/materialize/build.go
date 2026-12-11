package materialize

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/compiler"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64core"
	"tetra_language/compiler/driver/buildapi"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/opt/optlevel"
	"tetra_language/compiler/opt/pgo"
	"tetra_language/compiler/runtime/buildruntime/scalarrt"
	ctarget "tetra_language/compiler/target"
)

type Options struct {
	Target       string
	Optimization optlevel.Level
	CPU          string // baseline or native
	Render       string // auto, none, spirv, or cpu
	Sandbox      bool
}

type ProfileOptions struct {
	Generate string
	Use      string
}

// Builder seals one code generation selection. A Builder can be reused by
// watch mode to avoid probing the CPU for each native object.
type Builder struct {
	target  ctarget.Target
	opt     Options
	x64     x64.CodegenOptions
	backend buildnative.ExecutableBackend
	variant string
}

func Prepare(opt Options) (*Builder, error) {
	if opt.Target == "" {
		host, ok := ctarget.Host()
		if !ok {
			return nil, fmt.Errorf("TSIR: no native host target")
		}
		opt.Target = host.Triple
	}
	tgt, err := ctarget.Parse(opt.Target)
	if err != nil {
		return nil, err
	}
	opt.Optimization = opt.Optimization.Effective(false)
	if !opt.Optimization.Valid() || opt.Optimization == optlevel.Os {
		return nil, fmt.Errorf("TSIR: use -O0, -O1, -O2, or -O3")
	}
	if opt.CPU == "" {
		opt.CPU = "baseline"
	}
	if opt.Render == "" {
		opt.Render = "auto"
	}
	if opt.Render == "vulkan" {
		opt.Render = "spirv"
	}
	switch opt.Render {
	case "auto", "none", "spirv", "cpu":
	default:
		return nil, fmt.Errorf("TSIR: unsupported render backend %q", opt.Render)
	}
	if opt.Sandbox && tgt.Triple != "linux-x64" {
		return nil, fmt.Errorf("TSIR: the Todex sandbox requires Linux x64")
	}

	b := &Builder{target: tgt, opt: opt}
	cpuID := "baseline"
	if backend, ok := buildnative.ExecutableBackendForTarget(tgt); ok {
		b.backend = backend
		build := buildapi.BuildOptions{
			Emit: buildapi.EmitExe, CPU: opt.CPU, Optimization: opt.Optimization,
		}
		var selection buildnative.CodegenSelection
		if opt.CPU == "baseline" {
			selection, err = buildnative.CodegenSelectionForTarget(tgt, build)
		} else {
			var bound buildnative.BoundIntelCodegenSelection
			bound, err = buildnative.CPUSelectionForCurrentHost(tgt, build)
			if err == nil {
				selection, err = bound.Selection()
			}
			if err == nil {
				cpuID, err = bound.HostSnapshotSHA256()
			}
		}
		if err != nil {
			return nil, err
		}
		b.x64 = selection.Options()
		cpuID += ":" + selection.CacheDiscriminator()
	} else {
		switch tgt.Triple {
		case "linux-arm64", "macos-arm64", "wasm32-wasi", "wasm32-web":
		default:
			return nil, fmt.Errorf("TSIR: no executable backend for %q", tgt.Triple)
		}
		if opt.CPU != "baseline" {
			return nil, fmt.Errorf("TSIR: %s has no native CPU selection", tgt.Triple)
		}
	}
	// Bump this revision when materialization changes independently of the
	// compiler release number. The envelope digest is the cache parent key.
	b.variant = fmt.Sprintf("tsir-1/4/%s/%s/%s/%s/%t/%s", compiler.Version(),
		tgt.Triple, opt.Optimization, opt.Render, opt.Sandbox, cpuID)
	return b, nil
}

func (b *Builder) Variant() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.variant)))
}

func (b *Builder) verifyTarget(p tsir.Program) error {
	if usesSurface(p) {
		switch b.target.Triple {
		case "linux-x64":
			if b.opt.Sandbox {
				return fmt.Errorf("TSIR: the native sandbox does not support Surface")
			}
		case "wasm32-web":
			if b.opt.Render != "auto" && b.opt.Render != "none" {
				return fmt.Errorf("TSIR: use --render auto or none for browser Surface")
			}
		default:
			return fmt.Errorf("TSIR: Surface is unavailable on %s", b.target.Triple)
		}
	}
	for _, f := range p.Functions {
		if f.Uses&tsir.Alloc == 0 {
			continue
		}
		switch b.target.Triple {
		case "linux-x64", "wasm32-web", "wasm32-wasi":
		default:
			return fmt.Errorf("TSIR: owned buffers are not supported on %s", b.target.Triple)
		}
	}
	return nil
}

func usesBufferAllocation(p tsir.Program) bool {
	for _, fact := range p.Memory {
		f := p.Functions[fact.Function]
		if f.Blocks[fact.Block].Code[fact.Instruction].Op == tsir.NewBuffer {
			return true
		}
	}
	return false
}

func (b *Builder) Build(
	ctx context.Context, bundle *tsir.Bundle, output string, profile ProfileOptions,
) error {
	if bundle == nil || bundle.Digest() == ([sha256.Size]byte{}) {
		return fmt.Errorf("TSIR: verified bundle required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p := bundle.Program()
	if err := b.verifyTarget(p); err != nil {
		return err
	}
	if len(p.Units) != 0 {
		return b.buildUnits(ctx, p, output, profile)
	}
	prog, err := lowerProgram(p, b.target.Triple)
	if err != nil {
		return err
	}
	if err := compiler.VerifyIRProgram(prog); err != nil {
		return fmt.Errorf("TSIR: backend handoff: %w", err)
	}
	tuning, err := b.profile(prog, bundle.Digest(), profile)
	if err != nil {
		return err
	}
	if b.target.Triple == "wasm32-web" && (b.opt.Render == "auto" || b.opt.Render == "none") {
		return b.writeWeb(ctx, p, prog, output)
	}
	return b.publish(ctx, p, output, func(path string) error {
		if b.backend.Codegen == nil {
			return b.writeOther(prog, path)
		}
		opt := b.x64
		opt.Profile = tuning
		obj, err := b.backend.Codegen(opt)(prog.Funcs, nil)
		if err != nil {
			return err
		}
		objects := []*tobj.Object{obj}
		if tuning.Generating() {
			runtime, err := x64core.BuildProfileRuntime(tuning)
			if err != nil {
				return err
			}
			if err := coreObjectProfile(runtime); err != nil {
				return err
			}
			objects = append(objects, runtime)
		}
		return b.link(path, objects, p)
	})
}

func (b *Builder) buildUnits(
	ctx context.Context, p tsir.Program, output string, profile ProfileOptions,
) error {
	if profile != (ProfileOptions{}) {
		return fmt.Errorf("TSIR: library bindings do not yet support PGO")
	}
	root, err := os.MkdirTemp(filepath.Dir(output), ".todex-units-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	opt := compiler.BuildOptions{
		BoundUnits: &p, ProjectRoot: abs, Jobs: 1, CPU: b.opt.CPU, Optimization: b.opt.Optimization,
	}
	if b.target.Triple == "linux-x64" {
		opt.MemoryRuntimePolicy = buildapi.MemoryRuntimeV2
	}
	build := func(path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := compiler.BuildFileWithStatsOpt(p.UnitEntry(abs), path, b.target.Triple, opt)
		return err
	}
	if b.target.Triple == "wasm32-web" {
		// Publish the linked Wasm, loader, and responsive launch page together.
		return build(output)
	}
	return b.publish(ctx, p, output, build)
}

func (b *Builder) link(path string, objects []*tobj.Object, p tsir.Program) error {
	if usesSurface(p) {
		host, err := buildnative.BuildCompilerOwnedSurfaceWaylandObject()
		if err != nil {
			return err
		}
		objects = append(objects, host)
	}
	objects, err := scalarrt.SelectProvider(b.target.Triple, objects)
	if err != nil {
		return err
	}
	main := p.Main
	if b.opt.Sandbox {
		var slots int
		for _, f := range p.Functions {
			if f.Name == main {
				slots = len(f.ReturnTypes())
				break
			}
		}
		entry, err := sandboxEntry(main, slots, p.Allow, usesBufferAllocation(p))
		if err != nil {
			return err
		}
		if err := coreObjectProfile(entry); err != nil {
			return err
		}
		objects = append(objects, entry)
		main = sandboxSymbol
	}
	return buildnative.LinkExecutable(path, b.target.Triple, b.backend, objects, main)
}

func coreObjectProfile(obj *tobj.Object) error {
	profile, err := tobj.NewObjectRequirementProfileV1(obj.Target, 0)
	if err == nil {
		obj.RequirementProfile = &profile
	}
	return err
}

func (b *Builder) profile(
	prog *ir.IRProgram, digest [sha256.Size]byte, paths ProfileOptions,
) (*pgo.Profile, error) {
	if paths.Generate == "" && paths.Use == "" {
		return nil, nil
	}
	if b.target.Triple != "linux-x64" || b.opt.Sandbox ||
		paths.Generate != "" && (paths.Use != "" || b.opt.Optimization != optlevel.O1) ||
		paths.Use != "" && b.opt.Optimization != optlevel.O3 {
		return nil, fmt.Errorf("TSIR: PGO needs unsandboxed Linux x64, -O1 to collect and -O3 to use")
	}
	plan, err := pgo.BuildPlan(prog, b.target.Triple,
		fmt.Sprintf("tsir-1/%s/%x", compiler.Version(), digest), string(optlevel.O1))
	if err != nil {
		return nil, err
	}
	if paths.Generate != "" {
		path, err := filepath.Abs(paths.Generate)
		if err != nil {
			return nil, err
		}
		return plan.Generate(path), nil
	}
	info, err := os.Lstat(paths.Use)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(plan.Size()) {
		return nil, fmt.Errorf("TSIR: invalid PGO file")
	}
	file, err := os.Open(paths.Use)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return nil, fmt.Errorf("TSIR: PGO file changed while opening")
	}
	return plan.Read(file)
}
