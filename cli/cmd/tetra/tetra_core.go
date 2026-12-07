package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"tetra_language/cli/internal/cmd/runproc"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/outputformat"
	"tetra_language/internal/strictjson"
	"tetra_language/internal/surface2buildmanifest"
	"time"
)

// ---- main.go ----

var linuxX86Probe = sync.OnceValue(probeLinuxX86Execution)
var linuxX32Probe = sync.OnceValue(probeLinuxX32Execution)

type multiFlag []string

func (m *multiFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

const supportedTargetsHelp = ("linux-x64, windows-x64, macos-x64, wasm32-wasi, wasm32-" +
	"web; build-only: linux-x86, linux-x32, x86_64-freestanding, i386-freestanding")

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func (cli cliInvocation) run(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	if isHelpArgs(args) {
		printUsage(stdout)
		return 0
	}
	switch args[0] {
	case "version":
		if len(args) > 1 {
			if isHelpArgs(args[1:]) {
				fmt.Fprintln(stdout, "usage: tetra version")
				return 0
			}
			fmt.Fprintln(stderr, "version does not accept arguments")
			return 2
		}
		fmt.Fprintln(stdout, compiler.Version())
		return 0
	case "targets":
		return cli.runTargets(args[1:], stdout, stderr)
	case "features":
		return runFeatures(args[1:], stdout, stderr)
	case "formats":
		return runFormats(args[1:], stdout, stderr)
	case "new":
		return runNew(args[1:], stdout, stderr)
	case "project":
		return runProject(args[1:], stdout, stderr)
	case "workspace":
		return cli.runWorkspace(args[1:], stdout, stderr)
	case "interface":
		return runInterface(args[1:], stdout, stderr)
	case "doctor":
		return cli.runDoctor(args[1:], stdout, stderr)
	case "actor-net":
		return runActorNet(args[1:], stdout, stderr)
	case "check":
		return cli.runCheck(args[1:], stdout, stderr)
	case "build":
		return cli.runBuild(args[1:], stdout, stderr)
	case "run":
		return cli.runRun(args[1:], stdout, stderr)
	case "smoke":
		return cli.runSmoke(args[1:], stdout, stderr)
	case "surface":
		return cli.runSurface(args[1:], stdout, stderr)
	case "fmt":
		return runFmt(args[1:], stdout, stderr)
	case "test":
		return cli.runTest(args[1:], stdout, stderr)
	case "bench":
		return cli.runTestMode("bench", args[1:], stdout, stderr)
	case "doc":
		return cli.runDoc(args[1:], stdout, stderr)
	case "inspect":
		return runInspect(args[1:], stdout, stderr)
	case "clean":
		return cli.runClean(args[1:], stdout, stderr)
	case "eco":
		return cli.runEco(args[1:], stdout, stderr)
	case "add", "remove", "update":
		return cli.runPackageEdit(args[0], args[1:], stdout, stderr)
	case "lsp":
		return runLSP(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func isHelpArgs(args []string) bool {
	return len(args) == 1 && (args[0] == "-h" || args[0] == "--help")
}

func (cli cliInvocation) runBuild(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String(
		"target",
		"",
		"target triple ("+supportedTargetsHelp+"); defaults to Capsule.t4 first target, then host",
	)
	out := fs.String("o", "", "output path")
	allTargets := fs.Bool("all-targets", false, "build every target listed in Capsule.t4")
	interfaceOnly := fs.Bool(
		"interface-only",
		false,
		"type-check interface/API graph without emitting executable code",
	)
	islandsDebug := fs.Bool("islands-debug", false, "enable islands debug runtime checks")
	memoryRuntimeV2 := fs.Bool(
		"memory-runtime-v2",
		false,
		"require authenticated linux-x64 memory runtime v2 (default: auto for supported builds)",
	)
	legacyMemoryRuntime := fs.Bool(
		"legacy-memory-runtime", false, "keep the legacy memory runtime",
	)
	allocator := fs.String("allocator", "", "allocator: global, arena, or none")
	deterministicClock := fs.Bool("deterministic-clock", false, "use virtual actor time for tests")
	mailboxBytes := fs.Int("actor-mailbox-bytes", 0, "Linux actor mailbox budget in bytes")
	mailboxDepth := fs.Int("actor-mailbox-depth", 0, "maximum messages in each Linux actor mailbox")
	actorLimit := fs.Int("actor-limit", 0, "maximum Linux actor slots including main")
	actorWorkers := fs.Int("actor-workers", 0, "Linux actor workers including main")
	optimizationFlags := addBuildOptimizationFlags(fs)
	var debugInfo bool
	fs.BoolVar(&debugInfo, "g", false, "include DWARF debug information in a Linux x64 executable")
	fs.BoolVar(&debugInfo, "debug", false, "alias for -g")
	buildManifest := fs.String("build-manifest", "", "write a hash-bound Surface 2 build identity manifest")
	emit := fs.String("emit", "exe", "emit mode: exe, obj, bin, staticlib, sharedlib, or tobj")
	var freestanding, noSSE bool
	fs.BoolVar(&freestanding, "freestanding", false, "omit Tetra startup and OS runtime")
	fs.BoolVar(&freestanding, "no-std", false, "alias for --freestanding")
	noRedZone := fs.Bool("no-red-zone", false, "do not use the x86-64 stack red zone")
	fs.BoolVar(&noSSE, "no-sse", false, "reject floating-point and SIMD instructions")
	fs.BoolVar(&noSSE, "soft-float", false, "alias for --no-sse")
	codeModel := fs.String("code-model", "", "x86-64 address model: kernel, small, or large")
	returnThunk := fs.Bool("kernel-return-thunk", false, "use the Linux x86 return thunk in objects")
	noPIE := fs.Bool("no-pie", false, "use a fixed image address for Linux x64 executables")
	explain := fs.Bool(
		"explain",
		false,
		"write explain, proof, bounds, allocation, backend, layout, and perf reports",
	)
	emitPLIR := fs.Bool("emit-plir", false, "write PLIR JSON and text reports")
	emitProof := fs.Bool("emit-proof", false, "write proof report")
	emitAllocReport := fs.Bool("emit-alloc-report", false, "write allocation report")
	emitBoundsReport := fs.Bool("emit-bounds-report", false, "write bounds-check report")
	emitMemoryReport := fs.Bool(
		"emit-memory-report",
		false,
		"write schema-versioned memory fact report",
	)
	emitRAMContractReport := fs.Bool(
		"emit-ram-contract-report",
		false,
		"write RAM contract, memory grade, proof-store, pipeline, and blocker reports",
	)
	emitRuntimeHeapTelemetry := fs.Bool(
		"emit-runtime-heap-telemetry",
		false,
		"write linux-x64 runtime heap telemetry sidecars",
	)
	runtimeHeapTelemetryDir := fs.String(
		"runtime-heap-telemetry-dir",
		"",
		"directory for linux-x64 runtime heap telemetry sidecars",
	)
	failIfHeap := fs.Bool(
		"fail-if-heap",
		false,
		"fail build if RAM contract evidence contains heap placement",
	)
	failIfCopy := fs.Bool(
		"fail-if-copy",
		false,
		"fail build if RAM contract evidence contains a required copy",
	)
	failIfUnbounded := fs.Bool(
		"fail-if-unbounded",
		false,
		"fail build if RAM contract evidence contains unbounded or unknown memory",
	)
	memoryBudget := fs.String(
		"memory-budget",
		"",
		"fail build if RAM contract budget exceeds bytes; supports b, kb, mb, gb suffixes",
	)
	ramContractFile := fs.String("ram-contract", "", "optional JSON RAM contract file")
	runtimeMode := fs.String("runtime", "auto", "actors runtime: auto, selfhost, or builtin")
	runtimeObject := fs.String("runtime-object", "", "actors runtime object override")
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	artifactsMode := fs.String("artifacts", "strict", "artifact handling: strict or auto")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	var linkObjects multiFlag
	fs.Var(&linkObjects, "link-object", "extra TOBJ object to link")
	var nativeLink nativeLinkFlags
	nativeLink.register(fs)
	if err := fs.Parse(expandNativeLinkFlags(fs, args)); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	optimization, err := optimizationFlags.level()
	if err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	memoryPolicy, memoryPolicyOK := memoryRuntimePolicyForBuildFlags(
		fs, *memoryRuntimeV2, *legacyMemoryRuntime,
	)
	if !memoryPolicyOK {
		writeValidationDiagnostic(
			stderr, *diagnostics,
			"build --memory-runtime-v2=true conflicts with --legacy-memory-runtime",
		)
		return 2
	}
	if err := applyAllocatorChoice(fs, *allocator, &memoryPolicy); err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	if *artifactsMode != "strict" && *artifactsMode != "auto" {
		writeValidationDiagnostic(stderr, *diagnostics, "build --artifacts must be strict or auto")
		return 2
	}
	if *allTargets && strings.TrimSpace(*buildManifest) != "" {
		writeValidationDiagnostic(stderr, *diagnostics, "build --build-manifest requires one explicit target")
		return 2
	}
	if strings.TrimSpace(*buildManifest) != "" && (*interfaceOnly || *emit != "exe") {
		writeValidationDiagnostic(stderr, *diagnostics, "build --build-manifest requires emitted executable output")
		return 2
	}

	input := ""
	if fs.NArg() > 0 {
		input = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		writeValidationDiagnostic(stderr, *diagnostics, "build accepts at most one input path")
		return 2
	}
	requestedInput := input

	input, worldOpt, projectCtx, err := cli.resolveCLIInput(input)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if *artifactsMode == "auto" && projectCtx != nil && projectCtx.Found {
		if err := buildCapsuleArtifacts(projectCtx.CapsulePath, capsuleArtifactBuildOptions{
			Target:     *target,
			LockPath:   projectCtx.LockPath,
			Jobs:       *jobs,
			AllTargets: *allTargets,
		}); err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		fmt.Fprintf(stdout, "Artifacts repaired: %s\n", projectCtx.CapsulePath)
		input, worldOpt, projectCtx, err = cli.resolveCLIInput(requestedInput)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
	}

	if *allTargets {
		targets := projectBuildTargets(projectCtx)
		if len(targets) == 0 {
			writeValidationDiagnostic(
				stderr,
				*diagnostics,
				"build --all-targets requires targets in Capsule.t4",
			)
			return 2
		}
		if memoryPolicy == compiler.MemoryRuntimeV2 {
			for _, rawTarget := range targets {
				tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
				if !ok {
					return 2
				}
				var validationOpt compiler.BuildOptions
				if !applyMemoryRuntimeV2Option(
					&validationOpt,
					tgt.Triple,
					true,
					*diagnostics,
					stderr,
				) {
					return 2
				}
			}
		}
		targetLinkObjects, err := projectLinkObjects(projectCtx, "", []string(linkObjects))
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		opt, err := buildOptions(
			*emit,
			*runtimeMode,
			*islandsDebug,
			*runtimeObject,
			targetLinkObjects,
			*jobs,
		)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 2
		}
		opt.Optimization = optimization
		opt.DebugInfo = debugInfo
		opt.NoPIE = *noPIE
		opt.Freestanding, opt.NoRedZone = freestanding, *noRedZone
		opt.NoSSE, opt.CodeModel = noSSE, *codeModel
		opt.KernelReturnThunk = *returnThunk
		nativeLink.apply(&opt)
		applyBuildReportOptions(
			&opt,
			*explain,
			*emitPLIR,
			*emitProof,
			*emitAllocReport,
			*emitBoundsReport,
			*emitMemoryReport,
			*emitRAMContractReport,
		)
		if !applyRAMContractOptions(
			&opt,
			*failIfHeap,
			*failIfCopy,
			*failIfUnbounded,
			*memoryBudget,
			*ramContractFile,
			*diagnostics,
			stderr,
		) {
			return 2
		}
		opt.ProjectRoot = worldOpt.Root
		opt.SourceRoots = worldOpt.SourceRoots
		opt.DependencyRoots = worldOpt.DependencyRoots
		opt.InterfaceOnly = *interfaceOnly
		opt.MemoryRuntimePolicy = memoryPolicy
		opt.MemoryRuntimeV2 = memoryPolicy == compiler.MemoryRuntimeV2
		for _, rawTarget := range targets {
			tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
			if !ok {
				return 2
			}
			if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
			targetLinkObjects, err := projectLinkObjects(
				projectCtx,
				tgt.Triple,
				[]string(linkObjects),
			)
			if err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
			opt.LinkObjectPaths = targetLinkObjects
			if !applyRuntimeHeapTelemetryOptions(
				&opt,
				tgt.Triple,
				*emitRuntimeHeapTelemetry,
				*runtimeHeapTelemetryDir,
				*diagnostics,
				stderr,
			) {
				return 2
			}
			output := cli.path(allTargetsOutput(cli.path(*out), tgt, *emit))
			if _, err := cli.buildProjectFile(input, output, tgt.Triple, opt, projectCtx); err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
			if *interfaceOnly {
				fmt.Fprintf(stdout, "Interface-only build checked: %s (%s)\n", input, tgt.Triple)
			} else {
				fmt.Fprintf(stdout, "Built: %s\n", output)
			}
		}
		return 0
	}

	rawTarget := *target
	if rawTarget == "" {
		rawTarget = projectDefaultTarget(projectCtx)
	}
	tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
	if !ok {
		return 2
	}
	output := *out
	if output == "" {
		output = defaultOutput(tgt, *emit)
	}
	output = cli.path(output)

	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}

	targetLinkObjects, err := projectLinkObjects(projectCtx, tgt.Triple, []string(linkObjects))
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if strings.TrimSpace(*buildManifest) != "" &&
		(strings.TrimSpace(*runtimeObject) != "" || len(targetLinkObjects) != 0) {
		writeValidationDiagnostic(stderr, *diagnostics, "build --build-manifest rejects external runtime and link objects until their exact consumed bytes are compiler-proven")
		return 2
	}
	opt, err := buildOptions(
		*emit,
		*runtimeMode,
		*islandsDebug,
		*runtimeObject,
		targetLinkObjects,
		*jobs,
	)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 2
	}
	opt.Optimization = optimization
	opt.DebugInfo = debugInfo
	opt.DeterministicClock = *deterministicClock
	opt.ActorMailboxBytes = *mailboxBytes
	opt.ActorMailboxDepth = *mailboxDepth
	opt.ActorLimit = *actorLimit
	opt.ActorWorkers = *actorWorkers
	opt.NoPIE = *noPIE
	opt.Freestanding, opt.NoRedZone = freestanding, *noRedZone
	opt.NoSSE, opt.CodeModel = noSSE, *codeModel
	opt.KernelReturnThunk = *returnThunk
	nativeLink.apply(&opt)
	if strings.TrimSpace(*buildManifest) != "" &&
		(opt.UsesSystemLinker() || projectHasNative(projectCtx)) {
		writeValidationDiagnostic(stderr, *diagnostics,
			"build --build-manifest requires the internal linker")
		return 2
	}
	applyBuildReportOptions(
		&opt,
		*explain,
		*emitPLIR,
		*emitProof,
		*emitAllocReport,
		*emitBoundsReport,
		*emitMemoryReport,
		*emitRAMContractReport,
	)
	if !applyRAMContractOptions(
		&opt,
		*failIfHeap,
		*failIfCopy,
		*failIfUnbounded,
		*memoryBudget,
		*ramContractFile,
		*diagnostics,
		stderr,
	) {
		return 2
	}
	if !applyRuntimeHeapTelemetryOptions(
		&opt,
		tgt.Triple,
		*emitRuntimeHeapTelemetry,
		*runtimeHeapTelemetryDir,
		*diagnostics,
		stderr,
	) {
		return 2
	}
	if !applyMemoryRuntimeV2Option(
		&opt,
		tgt.Triple,
		memoryPolicy == compiler.MemoryRuntimeV2,
		*diagnostics,
		stderr,
	) {
		return 2
	}
	opt.MemoryRuntimePolicy = memoryPolicy
	opt.ProjectRoot = worldOpt.Root
	opt.SourceRoots = worldOpt.SourceRoots
	opt.DependencyRoots = worldOpt.DependencyRoots
	opt.InterfaceOnly = *interfaceOnly
	vcsIdentity := surface2buildmanifest.VCSIdentity{Kind: "none"}
	if strings.TrimSpace(*buildManifest) != "" {
		vcsIdentity, err = surface2buildmanifest.CaptureVCS(input)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
	}
	stats, err := cli.buildProjectFile(input, output, tgt.Triple, opt, projectCtx)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if strings.TrimSpace(*buildManifest) != "" {
		compilerPath := "/proc/self/exe"
		if runtime.GOOS != "linux" {
			compilerPath, err = os.Executable()
			if err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
		}
		sourceUnits := make([]surface2buildmanifest.SourceUnit, len(stats.SourceUnits))
		for index, unit := range stats.SourceUnits {
			sourceUnits[index] = surface2buildmanifest.SourceUnit{Module: unit.Module, SHA256: unit.SHA256}
		}
		manifest, err := surface2buildmanifest.Create(
			input, output, tgt.Triple, *emit, optimization.ReleasePasses(), surface2buildmanifest.Provenance{
				CompilerVersion:     stats.CompilerVersion,
				CompilerPath:        compilerPath,
				SourceClosureSHA256: stats.SourceClosureSHA256,
				SourceUnits:         sourceUnits,
				VCS:                 vcsIdentity,
			})
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		raw, err := surface2buildmanifest.Marshal(manifest)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if err := writeSurfaceArtifactAtomic(*buildManifest, raw); err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
	}
	if *interfaceOnly {
		fmt.Fprintf(stdout, "Interface-only build checked: %s\n", input)
	} else {
		fmt.Fprintf(stdout, "Built: %s\n", output)
	}
	return 0
}

func memoryRuntimePolicyForBuildFlags(
	fs *flag.FlagSet,
	v2 bool,
	legacy bool,
) (compiler.MemoryRuntimePolicy, bool) {
	explicitV2 := false
	fs.Visit(func(value *flag.Flag) {
		if value.Name == "memory-runtime-v2" {
			explicitV2 = true
		}
	})
	if v2 && legacy {
		return compiler.MemoryRuntimeAuto, false
	}
	if legacy || (explicitV2 && !v2) {
		return compiler.MemoryRuntimeLegacy, true
	}
	if v2 {
		return compiler.MemoryRuntimeV2, true
	}
	return compiler.MemoryRuntimeAuto, true
}

func applyAllocatorChoice(
	fs *flag.FlagSet, value string, policy *compiler.MemoryRuntimePolicy,
) error {
	var explicit, oldFlag bool
	fs.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "allocator":
			explicit = true
		case "memory-runtime-v2", "legacy-memory-runtime":
			oldFlag = true
		}
	})
	if !explicit {
		return nil
	}
	if oldFlag {
		return fmt.Errorf("%s --allocator conflicts with the memory runtime flags", fs.Name())
	}
	switch value {
	case "global":
		*policy = compiler.MemoryRuntimeV2
	case "arena":
		*policy = compiler.MemoryRuntimeLegacy
	case "none":
		*policy = compiler.MemoryRuntimeNone
	default:
		return fmt.Errorf("%s --allocator must be global, arena, or none", fs.Name())
	}
	return nil
}

