package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	KernelLinuxX64SubstrateSchemaV1   = "tetra.runtime.kernel-linux-x64-substrate.v1"
	SeccompCompilerProjectionSHA256V1 = "a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949" +
		"f6b8f7bbfc943f"
	TraceIsolationBundleSHA256V1 = "ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f" +
		"094435bf679c7c"
	LinuxX64SHSTKMaskV1 = uint32(2)
	LinuxX64IBTMaskV1   = uint32(1)
	LinuxEPERM          = 1
)

type StartupClassV1 string

const (
	StartupClassNativeTetraV1 StartupClassV1 = "NATIVE_TETRA"
	StartupClassSurfaceHostV1 StartupClassV1 = "SURFACE_HOST"
	StartupClassActorBrokerV1 StartupClassV1 = "ACTOR_BROKER"
)

type StartupPlanV1 struct {
	Class                 StartupClassV1
	EntrySymbol           string
	FirstCallSymbol       string
	EntryCode             []byte
	InitialStatusOffset   int
	EnableSHSTKOffset     int
	EnabledStatusOffset   int
	RDSSPOffset           int
	LockOffset            int
	LockedStatusOffset    int
	DisableProbeOffset    int
	EnableWRSSProbeOffset int
	FinalStatusOffset     int
	FinalRDSSPOffset      int
	FirstCallOffset       int
	EnvironmentPolicy     string
	ThreadPolicy          string
	RLimitStackBytes      uint64
	RequireCETSS          bool
	RequireIBT            bool
	AllowPassiveFallback  bool
	InitialStatus         uint64
	FinalStatus           uint64
	LockMask              uint64
	DisableSHSTKErrno     int
	EnableWRSSErrno       int
}

// StartupObservationV1 is the fail-closed record at the first ordinary CALL
// boundary. It separates machine observations from declared policy so the
// downstream provider cannot publish READY from a byte template alone.
type StartupObservationV1 struct {
	InitialRSP                    uint64
	Argc                          uint64
	EnvironmentRows               uint64
	MaximumStringBytes            uint64
	WalkedBytes                   uint64
	AuxPageSize                   uint64
	AuxPHDRCount                  uint32
	AuxPHNUMCount                 uint32
	AuxEntryCount                 uint32
	ImagePointersAuthenticated    bool
	EnvironmentPolicyValidated    bool
	CPUIDMaximumLeaf              uint32
	CETSS                         bool
	RequestedStackLimitBytes      uint64
	ObservedStackLimitBytes       uint64
	InitialStatus                 uint64
	EnabledStatus                 uint64
	LockedStatus                  uint64
	FinalStatus                   uint64
	EnableReturn                  int64
	LockReturn                    int64
	DisableSHSTKErrno             int
	EnableWRSSErrno               int
	InitialSSP                    uint64
	FinalSSP                      uint64
	MainShadowContext             runtimeabi.WorkerShadowContextV1
	PatchedRTLDNPTLAcknowledged   bool
	NoNewPrivsAcknowledged        bool
	BootstrapFilterAcknowledged   bool
	ATSysinfoEhdr                 uint64
	CallCountBeforeProof          uint32
	ReadyPublishedBeforeFirstCall bool
}

