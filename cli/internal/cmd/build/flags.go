package build

import (
	"flag"
	"fmt"
	"io"
)

// Flags contains one parsed build command line.
type Flags struct {
	Set                      *flag.FlagSet
	Target                   *string
	CPU                      *string
	PGOGenerate              *string
	PGOUse                   *string
	Out                      *string
	AllTargets               *bool
	InterfaceOnly            *bool
	IslandsDebug             *bool
	MemoryRuntimeV2          *bool
	LegacyMemoryRuntime      *bool
	Allocator                *string
	DeterministicClock       *bool
	MailboxBytes             *int
	MailboxDepth             *int
	ActorLimit               *int
	ActorWorkers             *int
	BuildManifest            *string
	Emit                     *string
	SignKey                  *string
	NoRedZone                *bool
	CodeModel                *string
	ReturnThunk              *bool
	NoPIE                    *bool
	Explain                  *bool
	EmitPLIR                 *bool
	EmitProof                *bool
	EmitAllocReport          *bool
	EmitBoundsReport         *bool
	EmitMemoryReport         *bool
	EmitRAMContractReport    *bool
	EmitRuntimeHeapTelemetry *bool
	RuntimeHeapTelemetryDir  *string
	FailIfHeap               *bool
	FailIfCopy               *bool
	FailIfUnbounded          *bool
	MemoryBudget             *string
	RamContractFile          *string
	RuntimeMode              *string
	RuntimeObject            *string
	Jobs                     *int
	ArtifactsMode            *string
	Diagnostics              *string
	OptimizationFlags        OptimizationFlags
	DebugInfo                bool
	Freestanding             bool
	NoSSE                    bool
	LinkObjects              MultiFlag
	NativeLink               NativeLinkFlags
}