func applyMemoryRuntimeV2Option(
	opt *compiler.BuildOptions,
	target string,
	enabled bool,
	diagnostics string,
	stderr io.Writer,
) bool {
	if !enabled {
		return true
	}
	if target != "linux-x64" {
		writeValidationDiagnostic(
			stderr,
			diagnostics,
			"build --memory-runtime-v2 requires linux-x64, got "+target,
		)
		return false
	}
	opt.MemoryRuntimeV2 = true
	return true
}

func applyBuildReportOptions(
	opt *compiler.BuildOptions,
	explain bool,
	emitPLIR bool,
	emitProof bool,
	emitAllocReport bool,
	emitBoundsReport bool,
	emitMemoryReport bool,
	emitRAMContractReport bool,
) {
	opt.Explain = explain
	opt.EmitPLIR = emitPLIR
	opt.EmitProof = emitProof
	opt.EmitAllocReport = emitAllocReport
	opt.EmitBoundsReport = emitBoundsReport
	opt.EmitMemoryReport = emitMemoryReport
	opt.EmitRAMContractReport = emitRAMContractReport
}

func applyRAMContractOptions(
	opt *compiler.BuildOptions,
	failIfHeap bool,
	failIfCopy bool,
	failIfUnbounded bool,
	memoryBudget string,
	ramContractFile string,
	diagnostics string,
	stderr io.Writer,
) bool {
	opt.FailIfHeap = failIfHeap
	opt.FailIfCopy = failIfCopy
	opt.FailIfUnbounded = failIfUnbounded
	opt.RAMContractFile = ramContractFile
	if strings.TrimSpace(memoryBudget) == "" {
		return true
	}
	budget, err := parseMemoryBudgetBytes(memoryBudget)
	if err != nil {
		writeValidationDiagnostic(stderr, diagnostics, err.Error())
		return false
	}
	opt.MemoryBudgetBytes = budget
	return true
}