func ValidateStartupObservationV1(plan StartupPlanV1, observation StartupObservationV1) error {
	plans := StartupPlansV1()
	index := -1
	for candidateIndex := range plans {
		if plans[candidateIndex].Class == plan.Class {
			index = candidateIndex
			break
		}
	}
	if index < 0 {
		return fmt.Errorf("STARTUPOBS1001 unknown startup class %q", plan.Class)
	}
	plans[index] = plan
	if err := ValidateStartupPlansV1(plans); err != nil {
		return fmt.Errorf("STARTUPOBS1002 startup plan: %w", err)
	}
	if observation.InitialRSP == 0 || observation.InitialRSP&15 != 0 ||
		!observation.ImagePointersAuthenticated || !observation.EnvironmentPolicyValidated {
		return fmt.Errorf("STARTUPOBS1003 initial stack, image or environment validation failed")
	}
	if observation.CPUIDMaximumLeaf < 7 || !observation.CETSS {
		return fmt.Errorf("STARTUPOBS1004 CET_SS capability is absent")
	}
	if observation.InitialStatus != 0 || observation.EnabledStatus != 1 ||
		observation.LockedStatus != 1 || observation.FinalStatus != 1 ||
		observation.EnableReturn != 0 || observation.LockReturn != 0 ||
		observation.DisableSHSTKErrno != LinuxEPERM ||
		observation.EnableWRSSErrno != LinuxEPERM {
		return fmt.Errorf("STARTUPOBS1005 SHSTK enable, lock or mutation proof failed")
	}
	if observation.InitialSSP < uint64(1)<<32 || observation.InitialSSP&7 != 0 ||
		observation.FinalSSP != observation.InitialSSP {
		return fmt.Errorf("STARTUPOBS1006 SSP geometry or post-lock stability failed")
	}
	if observation.CallCountBeforeProof != 0 || observation.ReadyPublishedBeforeFirstCall {
		return fmt.Errorf("STARTUPOBS1007 CALL or READY crossed the startup proof boundary")
	}
	switch plan.Class {
	case StartupClassNativeTetraV1:
		if observation.Argc > 4096 || observation.EnvironmentRows > 256 ||
			observation.MaximumStringBytes > 65535 || observation.WalkedBytes > 1048576 ||
			observation.AuxPageSize != 4096 || observation.AuxPHDRCount != 1 ||
			observation.AuxPHNUMCount != 1 || observation.AuxEntryCount != 1 {
			return fmt.Errorf("STARTUPOBS1008 native stack or auxv closure failed")
		}
		if observation.RequestedStackLimitBytes != runtimeabi.KernelCPUStackBytesV1 ||
			observation.ObservedStackLimitBytes != runtimeabi.KernelCPUStackBytesV1 {
			return fmt.Errorf("STARTUPOBS1009 native RLIMIT_STACK is not exact")
		}
		row := observation.MainShadowContext
		if row.WorkerGeneration != 1 || row.ShadowExtent != runtimeabi.KernelCPUStackBytesV1 ||
			row.SavedSSP != observation.InitialSSP || row.RestoreTokenAddr != 0 ||
			runtimeabi.WorkerShadowStateV1(
				row.StateFlags,
			) != runtimeabi.WorkerShadowActiveNoTokenV1 {
			return fmt.Errorf("STARTUPOBS1010 native main WorkerShadow publication mismatch")
		}
		if err := runtimeabi.ValidateWorkerShadowContextV1(
			runtimeabi.WorkerShadowMainRowV1,
			row,
			observation.InitialSSP,
			0,
		); err != nil {
			return fmt.Errorf("STARTUPOBS1011 native main WorkerShadow: %w", err)
		}
	case StartupClassSurfaceHostV1:
		if observation.RequestedStackLimitBytes != 0 || observation.ObservedStackLimitBytes != 0 ||
			!observation.PatchedRTLDNPTLAcknowledged {
			return fmt.Errorf("STARTUPOBS1012 Host RTLD/NPTL startup closure failed")
		}
	case StartupClassActorBrokerV1:
		if observation.Argc != 1 || observation.EnvironmentRows != 0 ||
			observation.ATSysinfoEhdr != 0 ||
			observation.RequestedStackLimitBytes != 8*1024*1024 ||
			observation.ObservedStackLimitBytes != 8*1024*1024 ||
			!observation.NoNewPrivsAcknowledged || !observation.BootstrapFilterAcknowledged {
			return fmt.Errorf(
				"STARTUPOBS1013 broker vector, stack or bootstrap filter closure failed",
			)
		}
	default:
		return fmt.Errorf("STARTUPOBS1014 unsupported startup class %q", plan.Class)
	}
	return nil
}

