package driver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/compiler/codegen/backend/x64core"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
	"tetra_language/compiler/opt/pgo"
	ctarget "tetra_language/compiler/target"
)

func profileRequested(opt BuildOptions) bool { return opt.PGOGenerate != "" || opt.PGOUse != "" }

func validateProfileBuildOptions(target, output string, opt BuildOptions) error {
	if !profileRequested(opt) {
		return nil
	}
	if opt.PGOGenerate != "" && opt.PGOUse != "" {
		return fmt.Errorf("PGO: --pgo-gen and --pgo-use are mutually exclusive")
	}
	tgt, err := ctarget.Parse(target)
	if err != nil {
		return err
	}
	if tgt.Triple != "linux-x64" || opt.Emit != EmitExe || opt.InterfaceOnly ||
		opt.UsesSystemLinker() || opt.Freestanding || opt.DebugInfo || opt.NoStdlib ||
		len(opt.LinkObjectPaths) != 0 || opt.RuntimeObjectPath != "" ||
		opt.EmitRuntimeHeapTelemetry || opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" {
		return fmt.Errorf("PGO: requires an internal Linux x64 executable without external objects," +
			" debug info or heap telemetry")
	}
	level := opt.Optimization.Effective(opt.ReleaseOptimize)
	if level != optlevel.O2 && level != optlevel.O3 {
		return fmt.Errorf("PGO: requires -O2 or -O3")
	}
	path := opt.PGOGenerate
	if path == "" {
		path = opt.PGOUse
	}
	if strings.IndexByte(path, 0) >= 0 {
		return fmt.Errorf("PGO: invalid profile path")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("PGO: resolve profile path: %w", err)
	}
	absOutput, err := filepath.Abs(output)
	if err != nil {
		return fmt.Errorf("PGO: resolve output path: %w", err)
	}
	if absPath == absOutput || sameProfileOutput(absPath, absOutput) {
		return fmt.Errorf("PGO: the profile and executable paths must differ")
	}
	return nil
}

func sameProfileOutput(profile, output string) bool {
	profileInfo, err := os.Stat(profile)
	if err != nil {
		return false
	}
	outputInfo, err := os.Stat(output)
	return err == nil && os.SameFile(profileInfo, outputInfo)
}

func validateProfileProduct(build checkedBuildWorld, opt BuildOptions) error {
	if profileRequested(opt) && (build.closedIslandSourceSnapshot != nil ||
		build.explicitIslandStaticSourceSnapshot != nil || build.checked.SurfaceApp != nil ||
		checkedLoopCurrentOwnerFacadeShapeV1(build.checked)) {
		return fmt.Errorf("PGO: unavailable for this sealed executable route")
	}
	return nil
}

func prepareNativeProfile(
	world *World, prog *ir.IRProgram, target string, opt BuildOptions,
) (*pgo.Profile, error) {
	if !profileRequested(opt) {
		return nil, nil
	}
	// Use the source bytes already checked by the frontend. In particular,
	// constant and data changes can affect execution even when IR shape agrees.
	digest := sha256.New()
	enc := json.NewEncoder(digest)
	for _, file := range world.Files {
		row := []string{file.Module, file.InterfaceHash, fmt.Sprintf("%x", sha256.Sum256(file.Src))}
		if err := enc.Encode(row); err != nil {
			return nil, fmt.Errorf("PGO: encode source identity: %w", err)
		}
	}
	identity := fmt.Sprintf("%s:%x", version.CompilerVersion, digest.Sum(nil))
	level := opt.Optimization.Effective(opt.ReleaseOptimize)
	plan, err := pgo.BuildPlan(prog, target, identity, string(level))
	if err != nil {
		return nil, err
	}
	if opt.PGOUse == "" {
		path, err := filepath.Abs(opt.PGOGenerate)
		if err != nil {
			return nil, fmt.Errorf("PGO: resolve output profile: %w", err)
		}
		return plan.Generate(path), nil
	}
	return readNativeProfile(plan, opt.PGOUse)
}

func readNativeProfile(plan *pgo.Plan, path string) (*pgo.Profile, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("PGO: stat profile: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != int64(plan.Size()) {
		return nil, fmt.Errorf("PGO: expected a regular profile file of %d bytes", plan.Size())
	}
	file, err := openProfileInput(path)
	if err != nil {
		return nil, fmt.Errorf("PGO: open profile: %w", err)
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("PGO: profile changed while opening")
	}
	return plan.Read(file)
}

func appendNativeProfileRuntime(native nativeBuildTarget, objects []*Object) ([]*Object, error) {
	if !native.profile.Generating() {
		return objects, nil
	}
	provider, err := x64core.BuildProfileRuntime(native.profile)
	if err != nil {
		return nil, err
	}
	if err := attestCompilerGeneratedNativeObject(native, provider); err != nil {
		return nil, err
	}
	return append(objects, provider), nil
}