func applyRuntimeHeapTelemetryOptions(
	opt *compiler.BuildOptions,
	target string,
	enabled bool,
	telemetryDir string,
	diagnostics string,
	stderr io.Writer,
) bool {
	if strings.TrimSpace(telemetryDir) != "" && !enabled {
		writeValidationDiagnostic(
			stderr,
			diagnostics,
			"build --runtime-heap-telemetry-dir requires --emit-runtime-heap-telemetry",
		)
		return false
	}
	if !enabled {
		opt.EmitRuntimeHeapTelemetry = false
		opt.RuntimeHeapTelemetryDir = ""
		return true
	}
	if target != "linux-x64" {
		writeValidationDiagnostic(
			stderr,
			diagnostics,
			"build --emit-runtime-heap-telemetry currently supports linux-x64 only",
		)
		return false
	}
	if strings.TrimSpace(telemetryDir) == "" {
		writeValidationDiagnostic(
			stderr,
			diagnostics,
			"build --emit-runtime-heap-telemetry requires --runtime-heap-telemetry-dir",
		)
		return false
	}
	opt.EmitRuntimeHeapTelemetry = true
	opt.RuntimeHeapTelemetryDir = telemetryDir
	return true
}

func parseMemoryBudgetBytes(raw string) (int64, error) {
	value := strings.TrimSpace(strings.ToLower(raw))
	if value == "" {
		return 0, nil
	}
	multiplier := int64(1)
	for _, suffix := range []struct {
		suffix string
		mul    int64
	}{
		{suffix: "gb", mul: 1024 * 1024 * 1024},
		{suffix: "g", mul: 1024 * 1024 * 1024},
		{suffix: "mb", mul: 1024 * 1024},
		{suffix: "m", mul: 1024 * 1024},
		{suffix: "kb", mul: 1024},
		{suffix: "k", mul: 1024},
		{suffix: "b", mul: 1},
	} {
		if strings.HasSuffix(value, suffix.suffix) {
			multiplier = suffix.mul
			value = strings.TrimSpace(strings.TrimSuffix(value, suffix.suffix))
			break
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf(
			"build --memory-budget must be a non-negative byte count with optional kb/mb/gb suffix",
		)
	}
	return n * multiplier, nil
}

func (cli cliInvocation) runRun(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String(
		"target",
		"",
		"target triple ("+supportedTargetsHelp+"); defaults to Capsule.t4 first target, then host",
	)
	out := fs.String("o", "", "output path")
	surfaceHost := fs.String(
		"surface-host",
		"",
		"removed Surface 1 IPC sidecar option (always rejected)",
	)
	surfaceHostReport := fs.String(
		"surface-host-report",
		"",
		"removed Surface 1 sidecar report option (always rejected)",
	)
	islandsDebug := fs.Bool("islands-debug", false, "enable islands debug runtime checks")
	deterministicClock := fs.Bool("deterministic-clock", false, "use virtual actor time for tests")
	mailboxBytes := fs.Int("actor-mailbox-bytes", 0, "Linux actor mailbox budget in bytes")
	mailboxDepth := fs.Int("actor-mailbox-depth", 0, "maximum messages in each Linux actor mailbox")
	actorLimit := fs.Int("actor-limit", 0, "maximum Linux actor slots including main")
	actorWorkers := fs.Int("actor-workers", 0, "Linux actor workers including main")
	runtimeMode := fs.String("runtime", "auto", "actors runtime: auto, selfhost, or builtin")
	runtimeObject := fs.String("runtime-object", "", "actors runtime object override")
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	allocator := fs.String("allocator", "", "allocator: global or arena")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	optimizationFlags := addBuildOptimizationFlags(fs)
	debugInfo := fs.Bool("g", false, "include DWARF debug information")
	args, programArgs := runproc.SplitArgs(args)
	var linkObjects multiFlag
	fs.Var(&linkObjects, "link-object", "extra TOBJ object to link")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	optimization, err := optimizationFlags.level()
	if err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	memoryPolicy := compiler.MemoryRuntimeAuto
	if err := applyAllocatorChoice(fs, *allocator, &memoryPolicy); err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	if memoryPolicy == compiler.MemoryRuntimeNone {
		writeValidationDiagnostic(stderr, *diagnostics, "run does not support --allocator=none")
		return 2
	}
	input := ""
	if fs.NArg() > 0 {
		input = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		writeValidationDiagnostic(stderr, *diagnostics, "run accepts at most one input path")
		return 2
	}
	input, worldOpt, projectCtx, err := cli.resolveCLIInput(input)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	rawTarget := *target
	if rawTarget == "" {
		rawTarget = projectDefaultTarget(projectCtx)
	}
	tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
	if !ok {
		return 2
	}
	if memoryPolicy == compiler.MemoryRuntimeV2 && tgt.Triple != "linux-x64" {
		writeValidationDiagnostic(stderr, *diagnostics, "run --allocator=global requires linux-x64")
		return 2
	}
	isWASI := tgt.Triple == "wasm32-wasi"
	isWeb := tgt.Triple == "wasm32-web"
	if isWeb && len(programArgs) != 0 {
		writeValidationDiagnostic(stderr, *diagnostics,
			"wasm32-web does not support program arguments")
		return 2
	}
	if strings.TrimSpace(*surfaceHost) != "" {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"--surface-host was removed with the IPC v1/Go sidecar; Surface 2 applications link Host ABI v2 in-process",
		)
		return 2
	}
	if strings.TrimSpace(*surfaceHostReport) != "" {
		writeValidationDiagnostic(stderr, *diagnostics, "--surface-host-report was removed; use canonical Surface 2 provenance artifacts")
		return 2
	}
	if ctarget.IsBuildOnlyTarget(tgt.Triple) && !isWASI &&
		!cli.canRunBuildOnlyNativeTargetOnHost(tgt) {
		writeTargetRuntimeDiagnostic(
			stderr,
			*diagnostics,
			fmt.Sprintf(
				"cannot run target %s: %s",
				tgt.Triple,
				buildOnlyNativeRunUnsupportedReason(tgt),
			),
		)
		return 2
	}
	if !isWASI && !isWeb {
		if !cli.canRunNativeExecutableTargetOnHost(tgt) {
			writeTargetRuntimeDiagnostic(
				stderr,
				*diagnostics,
				fmt.Sprintf(
					"cannot run target %s on host %s/%s",
					tgt.Triple,
					runtime.GOOS,
					runtime.GOARCH,
				),
			)
			return 2
		}
	}
	output := cli.path(*out)
	tmpDir := ""
	if output == "" {
		var err error
		tmpDir, err = os.MkdirTemp("", "tetra-run-*")
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		defer os.RemoveAll(tmpDir)
		output = filepath.Join(tmpDir, defaultOutput(tgt, "exe"))
	}
	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	targetLinkObjects, err := projectLinkObjects(projectCtx, tgt.Triple, []string(linkObjects))
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	opt, err := buildOptions(
		"exe",
		*runtimeMode,
		*islandsDebug,
		*runtimeObject,
		targetLinkObjects,
		*jobs,
	)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 2
	}
	opt.ProjectRoot = worldOpt.Root
	opt.SourceRoots = worldOpt.SourceRoots
	opt.DependencyRoots = worldOpt.DependencyRoots
	opt.DeterministicClock = *deterministicClock
	opt.ActorMailboxBytes = *mailboxBytes
	opt.ActorMailboxDepth = *mailboxDepth
	opt.ActorLimit = *actorLimit
	opt.ActorWorkers = *actorWorkers
	opt.MemoryRuntimePolicy = memoryPolicy
	opt.MemoryRuntimeV2 = memoryPolicy == compiler.MemoryRuntimeV2
	opt.Optimization = optimization
	opt.DebugInfo = *debugInfo
	if _, err := cli.buildProjectFile(input, output, tgt.Triple, opt, projectCtx); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if isWASI {
		exit, err := cli.execWASMProgram(output, stdout, stderr, programArgs...)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		return exit
	}
	if isWeb {
		exit, err := cli.execWebProgram(output, stdout, stderr)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		return exit
	}
	if len(programArgs) != 0 {
		return execProgramInDir(output, cli.workDir, stdout, stderr, programArgs...)
	}
	return cli.deps.execNativeProgram(output, stdout, stderr)
}