func StartupPlansV1() []StartupPlanV1 {
	return []StartupPlanV1{
		startupPlanV1(StartupClassNativeTetraV1),
		startupPlanV1(StartupClassSurfaceHostV1),
		startupPlanV1(StartupClassActorBrokerV1),
	}
}

func ValidateStartupPlansV1(plans []StartupPlanV1) error {
	want := StartupPlansV1()
	if len(plans) != len(want) {
		return fmt.Errorf("STARTUP1001 startup class count = %d, want %d", len(plans), len(want))
	}
	entries := make(map[string]struct{}, len(plans))
	codes := make(map[[32]byte]struct{}, len(plans))
	for _, plan := range plans {
		if _, duplicate := entries[plan.EntrySymbol]; duplicate {
			return fmt.Errorf("STARTUP1006 shared startup entry %q", plan.EntrySymbol)
		}
		entries[plan.EntrySymbol] = struct{}{}
		digest := sha256.Sum256(plan.EntryCode)
		if _, duplicate := codes[digest]; duplicate {
			return fmt.Errorf("STARTUP1007 shared startup byte path")
		}
		codes[digest] = struct{}{}
	}
	for index, plan := range plans {
		canonical := want[index]
		if plan.Class != canonical.Class || plan.EntrySymbol != canonical.EntrySymbol ||
			plan.FirstCallSymbol != canonical.FirstCallSymbol ||
			plan.InitialStatusOffset != canonical.InitialStatusOffset ||
			plan.EnableSHSTKOffset != canonical.EnableSHSTKOffset ||
			plan.EnabledStatusOffset != canonical.EnabledStatusOffset ||
			plan.RDSSPOffset != canonical.RDSSPOffset ||
			plan.LockOffset != canonical.LockOffset ||
			plan.LockedStatusOffset != canonical.LockedStatusOffset ||
			plan.DisableProbeOffset != canonical.DisableProbeOffset ||
			plan.EnableWRSSProbeOffset != canonical.EnableWRSSProbeOffset ||
			plan.FinalStatusOffset != canonical.FinalStatusOffset ||
			plan.FinalRDSSPOffset != canonical.FinalRDSSPOffset ||
			plan.FirstCallOffset != canonical.FirstCallOffset ||
			plan.EnvironmentPolicy != canonical.EnvironmentPolicy ||
			plan.ThreadPolicy != canonical.ThreadPolicy ||
			plan.RLimitStackBytes != canonical.RLimitStackBytes ||
			!bytes.Equal(plan.EntryCode, canonical.EntryCode) {
			return fmt.Errorf("STARTUP1002 %s startup contract drift", canonical.Class)
		}
		if !plan.RequireCETSS || plan.RequireIBT || plan.AllowPassiveFallback ||
			plan.InitialStatus != 0 || plan.FinalStatus != 1 || plan.LockMask != 3 ||
			plan.DisableSHSTKErrno != LinuxEPERM || plan.EnableWRSSErrno != LinuxEPERM {
			if plan.AllowPassiveFallback {
				return fmt.Errorf("STARTUP1003 %s passive fallback is forbidden", plan.Class)
			}
			return fmt.Errorf("STARTUP1004 %s SHSTK/WRSS profile drift", plan.Class)
		}
		if plan.FirstCallOffset < 0 || plan.FirstCallOffset+5 != len(plan.EntryCode) ||
			plan.EntryCode[plan.FirstCallOffset] != 0xe8 {
			return fmt.Errorf("STARTUP1005 %s CALL/RET crosses the startup proof", plan.Class)
		}
		if err := validateLinuxX64ProofPrefixV1(plan.EntryCode, plan.FirstCallOffset); err != nil {
			return fmt.Errorf(
				"STARTUP1005 %s CALL/RET crosses the startup proof: %w",
				plan.Class,
				err,
			)
		}
		if !(plan.InitialStatusOffset < plan.EnableSHSTKOffset &&
			plan.EnableSHSTKOffset < plan.EnabledStatusOffset &&
			plan.EnabledStatusOffset < plan.RDSSPOffset &&
			plan.RDSSPOffset < plan.LockOffset &&
			plan.LockOffset < plan.LockedStatusOffset &&
			plan.LockedStatusOffset < plan.DisableProbeOffset &&
			plan.DisableProbeOffset < plan.EnableWRSSProbeOffset &&
			plan.EnableWRSSProbeOffset < plan.FinalStatusOffset &&
			plan.FinalStatusOffset < plan.FinalRDSSPOffset &&
			plan.FinalRDSSPOffset < plan.FirstCallOffset) {
			return fmt.Errorf("STARTUP1008 %s CET proof operations are reordered", plan.Class)
		}
	}
	return nil
}

