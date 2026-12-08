package buildnative

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/backend/linux_x32"
	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/linux_x86"
	"tetra_language/compiler/internal/backend/macos_x64"
	"tetra_language/compiler/internal/backend/windows_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/format/pe"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	ctarget "tetra_language/compiler/target"
)

type CodegenFunc func([]ir.IRFunc, [][]byte) (*tobj.Object, error)

type ExecutableBackend struct {
	Name         string
	OS           ctarget.OS
	Format       ctarget.Format
	Codegen      func(x64.CodegenOptions) CodegenFunc
	Link         func(outputPath string, objects []*tobj.Object, mainName string) error
	ActorRuntime func(actorEntries []string) (*tobj.Object, error)
}

func CodegenForTarget(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
) (CodegenFunc, error) {
	backend, ok := ExecutableBackendForTarget(tgt)
	if !ok {
		return nil, fmt.Errorf("unsupported target: %s", tgt.Triple)
	}
	selection, err := CodegenSelectionForTarget(tgt, opt)
	if err != nil {
		return nil, err
	}
	if err := selection.ValidateForTarget(tgt); err != nil {
		return nil, err
	}
	return backend.Codegen(selection.Options()), nil
}

func ExecutableBackendForTarget(tgt ctarget.Target) (ExecutableBackend, bool) {
	if tgt.Triple == "linux-x86" {
		return LinuxX86ExecutableBackend(), true
	}
	if tgt.Arch != ctarget.ArchX64 {
		return ExecutableBackend{}, false
	}
	if tgt.Triple == "linux-x32" {
		return LinuxX32ExecutableBackend(), true
	}
	backend, ok := ExecutableBackends()[tgt.OS]
	if !ok || backend.Format != tgt.Format {
		return ExecutableBackend{}, false
	}
	return backend, true
}

func CodegenOptions(opt buildapi.BuildOptions) x64.CodegenOptions {
	return CodegenOptionsForTarget(ctarget.Target{}, opt)
}

func CodegenOptionsForTarget(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
) x64.CodegenOptions {
	return x64.CodegenOptions{
		IslandsDebug:                     opt.IslandsDebug,
		DebugInfo:                        opt.DebugInfo,
		NativeFaultDiagnostics:           opt.NativeFaultDiagnostics,
		ReleaseOptimize:                  opt.ReleaseOptimize,
		Optimization:                     opt.Optimization.Effective(opt.ReleaseOptimize),
		PointerWidthBits:                 tgt.PointerWidthBits,
		NativeIntWidthBits:               tgt.NativeIntWidthBits,
		RegisterWidthBits:                tgt.RegisterWidthBits,
		EmitRuntimeHeapTelemetry:         opt.EmitRuntimeHeapTelemetry,
		RuntimeHeapTelemetryV2:           opt.OwnedAllocDropLowering,
		RuntimeHeapTelemetryActorDomains: opt.RuntimeHeapTelemetryActorDomains,
		RuntimeHeapTelemetryDir:          opt.RuntimeHeapTelemetryDir,
		RuntimeHeapTelemetryProgram:      opt.RuntimeHeapTelemetryProgram,
		RuntimeHeapTelemetryMain:         opt.RuntimeHeapTelemetryMain,
	}
}

type CodegenSelection struct {
	options      x64.CodegenOptions
	cacheVariant cache.CodegenCacheVariant
	targetTriple string
}

type IntelCodegenSelection = CodegenSelection

func (selection CodegenSelection) Options() x64.CodegenOptions {
	options := selection.options
	options.TargetFeatures.Features = append(
		[]x64.TargetFeature(nil),
		selection.options.TargetFeatures.Features...,
	)
	return options
}

func (selection CodegenSelection) CacheVariant() cache.CodegenCacheVariant {
	return selection.cacheVariant
}

func (selection CodegenSelection) CacheDiscriminator() string {
	return selection.cacheVariant.Discriminator()
}

func (selection CodegenSelection) TargetTriple() string {
	return selection.targetTriple
}