func (cli cliInvocation) runClean(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", "", "remove cache entries for one target")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "clean does not accept positional arguments")
		return 2
	}
	if *target != "" {
		tgt, ok := parseBuildTargetOrReport(*target, "text", stderr)
		if !ok {
			return 2
		}
		for _, path := range []string{
			filepath.Join(".tetra_cache", tgt.Triple),
			filepath.Join("tetra_cache", tgt.Triple),
		} {
			if err := os.RemoveAll(cli.path(path)); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		fmt.Fprintf(stdout, "Cleaned Tetra cache for %s\n", tgt.Triple)
		return 0
	}
	for _, path := range []string{".tetra_cache", "tetra_cache"} {
		if err := os.RemoveAll(cli.path(path)); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintln(stdout, "Cleaned Tetra cache")
	return 0
}

func buildOptions(
	emit string,
	runtimeMode string,
	islandsDebug bool,
	runtimeObject string,
	linkObjects []string,
	jobs int,
) (compiler.BuildOptions, error) {
	opt := compiler.BuildOptions{
		Jobs:              jobs,
		IslandsDebug:      islandsDebug,
		RuntimeObjectPath: runtimeObject,
		LinkObjectPaths:   linkObjects,
	}
	switch emit {
	case "", "exe":
		opt.Emit = compiler.EmitExe
	case "object":
		opt.Emit = compiler.EmitObject
	case "library", "tobj":
		opt.Emit = compiler.EmitLibrary
	case "obj":
		opt.Emit = compiler.EmitNativeObject
	case "bin":
		opt.Emit = compiler.EmitBinary
	case "staticlib":
		opt.Emit = compiler.EmitStaticLib
	case "sharedlib":
		opt.Emit = compiler.EmitSharedLib
	default:
		return opt, fmt.Errorf("unsupported --emit %q", emit)
	}
	switch runtimeMode {
	case "", "auto":
		opt.Runtime = compiler.RuntimeAuto
	case "selfhost":
		opt.Runtime = compiler.RuntimeSelfHost
	case "builtin":
		opt.Runtime = compiler.RuntimeBuiltin
	default:
		return opt, fmt.Errorf("unsupported --runtime %q", runtimeMode)
	}
	return opt, nil
}

func defaultTarget() string {
	if target, ok := hostTarget(); ok {
		return target
	}
	return "linux-x64"
}

func hostTarget() (string, bool) {
	tgt, ok := ctarget.Host()
	if !ok {
		return "", false
	}
	return tgt.Triple, true
}

func (cli cliInvocation) canRunBuildOnlyNativeTargetOnHost(tgt ctarget.Target) bool {
	switch tgt.Triple {
	case "linux-x86":
		return cli.deps.linuxX86HostSupport()
	case "linux-x32":
		return cli.deps.linuxX32HostSupport()
	default:
		return false
	}
}

func (cli cliInvocation) canRunNativeExecutableTargetOnHost(tgt ctarget.Target) bool {
	if cli.canRunBuildOnlyNativeTargetOnHost(tgt) {
		return true
	}
	host, ok := hostTarget()
	return ok && host == tgt.Triple
}

func canRunLinuxX86OnHost() bool {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		return false
	}
	return linuxX86Probe()
}