// validateLinuxX64ProofPrefixV1 decodes the deliberately small instruction
// grammar used by the frozen startup and first-child templates. Checking only
// raw opcode bytes is unsound on x86 because an immediate or ModR/M byte may
// equal CALL (e8) or RET (c3). An instruction outside this call-free grammar is
// rejected rather than guessed.
func validateLinuxX64ProofPrefixV1(code []byte, boundary int) error {
	if boundary < 0 || boundary > len(code) {
		return fmt.Errorf("invalid proof boundary %d", boundary)
	}
	for offset := 0; offset < boundary; {
		rest := code[offset:boundary]
		width := 0
		switch {
		case hasInstructionPrefixV1(rest, 0x31, 0xed), // xor ebp,ebp
			hasInstructionPrefixV1(rest, 0x31, 0xc0), // xor eax,eax
			hasInstructionPrefixV1(rest, 0x31, 0xc9), // xor ecx,ecx
			hasInstructionPrefixV1(rest, 0x0f, 0xa2), // cpuid
			hasInstructionPrefixV1(rest, 0x0f, 0x05): // syscall
			width = 2
		case hasInstructionPrefixV1(rest, 0xfc): // cld
			width = 1
		case hasInstructionPrefixV1(rest, 0x45, 0x31, 0xed), // xor r13d,r13d
			hasInstructionPrefixV1(rest, 0x45, 0x31, 0xe4), // xor r12d,r12d
			hasInstructionPrefixV1(rest, 0x4d, 0x31, 0xff), // xor r15,r15
			hasInstructionPrefixV1(rest, 0x48, 0x89, 0xc3), // mov rbx,rax
			hasInstructionPrefixV1(rest, 0x4c, 0x89, 0xf6): // mov rsi,r14
			width = 3
		case hasInstructionPrefixV1(rest, 0xb8), // mov eax,imm32
			hasInstructionPrefixV1(rest, 0xbf), // mov edi,imm32
			hasInstructionPrefixV1(rest, 0xbe): // mov esi,imm32
			width = 5
		case hasInstructionPrefixV1(rest, 0xf3, 0x48, 0x0f, 0x1e, 0xc8), // rdsspq rax
			hasInstructionPrefixV1(rest, 0x4d, 0x8b, 0x7c, 0x24, 0x28): // mov r15,[r12+40]
			width = 5
		case hasInstructionPrefixV1(rest, 0x49, 0xc7, 0x45, 0x38): // movq imm32,56(r13)
			width = 8
		case hasInstructionPrefixV1(rest, 0x49, 0xb8): // movabs r8,imm64
			width = 10
		default:
			return fmt.Errorf("unsupported or control-transfer instruction at byte %d", offset)
		}
		if width > len(rest) {
			return fmt.Errorf("truncated instruction at byte %d", offset)
		}
		offset += width
	}
	return nil
}

func hasInstructionPrefixV1(code []byte, prefix ...byte) bool {
	return len(code) >= len(prefix) && bytes.Equal(code[:len(prefix)], prefix)
}