// Validate rejects a zero value or a selection whose codegen options and
// cache variant do not describe the same target-feature input.
func (selection CodegenSelection) Validate() error {
	target, err := ctarget.Parse(selection.targetTriple)
	if err != nil {
		return fmt.Errorf("codegen selection: target: %w", err)
	}
	if _, ok := ExecutableBackendForTarget(target); !ok {
		return fmt.Errorf(
			"codegen selection: unsupported target %q",
			selection.targetTriple,
		)
	}
	if selection.options.PointerWidthBits != target.PointerWidthBits ||
		selection.options.NativeIntWidthBits != target.NativeIntWidthBits ||
		selection.options.RegisterWidthBits != target.RegisterWidthBits {
		return fmt.Errorf(
			"codegen selection: target %q widths do not match codegen options",
			selection.targetTriple,
		)
	}
	discriminator, err := selection.options.TargetFeatureCacheDiscriminator()
	if err != nil {
		return err
	}
	if _, err := cache.NewCodegenCacheVariant(
		selection.cacheVariant.Discriminator(),
	); err != nil {
		return err
	}
	if selection.cacheVariant.Discriminator() != discriminator {
		return fmt.Errorf(
			"codegen selection: cache variant %q does not match options %q",
			selection.cacheVariant.Discriminator(),
			discriminator,
		)
	}
	return nil
}

func (selection CodegenSelection) ValidateForTarget(target ctarget.Target) error {
	if err := selection.Validate(); err != nil {
		return err
	}
	if target.Triple != selection.targetTriple {
		return fmt.Errorf(
			"codegen selection: target %q does not match selection target %q",
			target.Triple,
			selection.targetTriple,
		)
	}
	return nil
}

// WithBuildOptions refreshes non-feature codegen options while preserving the
// sealed target-feature proof and cache identity of the selection.
func (selection CodegenSelection) WithBuildOptions(
	options buildapi.BuildOptions,
) (CodegenSelection, error) {
	if err := selection.Validate(); err != nil {
		return CodegenSelection{}, err
	}
	target, err := ctarget.Parse(selection.targetTriple)
	if err != nil {
		return CodegenSelection{}, err
	}
	refreshed := CodegenOptionsForTarget(target, options)
	refreshed.TargetFeatures = selection.Options().TargetFeatures
	result, err := codegenSelection(target, refreshed)
	if err != nil {
		return CodegenSelection{}, err
	}
	if result.CacheDiscriminator() != selection.CacheDiscriminator() {
		return CodegenSelection{}, fmt.Errorf(
			"codegen selection: refreshed cache variant %q does not match sealed variant %q",
			result.CacheDiscriminator(),
			selection.CacheDiscriminator(),
		)
	}
	return result, nil
}

func (selection CodegenSelection) SupportsIntelHost(
	host x64.IntelTargetProfile,
) (bool, error) {
	if err := selection.Validate(); err != nil {
		return false, err
	}
	return host.SupportsIntelCodegenOptions(selection.Options())
}

func (selection CodegenSelection) SupportsCapturedIntelHost(
	evidence x64.CapturedIntelHostEvidence,
) (bool, error) {
	host, err := evidence.Profile()
	if err != nil {
		return false, err
	}
	return selection.SupportsIntelHost(host)
}

func (selection CodegenSelection) ValidateArtifactForIntelHost(
	artifactVariant string,
	host x64.IntelTargetProfile,
) error {
	if err := selection.validateArtifactVariant(artifactVariant); err != nil {
		return err
	}
	supported, err := selection.SupportsIntelHost(host)
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf(
			"Intel host does not support codegen artifact variant %q",
			artifactVariant,
		)
	}
	return nil
}

func (selection CodegenSelection) validateArtifactVariant(
	artifactVariant string,
) error {
	if err := selection.Validate(); err != nil {
		return err
	}
	variant, err := cache.NewCodegenCacheVariant(artifactVariant)
	if err != nil {
		return fmt.Errorf("codegen artifact attestation: %w", err)
	}
	if variant.Discriminator() != selection.CacheDiscriminator() {
		return fmt.Errorf(
			"codegen artifact variant %q does not match selection %q",
			variant.Discriminator(),
			selection.CacheDiscriminator(),
		)
	}
	return nil
}

