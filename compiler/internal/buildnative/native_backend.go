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
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/format/pe"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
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
		ReleaseOptimize:                  opt.ReleaseOptimize,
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

func (s CodegenSelection) Options() x64.CodegenOptions {
	opt := s.options
	opt.TargetFeatures.Features = append(
		[]x64.TargetFeature(nil),
		s.options.TargetFeatures.Features...,
	)
	return opt
}

func (s CodegenSelection) CacheVariant() cache.CodegenCacheVariant {
	return s.cacheVariant
}

func (s CodegenSelection) CacheDiscriminator() string {
	return s.cacheVariant.Discriminator()
}

func (s CodegenSelection) TargetTriple() string {
	return s.targetTriple
}

// Validate rejects a zero value or a selection whose codegen options and
// cache variant do not describe the same target-feature input.
func (s CodegenSelection) Validate() error {
	tgt, err := ctarget.Parse(s.targetTriple)
	if err != nil {
		return fmt.Errorf("codegen selection: target: %w", err)
	}
	if _, ok := ExecutableBackendForTarget(tgt); !ok {
		return fmt.Errorf("codegen selection: unsupported target %q", s.targetTriple)
	}
	if s.options.PointerWidthBits != tgt.PointerWidthBits ||
		s.options.NativeIntWidthBits != tgt.NativeIntWidthBits ||
		s.options.RegisterWidthBits != tgt.RegisterWidthBits {
		return fmt.Errorf(
			"codegen selection: target %q widths do not match codegen options",
			s.targetTriple,
		)
	}
	discriminator, err := s.options.TargetFeatureCacheDiscriminator()
	if err != nil {
		return err
	}
	if _, err := cache.NewCodegenCacheVariant(s.cacheVariant.Discriminator()); err != nil {
		return err
	}
	if s.cacheVariant.Discriminator() != discriminator {
		return fmt.Errorf(
			"codegen selection: cache variant %q does not match options %q",
			s.cacheVariant.Discriminator(),
			discriminator,
		)
	}
	return nil
}

func (s CodegenSelection) ValidateForTarget(tgt ctarget.Target) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if tgt.Triple != s.targetTriple {
		return fmt.Errorf(
			"codegen selection: target %q does not match selection target %q",
			tgt.Triple,
			s.targetTriple,
		)
	}
	return nil
}

// WithBuildOptions refreshes non-feature codegen options while preserving the
// sealed target-feature proof and cache identity of the selection.
func (s CodegenSelection) WithBuildOptions(
	opt buildapi.BuildOptions,
) (CodegenSelection, error) {
	if err := s.Validate(); err != nil {
		return CodegenSelection{}, err
	}
	tgt, err := ctarget.Parse(s.targetTriple)
	if err != nil {
		return CodegenSelection{}, err
	}
	refreshed := CodegenOptionsForTarget(tgt, opt)
	refreshed.TargetFeatures = s.Options().TargetFeatures
	selection, err := codegenSelection(tgt, refreshed)
	if err != nil {
		return CodegenSelection{}, err
	}
	if selection.CacheDiscriminator() != s.CacheDiscriminator() {
		return CodegenSelection{}, fmt.Errorf(
			"codegen selection: refreshed cache variant %q does not match sealed variant %q",
			selection.CacheDiscriminator(),
			s.CacheDiscriminator(),
		)
	}
	return selection, nil
}

// SupportsIntelHost checks an explicit Intel selection against a freshly
// validated host profile before an artifact is executed on that host.
func (s CodegenSelection) SupportsIntelHost(
	host x64.IntelTargetProfile,
) (bool, error) {
	if err := s.Validate(); err != nil {
		return false, err
	}
	return host.SupportsIntelCodegenOptions(s.Options())
}