func canRunLinuxX32OnHost() bool {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return false
	}
	return linuxX32Probe()
}

func probeLinuxX86Execution() bool {
	dir, err := os.MkdirTemp("", "tetra-x86-probe-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	srcPath := filepath.Join(dir, "probe.tetra")
	outPath := filepath.Join(dir, "probe")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		return false
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x86",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		return false
	}
	return execProgram(outPath, io.Discard, io.Discard) == 0
}

func probeLinuxX32Execution() bool {
	dir, err := os.MkdirTemp("", "tetra-x32-probe-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	srcPath := filepath.Join(dir, "probe.tetra")
	outPath := filepath.Join(dir, "probe")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		return false
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		return false
	}
	return execProgram(outPath, io.Discard, io.Discard) == 0
}

func buildOnlyNativeRunUnsupportedReason(tgt ctarget.Target) string {
	probe := strings.TrimSpace(tgt.RunnerProbeCommand)
	if probe == "" {
		probe = "tetra test --diagnostics=json --target " + strings.TrimPrefix(
			tgt.Triple,
			"linux-",
		) + " --format=json <runner-smoke.tetra>"
	}
	host := runtime.GOOS + "/" + runtime.GOARCH
	switch tgt.Triple {
	case "linux-x86":
		return fmt.Sprintf(
			"host %s does not support Linux i386 execution; no host fallback is allowed; probe command: %s",
			host,
			probe,
		)
	case "linux-x32":
		return fmt.Sprintf(
			("host %s does not support Linux x32 ABI execution; no host " +
				"fallback is allowed; probe command: %s"),
			host,
			probe,
		)
	default:
		if tgt.UnsupportedReason != "" {
			return tgt.UnsupportedReason
		}
		return ("build-only target emits artifacts only; unsupported runtime " +
			"execution because the CLI does not provide a production runtime runner")
	}
}

func defaultOutput(tgt ctarget.Target, emit string) string {
	return targetOutputName("app", tgt, emit)
}

func targetOutputName(base string, tgt ctarget.Target, emit string) string {
	switch emit {
	case "bin":
		return base + ".bin"
	case "object", "library", "tobj":
		return base + ".tobj"
	case "obj":
		if tgt.OS == ctarget.OSWindows {
			return base + ".obj"
		}
		return base + ".o"
	case "staticlib":
		if tgt.OS == ctarget.OSWindows {
			return base + ".lib"
		}
		return "lib" + base + ".a"
	case "sharedlib":
		switch tgt.OS {
		case ctarget.OSWindows:
			return base + ".dll"
		case ctarget.OSMacOS:
			return "lib" + base + ".dylib"
		default:
			return "lib" + base + ".so"
		}
	default:
		return base + tgt.ExeExt
	}
}

func projectDefaultTarget(ctx *cliProjectContext) string {
	targets := projectBuildTargets(ctx)
	if len(targets) > 0 {
		return targets[0]
	}
	return defaultTarget()
}

func projectBuildTargets(ctx *cliProjectContext) []string {
	if ctx == nil || !ctx.Found || len(ctx.Manifest.Targets) == 0 {
		return nil
	}
	return append([]string(nil), ctx.Manifest.Targets...)
}

func allTargetsOutput(out string, tgt ctarget.Target, emit string) string {
	name := targetOutputName("app-"+tgt.Triple, tgt, emit)
	if out == "" {
		return name
	}
	if strings.HasSuffix(out, string(os.PathSeparator)) {
		return filepath.Join(out, name)
	}
	if info, err := os.Stat(out); err == nil && info.IsDir() {
		return filepath.Join(out, name)
	}
	return filepath.Join(out, name)
}

func execProgram(path string, stdout io.Writer, stderr io.Writer) int {
	return execProgramInDir(path, "", stdout, stderr)
}

func execProgramInDir(path, workDir string, stdout, stderr io.Writer, args ...string) int {
	return runproc.Native(path, workDir, stdout, stderr, args...)
}

type wasiRunner struct {
	Name   string
	Path   string
	Helper string
}

func (cli cliInvocation) discoverWASIRunner(repoRoot string) (wasiRunner, error) {
	if runner, err := cli.deps.commandLookPath("wasmtime"); err == nil {
		return wasiRunner{Name: "wasmtime", Path: runner}, nil
	}
	node, err := cli.deps.commandLookPath("node")
	if err != nil {
		return wasiRunner{}, fmt.Errorf(
			"cannot run target wasm32-wasi: missing WASI runner: need wasmtime or node",
		)
	}
	if repoRoot == "" {
		if root, rootErr := findRepoRoot(); rootErr == nil {
			repoRoot = root
		}
	}
	helper := filepath.Join(repoRoot, "scripts", "tools", "wasi_run_module.mjs")
	if repoRoot == "" || !fileExists(helper) {
		return wasiRunner{}, fmt.Errorf(
			"cannot run target wasm32-wasi: missing WASI runner: " +
				"Node needs scripts/tools/wasi_run_module.mjs",
		)
	}
	return wasiRunner{Name: "node-wasi", Path: node, Helper: helper}, nil
}

func (cli cliInvocation) discoverWebRunner() (string, error) {
	var probeFailure string
	for _, candidate := range []string{"chromium", "chromium-browser", "google-chrome", "chrome"} {
		if runner, err := cli.deps.commandLookPath(candidate); err == nil {
			if err := cli.deps.webRunnerProbe(runner); err != nil {
				probeFailure = fmt.Sprintf("%s failed headless probe: %v", runner, err)
				continue
			}
			return runner, nil
		}
	}
	if probeFailure != "" {
		return "", fmt.Errorf(
			"cannot run target wasm32-web: browser runner unavailable: %s",
			probeFailure,
		)
	}
	return "", fmt.Errorf(
		("cannot run target wasm32-web: browser runner unavailable; " +
			"searched: chromium, chromium-browser, google-chrome, chrome"),
	)
}

// surfaceBrowserGPUFlags keeps the production browser runner capable of
// exercising the lazy WebGPU path. Headless Chromium otherwise exposes no
// adapter on some release channels even when WebGPU is implemented.
func surfaceBrowserGPUFlags() []string {
	return []string{"--enable-unsafe-webgpu"}
}

type webRuntimeRunner struct {
	Name   string
	Path   string
	Helper string
}

func (cli cliInvocation) discoverWebRuntimeRunner(repoRoot string) (webRuntimeRunner, error) {
	node, err := cli.deps.commandLookPath("node")
	if err != nil {
		return webRuntimeRunner{}, fmt.Errorf(
			"cannot run target wasm32-web: missing web runtime runner: need node",
		)
	}
	if repoRoot == "" {
		if root, rootErr := findRepoRoot(); rootErr == nil {
			repoRoot = root
		}
	}
	helper := filepath.Join(repoRoot, "scripts", "tools", "web_run_module.mjs")
	if repoRoot == "" || !fileExists(helper) {
		return webRuntimeRunner{}, fmt.Errorf(
			"cannot run target wasm32-web: missing web node helper scripts/tools/web_run_module.mjs",
		)
	}
	return webRuntimeRunner{Name: "node-web", Path: node, Helper: helper}, nil
}