// ParseFlags returns nil options for terminal modes (help and standalone shader emission).
func ParseFlags(
	args []string,
	stderr io.Writer,
	targetHelp string,
) (*Flags, int) {
	options := new(Flags)
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	options.Target = fs.String(
		"target",
		"",
		"target triple ("+targetHelp+"); defaults to Capsule.t4 first target, then host",
	)
	options.CPU = fs.String("cpu", "baseline", "CPU tier: baseline, native, sse4.1, avx2, avx512f")
	options.PGOGenerate = fs.String("pgo-gen", "", "write a profile to this path on main return")
	options.PGOUse = fs.String("pgo-use", "", "optimize with a profile collected by --pgo-gen")
	options.Out = fs.String("o", "", "output path")
	options.AllTargets = fs.Bool("all-targets", false, "build every target listed in Capsule.t4")
	options.InterfaceOnly = fs.Bool(
		"interface-only",
		false,
		"type-check interface/API graph without emitting executable code",
	)
	options.IslandsDebug = fs.Bool("islands-debug", false, "enable islands debug runtime checks")
	options.MemoryRuntimeV2 = fs.Bool(
		"memory-runtime-v2",
		false,
		"require authenticated linux-x64 memory runtime v2 (default: auto for supported builds)",
	)
	options.LegacyMemoryRuntime = fs.Bool(
		"legacy-memory-runtime", false, "keep the legacy memory runtime",
	)
	options.Allocator = fs.String("allocator", "", "allocator: global, arena, or none")
	options.DeterministicClock = fs.Bool(
		"deterministic-clock",
		false,
		"use virtual actor time for tests",
	)
	options.MailboxBytes = fs.Int("actor-mailbox-bytes", 0, "Linux actor mailbox budget in bytes")
	options.MailboxDepth = fs.Int(
		"actor-mailbox-depth",
		0,
		"maximum messages in each Linux actor mailbox",
	)
	options.ActorLimit = fs.Int("actor-limit", 0, "maximum Linux actor slots including main")
	options.ActorWorkers = fs.Int("actor-workers", 0, "Linux actor workers including main")
	options.OptimizationFlags = AddOptimizationFlags(fs)
	fs.BoolVar(
		&options.DebugInfo,
		"g",
		false,
		"include DWARF debug information in a Linux x64 executable",
	)
	fs.BoolVar(&options.DebugInfo, "debug", false, "alias for -g")
	options.BuildManifest = fs.String(
		"build-manifest",
		"",
		"write a hash-bound Surface 2 build identity manifest",
	)
	options.Emit = fs.String("emit", "exe",
		"emit: exe, obj, bin, staticlib, sharedlib, tobj, todex, spirv, shader-obj, shader-c, "+
			"or render-ir")
	options.SignKey = fs.String("sign-key", "", "32-byte Ed25519 seed for --emit todex")
	shaderFlags := addShaderFlags(fs)
	fs.BoolVar(&options.Freestanding, "freestanding", false, "omit Tetra startup and OS runtime")
	fs.BoolVar(&options.Freestanding, "no-std", false, "alias for --freestanding")
	options.NoRedZone = fs.Bool("no-red-zone", false, "do not use the x86-64 stack red zone")
	fs.BoolVar(&options.NoSSE, "no-sse", false, "reject floating-point and SIMD instructions")
	fs.BoolVar(&options.NoSSE, "soft-float", false, "alias for --no-sse")
	options.CodeModel = fs.String("code-model", "", "x86-64 address model: kernel, small, or large")
	options.ReturnThunk = fs.Bool(
		"kernel-return-thunk",
		false,
		"use the Linux x86 return thunk in objects",
	)
	options.NoPIE = fs.Bool("no-pie", false, "use a fixed image address for Linux x64 executables")
	options.Explain = fs.Bool(
		"explain",
		false,
		"write explain, proof, bounds, allocation, backend, layout, and perf reports",
	)
	options.EmitPLIR = fs.Bool("emit-plir", false, "write PLIR JSON and text reports")
	options.EmitProof = fs.Bool("emit-proof", false, "write proof report")
	options.EmitAllocReport = fs.Bool("emit-alloc-report", false, "write allocation report")
	options.EmitBoundsReport = fs.Bool("emit-bounds-report", false, "write bounds-check report")
	options.EmitMemoryReport = fs.Bool(
		"emit-memory-report",
		false,
		"write schema-versioned memory fact report",
	)
	options.EmitRAMContractReport = fs.Bool(
		"emit-ram-contract-report",
		false,
		"write RAM contract, memory grade, proof-store, pipeline, and blocker reports",
	)
	options.EmitRuntimeHeapTelemetry = fs.Bool(
		"emit-runtime-heap-telemetry",
		false,
		"write linux-x64 runtime heap telemetry sidecars",
	)
	options.RuntimeHeapTelemetryDir = fs.String(
		"runtime-heap-telemetry-dir",
		"",
		"directory for linux-x64 runtime heap telemetry sidecars",
	)
	options.FailIfHeap = fs.Bool(
		"fail-if-heap",
		false,
		"fail build if RAM contract evidence contains heap placement",
	)
	options.FailIfCopy = fs.Bool(
		"fail-if-copy",
		false,
		"fail build if RAM contract evidence contains a required copy",
	)
	options.FailIfUnbounded = fs.Bool(
		"fail-if-unbounded",
		false,
		"fail build if RAM contract evidence contains unbounded or unknown memory",
	)
	options.MemoryBudget = fs.String(
		"memory-budget",
		"",
		"fail build if RAM contract budget exceeds bytes; supports b, kb, mb, gb suffixes",
	)
	options.RamContractFile = fs.String("ram-contract", "", "optional JSON RAM contract file")
	options.RuntimeMode = fs.String("runtime", "auto", "actors runtime: auto, selfhost, or builtin")
	options.RuntimeObject = fs.String("runtime-object", "", "actors runtime object override")
	options.Jobs = fs.Int("jobs", 1, "parallel module build jobs")
	options.ArtifactsMode = fs.String("artifacts", "strict", "artifact handling: strict or auto")
	options.Diagnostics = fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	fs.Var(&options.LinkObjects, "link-object", "extra TOBJ object to link")
	options.NativeLink.Register(fs)
	if err := fs.Parse(ExpandNativeLinkFlags(fs, args)); err != nil {
		if err == flag.ErrHelp {
			return nil, 0
		}
		return nil, 2
	}
	if shaderEmitMode(*options.Emit) {
		return nil, shaderFlags.run(fs, *options.Emit, *options.Out, *options.Diagnostics, stderr)
	}
	if err := rejectHostShaderFlags(fs); err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 2
	}
	if *options.Emit != "todex" && *options.SignKey != "" {
		fmt.Fprintln(stderr, "--sign-key requires --emit todex")
		return nil, 2
	}
	options.Set = fs
	return options, 0
}

func (options *Flags) ValidateTodex() error {
	var err error
	options.Set.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "emit", "o", "sign-key", "diagnostics":
		default:
			if err == nil {
				err = fmt.Errorf("build --emit todex does not accept --%s", f.Name)
			}
		}
	})
	return err
}
