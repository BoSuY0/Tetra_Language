package buildapi

import (
	"fmt"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/opt/optlevel"
)

// MemoryRuntimePolicy selects the memory runtime for an executable build.
// Auto is the zero value so callers that omit the policy use the bounded
// target and product classifier. Legacy preserves the previous build path.
type MemoryRuntimePolicy uint8

const (
	MemoryRuntimeAuto MemoryRuntimePolicy = iota
	MemoryRuntimeLegacy
	MemoryRuntimeV2
	MemoryRuntimeNone
)

type BuildOptions struct {
	// BoundUnits supplies a fresh world on each compiler pass. The checker
	// annotates declarations and resolves defaults in place.
	BoundUnits interface {
		BindUnits(string) (*module.World, error)
	} `json:"-"`
	Jobs                             int
	IslandsDebug                     bool
	DebugInfo                        bool
	NativeFaultDiagnostics           bool // Internal Linux executable setting.
	Optimization                     optlevel.Level
	CPU                              string
	PGOGenerate                      string
	PGOUse                           string
	ReleaseOptimize                  bool
	SurfaceInspectorEnabled          bool
	Explain                          bool
	EmitPLIR                         bool
	EmitProof                        bool
	EmitAllocReport                  bool
	EmitBoundsReport                 bool
	EmitMemoryReport                 bool
	EmitRAMContractReport            bool
	EmitCompilerPhaseReport          bool
	EmitRuntimeHeapTelemetry         bool
	RuntimeHeapTelemetryActorDomains bool
	OwnedAllocDropLowering           bool
	PhysicalOwnerTokenABI            bool
	MemoryRuntimePolicy              MemoryRuntimePolicy
	// MemoryRuntimeV2 remains an explicit positive choice for existing callers.
	// It must not be combined with MemoryRuntimeLegacy.
	MemoryRuntimeV2 bool
	// InheritedMemoryCallABIV3 is an internal-only compiler experiment. It is
	// intentionally separate from MemoryRuntimeV2 so existing builds retain v2.
	InheritedMemoryCallABIV3                         bool
	CompilerPhaseReportPath                          string
	RuntimeHeapTelemetryDir                          string
	RuntimeHeapTelemetryProgram                      string
	RuntimeHeapTelemetryMain                         string
	FailIfHeap                                       bool
	FailIfCopy                                       bool
	FailIfUnbounded                                  bool
	MemoryBudgetBytes                                int64
	RAMContractFile                                  string
	Emit                                             EmitMode
	NoPIE                                            bool
	Linker                                           string
	Libraries                                        []string
	LibraryPaths                                     []string
	NativeLinkObjects                                []string
	LinkerScript                                     string
	NoStdlib                                         bool
	Freestanding                                     bool
	NoRedZone                                        bool
	NoSSE                                            bool
	CodeModel                                        string
	KernelReturnThunk                                bool
	Runtime                                          RuntimeMode
	DeterministicClock                               bool
	ActorMailboxBytes                                int
	ActorMailboxDepth                                int
	ActorLimit                                       int
	ActorWorkers                                     int
	RuntimeObjectPath                                string
	TrustedRuntimeBundleID                           string
	UnsafeTrustedRuntimeBundleManifestPathForTesting string
	SurfaceHostRequired                              bool
	SurfaceHostDriver                                string
	SurfaceHostProtocol                              string
	SurfaceHostSocketPath                            string
	LinkObjectPaths                                  []string
	ProjectRoot                                      string
	Capsule                                          *module.Capsule `json:",omitempty"`
	SourceRoots                                      []string
	DependencyRoots                                  []module.ModuleRoot
	PrimaryModuleOverrides                           bool
	InterfaceOnly                                    bool
}

func (opt *BuildOptions) ResolveOptimization() error {
	if !opt.Optimization.Valid() {
		return fmt.Errorf("invalid optimization level %q", opt.Optimization)
	}
	opt.ReleaseOptimize = opt.Optimization.Effective(opt.ReleaseOptimize).ReleasePasses()
	return nil
}