func probeWebRunner(runner string) error {
	return probeWebRunnerWithTimeout(runner, 10*time.Second, time.NewTimer)
}

func probeWebRunnerWithTimeout(
	runner string, timeout time.Duration, startTimer func(time.Duration) *time.Timer,
) error {
	profileDir, err := os.MkdirTemp("", "tetra-chromium-probe-")
	if err != nil {
		return fmt.Errorf("create isolated browser probe profile: %w", err)
	}
	defer os.RemoveAll(profileDir)
	cmd := exec.Command(
		runner,
		"--headless",
		"--no-sandbox",
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--disable-crash-reporter",
		"--disable-breakpad",
		"--user-data-dir="+profileDir,
		"--dump-dom",
		"about:blank",
	)
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	configureWebProbeProcess(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	timer := startTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	case <-timer.C:
		_ = terminateWebProbeProcess(cmd)
		<-done
		return fmt.Errorf("headless probe timed out after %s", timeout)
	}
}

func (cli cliInvocation) execWASMProgram(
	path string, stdout, stderr io.Writer, args ...string,
) (int, error) {
	runner, err := cli.discoverWASIRunner("")
	if err != nil {
		return 0, err
	}
	return execWASMProgramWithRunner(path, runner, stdout, stderr, args...)
}

func execWASMProgramWithRunner(
	path string,
	runner wasiRunner,
	stdout io.Writer,
	stderr io.Writer,
	args ...string,
) (int, error) {
	return runproc.WASI(path, runner.Name, runner.Path, runner.Helper, stdout, stderr, args...)
}

func (cli cliInvocation) execWebProgram(
	path string, stdout, stderr io.Writer,
) (int, error) {
	runner, err := cli.discoverWebRunner()
	if err != nil {
		return 0, err
	}
	return cli.execWebProgramWithBrowserRunner(path, runner, stdout, stderr)
}

func execWebProgramWithRunner(
	path string,
	runner webRuntimeRunner,
	stdout io.Writer,
	stderr io.Writer,
) (int, error) {
	args := []string{runner.Helper, path}
	if runner.Name == "node-web" {
		args = append([]string{"--no-warnings"}, args...)
	}
	cmd := exec.Command(runner.Path, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), nil
		}
		return 0, err
	}
	if cmd.ProcessState == nil {
		return 0, nil
	}
	return cmd.ProcessState.ExitCode(), nil
}

func (cli cliInvocation) execWebProgramWithBrowserRunner(
	path string,
	runner string,
	stdout io.Writer,
	stderr io.Writer,
) (int, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(absPath)
	wasmFile := filepath.Base(absPath)
	loaderFile := strings.TrimSuffix(wasmFile, filepath.Ext(wasmFile)) + ".mjs"
	if !fileExists(filepath.Join(dir, loaderFile)) {
		return 0, fmt.Errorf(
			"cannot run target wasm32-web: missing web loader %s",
			filepath.Join(dir, loaderFile),
		)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, err
	}
	runnerHTML := filepath.Join(dir, ".tetra-web-runner.html")
	html := fmt.Sprintf(`<!doctype html>
<html>
  <body>
    <pre id="result">pending</pre>
    <script>
      const el = document.getElementById('result');
      el.textContent = 'started';
      globalThis.__tetraBrowserEvidence = { presents: 0, frameMetrics: [], profiles: [] };
      import('./%s').then(async ({ runTetra }) => {
        const code = await runTetra(new URL('./%s', document.baseURI), {
          onPresent() { globalThis.__tetraBrowserEvidence.presents++; },
          frameMetricsSink(handle, metrics) { globalThis.__tetraBrowserEvidence.frameMetrics.push({ handle: handle | 0, ...metrics }); },
          profileSink(values) { globalThis.__tetraBrowserEvidence.profiles.push(values); },
        });
        el.textContent = 'exit:' + (code | 0);
      }).catch(err => {
        el.textContent = 'error:' + String(err && err.message ? err.message : err);
      });
    </script>
  </body>
</html>
`, loaderFile, wasmFile)
	if err := os.WriteFile(runnerHTML, []byte(html), 0o644); err != nil {
		return 0, err
	}
	defer os.Remove(runnerHTML)

	server := exec.Command(
		"python3",
		"-m",
		"http.server",
		strconv.Itoa(port),
		"--bind",
		"127.0.0.1",
		"--directory",
		dir,
	)
	server.Stdout = io.Discard
	server.Stderr = io.Discard
	if err := server.Start(); err != nil {
		return 0, fmt.Errorf("cannot run target wasm32-web: start local HTTP server: %w", err)
	}
	defer func() {
		if server.Process != nil {
			_ = server.Process.Kill()
			_, _ = server.Process.Wait()
		}
	}()
	time.Sleep(300 * time.Millisecond)

	url := fmt.Sprintf("http://127.0.0.1:%d/%s", port, filepath.Base(runnerHTML))
	browserArgs := append([]string{}, surfaceBrowserGPUFlags()...)
	browserArgs = append(browserArgs, "--headless")
	browserArgs = append(browserArgs,
		"--no-sandbox",
		"--virtual-time-budget=12000",
		"--dump-dom",
		url,
	)
	cmd := exec.Command(runner, browserArgs...)
	var dom bytes.Buffer
	cmd.Stdout = &dom
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("cannot run target wasm32-web: browser runner failed: %w", err)
	}
	result := extractWebRunnerResult(dom.String())
	if strings.HasPrefix(result, "exit:") {
		code, err := strconv.Atoi(strings.TrimPrefix(result, "exit:"))
		if err != nil {
			return 0, fmt.Errorf(
				"cannot run target wasm32-web: invalid browser exit result %q",
				result,
			)
		}
		return code & 0xff, nil
	}
	if strings.HasPrefix(result, "error:") {
		return 1, fmt.Errorf(
			"cannot run target wasm32-web: %s",
			strings.TrimPrefix(result, "error:"),
		)
	}
	if result == "pending" || result == "started" {
		asyncResult, asyncErr := cli.pollWebRunnerResultWithCDP(runner, url, "", stderr)
		if asyncErr != nil {
			return 1, fmt.Errorf("cannot run target wasm32-web: %w", asyncErr)
		}
		if strings.HasPrefix(asyncResult, "exit:") {
			code, parseErr := strconv.Atoi(strings.TrimPrefix(asyncResult, "exit:"))
			if parseErr != nil {
				return 1, fmt.Errorf("cannot run target wasm32-web: invalid async browser exit result %q", asyncResult)
			}
			return code & 0xff, nil
		}
		return 1, fmt.Errorf("cannot run target wasm32-web: %s", strings.TrimPrefix(asyncResult, "error:"))
	}
	domDiagnostic := dom.String()
	if len(domDiagnostic) > 2048 {
		domDiagnostic = domDiagnostic[:2048] + "..."
	}
	return 1, fmt.Errorf("cannot run target wasm32-web: browser did not report an exit result; DOM=%q", domDiagnostic)
}