func (selection CodegenSelection) ValidateArtifactForCapturedIntelHost(
	artifactVariant string,
	evidence x64.CapturedIntelHostEvidence,
) error {
	host, err := evidence.Profile()
	if err != nil {
		return err
	}
	return selection.ValidateArtifactForIntelHost(artifactVariant, host)
}

func CodegenSelectionForTarget(
	target ctarget.Target,
	options buildapi.BuildOptions,
) (CodegenSelection, error) {
	if _, ok := ExecutableBackendForTarget(target); !ok {
		return CodegenSelection{}, fmt.Errorf(
			"unsupported target: %s",
			target.Triple,
		)
	}
	return codegenSelection(
		target,
		CodegenOptionsForTarget(target, options),
	)
}

func codegenSelection(
	target ctarget.Target,
	options x64.CodegenOptions,
) (CodegenSelection, error) {
	discriminator, err := options.TargetFeatureCacheDiscriminator()
	if err != nil {
		return CodegenSelection{}, err
	}
	variant, err := cache.NewCodegenCacheVariant(discriminator)
	if err != nil {
		return CodegenSelection{}, err
	}
	selection := CodegenSelection{
		options:      options,
		cacheVariant: variant,
		targetTriple: target.Triple,
	}
	if err := selection.Validate(); err != nil {
		return CodegenSelection{}, err
	}
	return selection, nil
}

// IntelCodegenSelectionForProfile applies an explicit, validated Intel ISA
// tier. It never probes the host or changes public build options implicitly.
func IntelCodegenSelectionForProfile(
	target ctarget.Target,
	options buildapi.BuildOptions,
	profile x64.IntelTargetProfile,
	tier x64.IntelISATier,
) (IntelCodegenSelection, error) {
	if target.Arch != ctarget.ArchX64 || target.RegisterWidthBits != 64 {
		return IntelCodegenSelection{}, fmt.Errorf(
			"intel codegen profile requires an x64 target, got %q",
			target.Triple,
		)
	}
	policy, err := x64.NewIntelCodegenPolicy(profile, tier)
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	base, err := CodegenSelectionForTarget(target, options)
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	configured, err := policy.Apply(base.Options())
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	return codegenSelection(target, configured)
}

func ValidateRuntimeHeapTelemetryBuildOptions(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
) error {
	if strings.TrimSpace(opt.RuntimeHeapTelemetryDir) != "" &&
		!opt.EmitRuntimeHeapTelemetry {
		return fmt.Errorf(
			"runtime heap telemetry dir requires EmitRuntimeHeapTelemetry",
		)
	}
	if !opt.EmitRuntimeHeapTelemetry {
		return nil
	}
	if tgt.Triple != "linux-x64" {
		return fmt.Errorf(
			"runtime heap telemetry is only supported for linux-x64, got %s",
			tgt.Triple,
		)
	}
	if strings.TrimSpace(opt.RuntimeHeapTelemetryDir) == "" {
		return fmt.Errorf("runtime heap telemetry requires RuntimeHeapTelemetryDir")
	}
	return nil
}