func startupPlanV1(class StartupClassV1) StartupPlanV1 {
	plan := StartupPlanV1{
		Class:                class,
		RequireCETSS:         true,
		InitialStatus:        0,
		FinalStatus:          1,
		LockMask:             3,
		DisableSHSTKErrno:    LinuxEPERM,
		EnableWRSSErrno:      LinuxEPERM,
		AllowPassiveFallback: false,
	}
	switch class {
	case StartupClassNativeTetraV1:
		plan.EntrySymbol = "_start"
		plan.FirstCallSymbol = "__tetra_kernel_init_v1"
		plan.EnvironmentPolicy = "CLOSED_NATIVE_PRODUCT_ENVIRONMENT"
		plan.ThreadPolicy = "RAW_CLONE3_ONLY"
		plan.RLimitStackBytes = 2 * 1024 * 1024
	case StartupClassSurfaceHostV1:
		plan.EntrySymbol = "_tetra_rtld_start_v1"
		plan.FirstCallSymbol = "_dl_start"
		plan.EnvironmentPolicy = "MANIFEST_FIXED_HOST_ENVIRONMENT"
		plan.ThreadPolicy = "PATCHED_STRICT_CET_NPTL"
	case StartupClassActorBrokerV1:
		plan.EntrySymbol = "tetra_broker_start_v1"
		plan.FirstCallSymbol = "__libc_start_main"
		plan.EnvironmentPolicy = "EMPTY_BROKER_ENVIRONMENT"
		plan.ThreadPolicy = "PATCHED_EXACT_CLONE3_NPTL"
		plan.RLimitStackBytes = 8 * 1024 * 1024
	default:
		return plan
	}
	startupEntryCodeV1(&plan)
	return plan
}