func (cli cliInvocation) execWebProgramWithBrowserScenario(
	path, runner, scenario string, stderr io.Writer,
) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(absPath)
	wasmFile := filepath.Base(absPath)
	loaderFile := strings.TrimSuffix(wasmFile, filepath.Ext(wasmFile)) + ".mjs"
	if !fileExists(filepath.Join(dir, loaderFile)) {
		return "", fmt.Errorf("missing web loader %s", filepath.Join(dir, loaderFile))
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return "", err
	}
	controlledWebGPUPrelude := ""
	enableWebGPU := scenario == "studio-webgpu-controlled" || scenario == "studio-webgpu-real"
	if scenario == "studio-webgpu-controlled" {
		controlledWebGPUPrelude = `
globalThis.__tetraControlledWebGPU={submissions:0,draws:0,lastVertexCount:0,cpuPresents:0,states:[],diagnostics:[],shaderCode:'',destroyedBuffers:0};
{
  const controlled=globalThis.__tetraControlledWebGPU;
  const originalPutImageData=CanvasRenderingContext2D.prototype.putImageData;
  CanvasRenderingContext2D.prototype.putImageData=function(...args){controlled.cpuPresents++; return originalPutImageData.apply(this,args);};
  const pendingLoss=new Promise(() => {});
  const device={
    lost:pendingLoss,
    createShaderModule(descriptor){controlled.shaderCode+='\n'+String(descriptor&&descriptor.code||''); return {descriptor};},
    createRenderPipeline(){return {getBindGroupLayout(){return {};}};},
    createBuffer(descriptor){return {descriptor,destroy(){controlled.destroyedBuffers++;}};},
    createTexture(descriptor){return {descriptor,createView(){return {descriptor};},destroy(){}};},
    createSampler(descriptor){return {descriptor};},
    createBindGroup(descriptor){return {descriptor};},
    createCommandEncoder(){return {
      beginRenderPass(){return {setPipeline(){},setBindGroup(){},setVertexBuffer(){},draw(){controlled.draws++;},end(){}};},
      finish(){return {};}
    };},
    queue:{writeBuffer(buffer,offset,data){if(buffer&&buffer.descriptor&&buffer.descriptor.label==='tetra-surface-webgpu-vertices') controlled.lastVertexCount=(data.byteLength/72)|0;},submit(){controlled.submissions++;}}
  };
  const gpu={
    async requestAdapter(){return {async requestDevice(){return device;}};},
    getPreferredCanvasFormat(){return 'bgra8unorm';}
  };
  Object.defineProperty(globalThis.navigator,'gpu',{configurable:true,value:gpu});
  Object.defineProperty(globalThis,'GPUBufferUsage',{configurable:true,value:{COPY_DST:8,VERTEX:32,STORAGE:128}});
  Object.defineProperty(globalThis,'GPUTextureUsage',{configurable:true,value:{TEXTURE_BINDING:4,RENDER_ATTACHMENT:16}});
  const originalGetContext=HTMLCanvasElement.prototype.getContext;
  HTMLCanvasElement.prototype.getContext=function(kind,...args){
    if(kind==='webgpu') return {configure(){},getCurrentTexture(){return {createView(){return {};}};}};
    return originalGetContext.call(this,kind,...args);
  };
}
`
	} else if scenario == "studio-webgpu-real" {
		controlledWebGPUPrelude = `
globalThis.__tetraRealWebGPU={states:[],diagnostics:[],cpuPresents:0,deviceRequested:false,device:null,releaseDevice:null,lastTexture:null,format:'',usage:0,width:0,height:0,submissions:0,readbackPromise:null};
{
  const real=globalThis.__tetraRealWebGPU;
  const originalPutImageData=CanvasRenderingContext2D.prototype.putImageData;
  CanvasRenderingContext2D.prototype.putImageData=function(...args){real.cpuPresents++; return originalPutImageData.apply(this,args);};
  if(globalThis.GPUAdapter&&GPUAdapter.prototype.requestDevice){
    const nativeRequestDevice=GPUAdapter.prototype.requestDevice;
    Object.defineProperty(GPUAdapter.prototype,'requestDevice',{configurable:true,value:async function(descriptor){
      real.deviceRequested=true;
      const device=await nativeRequestDevice.call(this,descriptor);
      real.device=device;
      device.addEventListener('uncapturederror',event=>real.diagnostics.push(String(event&&event.error&&event.error.message||'uncaptured WebGPU error')));
      await new Promise(resolve=>{real.releaseDevice=resolve;});
      return device;
    }});
  } else real.diagnostics.push('GPUAdapter.requestDevice unavailable');
  if(globalThis.GPUQueue&&GPUQueue.prototype.submit){
    const nativeSubmit=GPUQueue.prototype.submit;
    Object.defineProperty(GPUQueue.prototype,'submit',{configurable:true,value:function(commands){
      real.submissions++;
      const submitted=nativeSubmit.call(this,commands);
      if(real.device&&real.lastTexture&&real.width>0&&real.height>0&&(real.usage&GPUTextureUsage.COPY_SRC)){
        try{
          const bytesPerRow=(real.width*4+255)&~255;
          const buffer=real.device.createBuffer({size:bytesPerRow*real.height,usage:GPUBufferUsage.COPY_DST|GPUBufferUsage.MAP_READ});
          const encoder=real.device.createCommandEncoder();
          encoder.copyTextureToBuffer({texture:real.lastTexture},{buffer,bytesPerRow},{width:real.width,height:real.height,depthOrArrayLayers:1});
          nativeSubmit.call(this,[encoder.finish()]);
          const width=real.width,height=real.height,format=real.format;
          real.readbackPromise=buffer.mapAsync(GPUMapMode.READ).then(()=>{
            const mapped=new Uint8Array(buffer.getMappedRange()),pixels=new Uint8Array(width*height*4);
            for(let y=0;y<height;y++) pixels.set(mapped.subarray(y*bytesPerRow,y*bytesPerRow+width*4),y*width*4);
            buffer.unmap(); buffer.destroy();
            return {width,height,format,pixels};
          },error=>{try{buffer.destroy();}catch(_){} real.diagnostics.push(String(error&&error.message||error)); return null;});
        }catch(error){real.diagnostics.push(String(error&&error.message||error));}
      }
      return submitted;
    }});
  }
  const originalGetContext=HTMLCanvasElement.prototype.getContext;
  HTMLCanvasElement.prototype.getContext=function(kind,...args){
    const context=originalGetContext.call(this,kind,...args);
    if(kind!=='webgpu'||!context) return context;
    const gpuCanvas=this;
    return {
      configure(configuration){real.format=String(configuration&&configuration.format||''); real.usage=Number(configuration&&configuration.usage||0); real.width=gpuCanvas.width|0; real.height=gpuCanvas.height|0; return context.configure(configuration);},
      getCurrentTexture(){real.lastTexture=context.getCurrentTexture(); return real.lastTexture;}
    };
  };
}
`
	}
	runnerHTML := filepath.Join(dir, ".tetra-web-scenario-runner.html")
	html := fmt.Sprintf(`<!doctype html><html><head><style>html,body{margin:0;width:100%%;height:100%%;overflow:hidden}canvas{outline:none}</style></head><body><pre id="result">pending</pre><script>
const el=document.getElementById('result'); el.textContent='started';
globalThis.__tetraBrowserEvidence={presents:0,frameMetrics:[],profiles:[],applicationSteps:[]};
%s
import('./%s').then(async ({runTetra}) => {
  const code=await runTetra(new URL('./%s',document.baseURI),{
    enableWebGPU:%t,
    onPresent(){globalThis.__tetraBrowserEvidence.presents++;},
    frameMetricsSink(handle,metrics){globalThis.__tetraBrowserEvidence.frameMetrics.push({handle:handle|0,...metrics});},
    profileSink(values){globalThis.__tetraBrowserEvidence.profiles.push(values);},
    gpuStateSink(value){const controlled=globalThis.__tetraControlledWebGPU; if(controlled){controlled.states.push(String(value&&value.state||'')); controlled.diagnostics.push(String(value&&value.diagnostic||''));} const real=globalThis.__tetraRealWebGPU; if(real){real.states.push(String(value&&value.state||'')); real.diagnostics.push(String(value&&value.diagnostic||''));}},
    onApplicationStep(status){globalThis.__tetraBrowserEvidence.applicationSteps.push(status|0);}
  }); el.textContent='exit:'+(code|0);
}).catch(err => {el.textContent='error:'+String(err&&err.message?err.message:err);});
</script></body></html>
`, controlledWebGPUPrelude, loaderFile, wasmFile, enableWebGPU)
	if err := os.WriteFile(runnerHTML, []byte(html), 0o644); err != nil {
		return "", err
	}
	defer os.Remove(runnerHTML)
	server := exec.Command("python3", "-m", "http.server", strconv.Itoa(port), "--bind", "127.0.0.1", "--directory", dir)
	server.Stdout, server.Stderr = io.Discard, io.Discard
	if err := server.Start(); err != nil {
		return "", err
	}
	defer func() {
		if server.Process != nil {
			_ = server.Process.Kill()
			_, _ = server.Process.Wait()
		}
	}()
	time.Sleep(300 * time.Millisecond)
	pageURL := fmt.Sprintf("http://127.0.0.1:%d/%s", port, filepath.Base(runnerHTML))
	return cli.pollWebRunnerResultWithCDP(runner, pageURL, scenario, stderr)
}