func ExecutableBackends() map[ctarget.OS]ExecutableBackend {
	return map[ctarget.OS]ExecutableBackend{
		ctarget.OSLinux: {
			Name:   "linux-x64",
			OS:     ctarget.OSLinux,
			Format: ctarget.FormatELF,
			Codegen: func(opt x64.CodegenOptions) CodegenFunc {
				return func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
					return linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix(
						funcs,
						dataPrefix,
						opt,
					)
				}
			},
			Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
				return LinkLinuxX64Userland(outputPath, objects, mainName, false)
			},
			ActorRuntime: actorsrt.BuildLinuxX64,
		},
		ctarget.OSWindows: {
			Name:   "windows-x64",
			OS:     ctarget.OSWindows,
			Format: ctarget.FormatPE,
			Codegen: func(opt x64.CodegenOptions) CodegenFunc {
				return func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
					return windows_x64.CodegenObjectWindowsX64WithOptionsAndDataPrefix(
						funcs,
						dataPrefix,
						opt,
					)
				}
			},
			Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
				img, err := linker.LinkWindowsX64(objects, mainName)
				if err != nil {
					return err
				}
				return pe.WritePE64WindowsX64(outputPath, img)
			},
			ActorRuntime: actorsrt.BuildWindowsX64,
		},
		ctarget.OSMacOS: {
			Name:   "macos-x64",
			OS:     ctarget.OSMacOS,
			Format: ctarget.FormatMachO,
			Codegen: func(opt x64.CodegenOptions) CodegenFunc {
				return func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
					return macos_x64.CodegenObjectMacOSX64WithOptionsAndDataPrefix(
						funcs,
						dataPrefix,
						opt,
					)
				}
			},
			Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
				img, err := linker.LinkMacOSX64(objects, mainName)
				if err != nil {
					return err
				}
				return macho.WriteMachO64MacOSX64(outputPath, img)
			},
			ActorRuntime: actorsrt.BuildMacOSX64,
		},
	}
}

func LinkLinuxX64Userland(
	output string, objects []*tobj.Object, main string, pie bool,
) error {
	img, err := linker.LinkLinuxX64Userland(objects, main, pie)
	if err != nil {
		return err
	}
	return elf.WriteELF64LinuxX64(output, img)
}

// LinkLinuxX64RuntimeTrustV1 is the explicit product boundary for a static
// lifecycle-enabled image. The ordinary backend stays non-lifecycle so a
// dynamic/FFI build cannot be silently promoted into the RTM isolation claim.
func LinkLinuxX64RuntimeTrustV1(
	outputPath string,
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
	debug bool,
) error {
	hasProvider := false
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
				hasProvider = true
				break
			}
		}
	}
	if !hasProvider {
		provider, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
		if err != nil {
			return err
		}
		withProvider := make([]*tobj.Object, 0, len(objects)+1)
		withProvider = append(withProvider, objects...)
		objects = append(withProvider, provider)
	}
	if debug {
		image, symbols, err := linker.LinkLinuxX64RuntimeTrustDebug(objects, mainName, profile)
		if err != nil {
			return err
		}
		return elf.WriteLinuxX64LifecycleWithDebug(outputPath, image, symbols)
	}
	image, err := linker.LinkLinuxX64RuntimeTrustV1(objects, mainName, profile)
	if err != nil {
		return err
	}
	return elf.WriteELF64LinuxX64(outputPath, image)
}

func LinuxX32ExecutableBackend() ExecutableBackend {
	return ExecutableBackend{
		Name:   "linux-x32",
		OS:     ctarget.OSLinux,
		Format: ctarget.FormatELF,
		Codegen: func(opt x64.CodegenOptions) CodegenFunc {
			return func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
				return linux_x32.CodegenObjectLinuxX32WithOptionsAndDataPrefix(
					funcs,
					dataPrefix,
					opt,
				)
			}
		},
		Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
			img, err := linker.LinkLinuxX32(objects, mainName)
			if err != nil {
				return err
			}
			return elf.WriteELF32LinuxX32(outputPath, img)
		},
	}
}

func LinuxX86ExecutableBackend() ExecutableBackend {
	return ExecutableBackend{
		Name:   "linux-x86",
		OS:     ctarget.OSLinux,
		Format: ctarget.FormatELF,
		Codegen: func(opt x64.CodegenOptions) CodegenFunc {
			return func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
				return linux_x86.CodegenObjectLinuxX86WithOptionsAndDataPrefix(
					funcs,
					dataPrefix,
					opt,
				)
			}
		},
		Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
			img, err := linker.LinkLinuxX86(objects, mainName)
			if err != nil {
				return err
			}
			return elf.WriteELF32LinuxX86(outputPath, img)
		},
	}
}