func startupEntryCodeV1(plan *StartupPlanV1) {
	var code []byte
	switch plan.Class {
	case StartupClassNativeTetraV1:
		code = append(code, 0x31, 0xed, 0xfc) // xor ebp,ebp; cld
	case StartupClassSurfaceHostV1:
		code = append(code, 0x45, 0x31, 0xed, 0xfc) // xor r13d,r13d; cld
	case StartupClassActorBrokerV1:
		code = append(code, 0x45, 0x31, 0xe4, 0xfc) // xor r12d,r12d; cld
	}
	// CPUID(0), CPUID(7,0). The V1-041 provider patches the local fatal
	// branches and data addresses while preserving this call-free prefix.
	code = append(code,
		0x31, 0xc0, 0x0f, 0xa2,
		0xb8, 0x07, 0x00, 0x00, 0x00, 0x31, 0xc9, 0x0f, 0xa2,
	)
	if plan.RLimitStackBytes != 0 {
		code = append(code, 0x49, 0xb8)
		var raw [8]byte
		binary.LittleEndian.PutUint64(raw[:], plan.RLimitStackBytes)
		code = append(code, raw[:]...)
		code = append(code, 0xb8, 0x2e, 0x01, 0x00, 0x00, 0x0f, 0x05) // prlimit64
	}
	plan.InitialStatusOffset = appendArchPrctlV1(&code, 0x5005, true, 0)
	plan.EnableSHSTKOffset = appendArchPrctlV1(&code, 0x5001, false, 1)
	plan.EnabledStatusOffset = appendArchPrctlV1(&code, 0x5005, true, 0)
	plan.RDSSPOffset = len(code)
	code = append(code, 0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	plan.LockOffset = appendArchPrctlV1(&code, 0x5003, false, 3)
	plan.LockedStatusOffset = appendArchPrctlV1(&code, 0x5005, true, 0)
	plan.DisableProbeOffset = appendArchPrctlV1(&code, 0x5002, false, 1)
	plan.EnableWRSSProbeOffset = appendArchPrctlV1(&code, 0x5001, false, 2)
	plan.FinalStatusOffset = appendArchPrctlV1(&code, 0x5005, true, 0)
	plan.FinalRDSSPOffset = len(code)
	code = append(code, 0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	plan.FirstCallOffset = len(code)
	code = append(code, 0xe8, 0x00, 0x00, 0x00, 0x00)
	plan.EntryCode = code
}

type SelectedELFClassV1 string

const (
	SelectedELFCodeExactV1       SelectedELFClassV1 = "CODE_EXACT_SHSTK"
	SelectedELFCodeCETSupersetV1 SelectedELFClassV1 = "CODE_STRICT_CET_SUPERSET"
	SelectedELFDataOnlyV1        SelectedELFClassV1 = "DATA_ONLY"
)

type SelectedELFInputV1 struct {
	ID                      string
	Class                   SelectedELFClassV1
	ExecutableSection       bool
	HasIFUNC                bool
	HasExecutableRelocation bool
	HasConstructor          bool
	PropertyNotes           [][]byte
}

func GNUPropertyNoteV1(mask uint32) ([]byte, error) {
	if mask != LinuxX64SHSTKMaskV1 && mask != LinuxX64SHSTKMaskV1|LinuxX64IBTMaskV1 {
		return nil, fmt.Errorf("ELFPROPERTY1001 unsupported x86 feature mask %#x", mask)
	}
	note := make([]byte, 32)
	binary.LittleEndian.PutUint32(note[0:4], 4)
	binary.LittleEndian.PutUint32(note[4:8], 16)
	binary.LittleEndian.PutUint32(note[8:12], 5)
	copy(note[12:16], []byte{'G', 'N', 'U', 0})
	binary.LittleEndian.PutUint32(note[16:20], 0xc0000002)
	binary.LittleEndian.PutUint32(note[20:24], 4)
	binary.LittleEndian.PutUint32(note[24:28], mask)
	return note, nil
}

func ParseGNUPropertyNoteV1(note []byte) (uint32, error) {
	if len(note) != 32 || binary.LittleEndian.Uint32(note[0:4]) != 4 ||
		binary.LittleEndian.Uint32(note[4:8]) != 16 ||
		binary.LittleEndian.Uint32(note[8:12]) != 5 ||
		!bytes.Equal(note[12:16], []byte{'G', 'N', 'U', 0}) ||
		binary.LittleEndian.Uint32(note[16:20]) != 0xc0000002 ||
		binary.LittleEndian.Uint32(note[20:24]) != 4 ||
		binary.LittleEndian.Uint32(note[28:32]) != 0 {
		return 0, fmt.Errorf("ELFPROPERTY1002 malformed or conflicting GNU property note")
	}
	mask := binary.LittleEndian.Uint32(note[24:28])
	if mask != LinuxX64SHSTKMaskV1 && mask != LinuxX64SHSTKMaskV1|LinuxX64IBTMaskV1 {
		return 0, fmt.Errorf("ELFPROPERTY1003 unsupported x86 feature mask %#x", mask)
	}
	return mask, nil
}

func ValidateSelectedELFClosureV1(inputs []SelectedELFInputV1, finalNote []byte) error {
	if len(inputs) == 0 {
		return fmt.Errorf("ELFPROPERTY1004 selected input closure is empty")
	}
	seen := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		if input.ID == "" {
			return fmt.Errorf("ELFPROPERTY1005 selected input has an empty identity")
		}
		if _, duplicate := seen[input.ID]; duplicate {
			return fmt.Errorf("ELFPROPERTY1006 duplicate selected input %q", input.ID)
		}
		seen[input.ID] = struct{}{}
		switch input.Class {
		case SelectedELFDataOnlyV1:
			if input.ExecutableSection || input.HasIFUNC || input.HasExecutableRelocation ||
				input.HasConstructor || len(input.PropertyNotes) != 0 {
				return fmt.Errorf(
					"ELFPROPERTY1007 DATA_ONLY input %q contributes executable behavior",
					input.ID,
				)
			}
		case SelectedELFCodeExactV1, SelectedELFCodeCETSupersetV1:
			if !input.ExecutableSection || len(input.PropertyNotes) != 1 {
				return fmt.Errorf(
					"ELFPROPERTY1008 Code input %q lacks one exact property",
					input.ID,
				)
			}
			mask, err := ParseGNUPropertyNoteV1(input.PropertyNotes[0])
			if err != nil {
				return fmt.Errorf("ELFPROPERTY1009 Code input %q: %w", input.ID, err)
			}
			if input.Class == SelectedELFCodeExactV1 && mask != LinuxX64SHSTKMaskV1 {
				return fmt.Errorf(
					"ELFPROPERTY1010 exact Code input %q has mask %#x",
					input.ID,
					mask,
				)
			}
		default:
			return fmt.Errorf("ELFPROPERTY1011 unclassified selected input %q", input.ID)
		}
	}
	mask, err := ParseGNUPropertyNoteV1(finalNote)
	if err != nil {
		return fmt.Errorf("ELFPROPERTY1012 final image: %w", err)
	}
	if mask != LinuxX64SHSTKMaskV1 {
		return fmt.Errorf("ELFPROPERTY1013 final image mask %#x is not exact SHSTK", mask)
	}
	return nil
}

type SeccompRoleProgramV1 struct {
	Role                          string
	Variant                       string
	ProgramSHA256                 string
	CorrectSameNumberContinuation bool
}

type LinuxX64SeccompSubstrateV1 struct {
	CompilerProjectionSHA256    string
	Encoder                     string
	ObjectCount                 uint32
	BootstrapInherited          bool
	CommonTSYNCBeforeRoles      bool
	CoordinatorRoleLast         bool
	DenyPostReadyMutation       bool
	RoleProgramsDisjoint        bool
	RelocationsImmediateOnly    bool
	UnauthenticatedMunmapDenied bool
	Roles                       []SeccompRoleProgramV1
}

func ValidateLinuxX64SeccompSubstrateV1(value LinuxX64SeccompSubstrateV1) error {
	if value.CompilerProjectionSHA256 != SeccompCompilerProjectionSHA256V1 ||
		value.Encoder != "tetra.seccomp.symbolic-cbpf.v2" || value.ObjectCount != 32 {
		return fmt.Errorf("SECCOMPSUBSTRATE1001 compiler receipt or 32-object ABI drift")
	}
	if !value.BootstrapInherited || !value.CommonTSYNCBeforeRoles ||
		!value.CoordinatorRoleLast || !value.DenyPostReadyMutation ||
		!value.RoleProgramsDisjoint || !value.RelocationsImmediateOnly ||
		!value.UnauthenticatedMunmapDenied {
		return fmt.Errorf("SECCOMPSUBSTRATE1002 filter topology or containment drift")
	}
	wantRoles := [...]string{"candidate", "worker", "controller"}
	wantVariants := [...]string{"C5", "C6", "C7"}
	if len(value.Roles) != len(wantRoles) {
		return fmt.Errorf("SECCOMPSUBSTRATE1003 role count = %d", len(value.Roles))
	}
	programs := make(map[string]struct{}, len(value.Roles))
	for index, role := range value.Roles {
		if role.Role != wantRoles[index] || role.Variant != wantVariants[index] ||
			!role.CorrectSameNumberContinuation {
			return fmt.Errorf(
				"SECCOMPSUBSTRATE1004 role %d is substituted, unioned or early-kill",
				index,
			)
		}
		raw, err := hex.DecodeString(role.ProgramSHA256)
		if err != nil || len(raw) != sha256.Size || bytes.Equal(raw, make([]byte, sha256.Size)) {
			return fmt.Errorf("SECCOMPSUBSTRATE1005 role %s program digest is invalid", role.Role)
		}
		if _, duplicate := programs[role.ProgramSHA256]; duplicate {
			return fmt.Errorf("SECCOMPSUBSTRATE1006 role programs are not disjoint")
		}
		programs[role.ProgramSHA256] = struct{}{}
	}
	return nil
}