// SupportsCapturedIntelHost verifies the single-capture receipt before it
// checks the selection's explicit Intel tier.
func (s CodegenSelection) SupportsCapturedIntelHost(
	evidence x64.CapturedIntelHostEvidence,
) (bool, error) {
	host, err := evidence.Profile()
	if err != nil {
		return false, err
	}
	return s.SupportsIntelHost(host)
}

// ValidateArtifactForIntelHost binds a reported artifact variant to this
// selection and then checks that a freshly validated Intel host can execute it.
// It does not probe the host or dispatch automatically.
func (s CodegenSelection) ValidateArtifactForIntelHost(
	artifactVariant string,
	host x64.IntelTargetProfile,
) error {
	if err := s.validateArtifactVariant(artifactVariant); err != nil {
		return err
	}
	supported, err := s.SupportsIntelHost(host)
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

func (s CodegenSelection) validateArtifactVariant(
	artifactVariant string,
) error {
	if err := s.Validate(); err != nil {
		return err
	}
	variant, err := cache.NewCodegenCacheVariant(artifactVariant)
	if err != nil {
		return fmt.Errorf("codegen artifact attestation: %w", err)
	}
	if variant.Discriminator() != s.CacheDiscriminator() {
		return fmt.Errorf(
			"codegen artifact variant %q does not match selection %q",
			variant.Discriminator(),
			s.CacheDiscriminator(),
		)
	}
	return nil
}

// ValidateArtifactForCapturedIntelHost keeps the raw/profile capture receipt
// attached to the artifact-variant compatibility decision.
func (s CodegenSelection) ValidateArtifactForCapturedIntelHost(
	artifactVariant string,
	evidence x64.CapturedIntelHostEvidence,
) error {
	host, err := evidence.Profile()
	if err != nil {
		return err
	}
	return s.ValidateArtifactForIntelHost(artifactVariant, host)
}

// CodegenSelectionForTarget binds portable codegen options to the exact cache
// variant that represents their target-feature inputs.
func CodegenSelectionForTarget(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
) (CodegenSelection, error) {
	if _, ok := ExecutableBackendForTarget(tgt); !ok {
		return CodegenSelection{}, fmt.Errorf("unsupported target: %s", tgt.Triple)
	}
	return codegenSelection(tgt, CodegenOptionsForTarget(tgt, opt))
}

func codegenSelection(
	tgt ctarget.Target,
	opt x64.CodegenOptions,
) (CodegenSelection, error) {
	discriminator, err := opt.TargetFeatureCacheDiscriminator()
	if err != nil {
		return CodegenSelection{}, err
	}
	variant, err := cache.NewCodegenCacheVariant(discriminator)
	if err != nil {
		return CodegenSelection{}, err
	}
	selection := CodegenSelection{
		options:      opt,
		cacheVariant: variant,
		targetTriple: tgt.Triple,
	}
	if err := selection.Validate(); err != nil {
		return CodegenSelection{}, err
	}
	return selection, nil
}

// IntelCodegenSelectionForProfile applies an explicit, validated Intel ISA
// tier and returns the cache discriminator with the options. It never probes
// the host or changes public BuildOptions implicitly.
func IntelCodegenSelectionForProfile(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
	profile x64.IntelTargetProfile,
	tier x64.IntelISATier,
) (IntelCodegenSelection, error) {
	if tgt.Arch != ctarget.ArchX64 || tgt.RegisterWidthBits != 64 {
		return IntelCodegenSelection{}, fmt.Errorf(
			"intel codegen profile requires an x64 target, got %q",
			tgt.Triple,
		)
	}
	policy, err := x64.NewIntelCodegenPolicy(profile, tier)
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	base, err := CodegenSelectionForTarget(tgt, opt)
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	configured, err := policy.Apply(base.Options())
	if err != nil {
		return IntelCodegenSelection{}, err
	}
	return codegenSelection(tgt, configured)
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
				img, err := linker.LinkLinuxX64(objects, mainName)
				if err != nil {
					return err
				}
				return elf.WriteELF64LinuxX64(outputPath, img)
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