func (cli cliInvocation) pollWebRunnerResultWithCDP(
	runner, pageURL, scenario string, stderr io.Writer,
) (string, error) {
	node, err := cli.deps.commandLookPath("node")
	if err != nil {
		return "", errors.New("async browser completion requires the compiler-owned Node CDP helper")
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		return "", err
	}
	helper := filepath.Join(repoRoot, "scripts", "tools", "chromium_wait_result.mjs")
	if !fileExists(helper) {
		return "", fmt.Errorf("missing compiler-owned CDP helper %s", helper)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	debugPort := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return "", err
	}
	profileDir, err := os.MkdirTemp("", "tetra-chromium-profile-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(profileDir)
	browserArgs := append([]string{}, surfaceBrowserGPUFlags()...)
	if scenario == "studio-webgpu-real" {
		browserArgs = append(browserArgs, "--ozone-platform=wayland", "--enable-logging=stderr")
	} else {
		browserArgs = append(browserArgs, "--headless")
	}
	browserArgs = append(browserArgs,
		"--disable-dev-shm-usage", "--no-sandbox",
		"--window-size=800,600", "--force-device-scale-factor=1",
		"--remote-debugging-port="+strconv.Itoa(debugPort), "--user-data-dir="+profileDir, "about:blank",
	)
	browser := exec.Command(runner, browserArgs...)
	browser.Stdout = io.Discard
	var browserDiagnostics bytes.Buffer
	browser.Stderr = &browserDiagnostics
	if err := browser.Start(); err != nil {
		return "", err
	}
	defer func() {
		if browser.Process != nil {
			_ = browser.Process.Kill()
			_, _ = browser.Process.Wait()
		}
	}()
	type target struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	endpoint := ""
	for endpoint == "" && time.Now().Before(deadline) {
		response, requestErr := client.Get("http://127.0.0.1:" + strconv.Itoa(debugPort) + "/json/list")
		if requestErr == nil {
			var targets []target
			responseRaw, readErr := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
			_ = response.Body.Close()
			decodeErr := readErr
			if decodeErr == nil && len(responseRaw) > 1<<20 {
				decodeErr = fmt.Errorf("Chromium target response exceeds 1 MiB")
			}
			if decodeErr == nil {
				decodeErr = strictjson.DecodeExtensible(
					responseRaw,
					&targets,
					strictjson.DefaultLimits(),
				)
			}
			if decodeErr == nil {
				for _, candidate := range targets {
					if candidate.Type == "page" && candidate.WebSocketDebuggerURL != "" && candidate.URL == "about:blank" {
						endpoint = candidate.WebSocketDebuggerURL
						break
					}
				}
			}
		}
		if endpoint == "" {
			time.Sleep(25 * time.Millisecond)
		}
	}
	if endpoint == "" {
		return "", fmt.Errorf("Chromium CDP page target did not become ready: %s", strings.TrimSpace(browserDiagnostics.String()))
	}
	waiter := exec.Command(node, "--no-warnings", helper, endpoint, "12000", scenario, pageURL)
	var output bytes.Buffer
	waiter.Stdout = &output
	waiter.Stderr = stderr
	if err := waiter.Run(); err != nil {
		return "", fmt.Errorf("Chromium CDP result polling failed: %w", err)
	}
	if scenario == "studio-webgpu-real" && browserDiagnostics.Len() > 0 && stderr != nil {
		_, _ = io.WriteString(stderr, browserDiagnostics.String())
	}
	return strings.TrimSpace(output.String()), nil
}

func extractWebRunnerResult(dom string) string {
	re := regexp.MustCompile(`<pre id="result">([^<]*)</pre>`)
	m := re.FindStringSubmatch(dom)
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return findRepoRootFrom(dir)
}

func findRepoRootFrom(dir string) (string, error) {
	for {
		if fileExists(filepath.Join(dir, "go.work")) && fileExists(filepath.Join(dir, "examples")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find repository root")
		}
		dir = parent
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func gitHead(root string) string {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func writeDiagnostic(w io.Writer, mode string, err error) {
	if outputformat.Structured(mode) {
		writeDiagnosticObject(w, mode, compiler.DiagnosticFromError(err))
		return
	}
	fmt.Fprintln(w, err)
}

func writeDiagnosticWithHint(w io.Writer, mode string, message string, hint string) {
	if outputformat.Structured(mode) {
		writeDiagnosticObject(w, mode, compiler.Diagnostic{
			Code:     compiler.DiagnosticCodeParse,
			Message:  message,
			Severity: "error",
			Hint:     hint,
		})
		return
	}
	fmt.Fprintln(w, message)
}

func writeTargetRuntimeDiagnostic(w io.Writer, mode string, message string) {
	if outputformat.Structured(mode) {
		writeDiagnosticObject(w, mode, compiler.Diagnostic{
			Code:     compiler.DiagnosticCodeTargetRuntime,
			Message:  message,
			Severity: "error",
		})
		return
	}
	fmt.Fprintln(w, message)
}

func parseBuildTargetOrReport(
	rawTarget string,
	diagnosticsMode string,
	stderr io.Writer,
) (ctarget.Target, bool) {
	tgt, err := ctarget.Parse(rawTarget)
	if err == nil {
		return tgt, true
	}
	if targetErr, ok := err.(ctarget.UnsupportedTargetError); ok {
		msg := fmt.Sprintf(
			"unsupported target: %s; supported targets: %s; build-only targets: %s",
			targetErr.Triple,
			strings.Join(ctarget.SupportedTriples(), ", "),
			strings.Join(ctarget.BuildOnlyTriples(), ", "),
		)
		writeDiagnosticWithHint(
			stderr,
			diagnosticsMode,
			msg,
			"run `tetra targets` to list valid targets",
		)
		return ctarget.Target{}, false
	}
	writeDiagnostic(stderr, diagnosticsMode, err)
	return ctarget.Target{}, false
}

func writeValidationDiagnostic(w io.Writer, mode string, message string) {
	writeDiagnostic(w, mode, fmt.Errorf("%s", message))
}

func validateDiagnosticsMode(w io.Writer, mode string) bool {
	if mode == "text" || outputformat.Structured(mode) {
		return true
	}
	fmt.Fprintln(w, "unsupported --diagnostics format")
	return false
}

func writeDiagnosticObject(w io.Writer, mode string, diag compiler.Diagnostic) {
	if err := outputformat.WriteStructured(w, mode, diag); err != nil {
		fmt.Fprintln(w, err)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: tetra <command> [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "core workflow:")
	fmt.Fprintln(w, "  check    validate source without emitting artifacts")
	fmt.Fprintln(w, "  build    validate source and emit or link artifacts")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "tooling commands:")
	fmt.Fprintln(w, "  version targets features formats doctor actor-net project workspace new")
	fmt.Fprintln(w, "  run smoke surface fmt test bench doc inspect interface clean eco lsp")
	fmt.Fprintln(w, "  add remove update")
}
