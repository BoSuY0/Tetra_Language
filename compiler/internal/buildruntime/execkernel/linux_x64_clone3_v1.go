package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	LinuxX64Clone3SyscallV1    = 435
	LinuxX64CloneArgsBytesV1   = 88
	LinuxX64CloneFlagsV1       = uint64(0x01bd0f00)
	LinuxX64ChildTIDAlignV1    = 4
	LinuxX64ParentTIDAlignV1   = 4
	WorkerShadowMappingBytesV1 = runtimeabi.WorkerShadowMappingBytesV1
	WorkerShadowRowCountV1     = runtimeabi.WorkerShadowRowCountV1
)

// LinuxX64CloneArgsV1 is the exact Linux 6.18.38 clone_args ABI used by the
// runtime. Stack is the usable low address, never a top-of-stack substitute.
type LinuxX64CloneArgsV1 struct {
	Flags      uint64
	PIDFD      uint64
	ChildTID   uint64
	ParentTID  uint64
	ExitSignal uint64
	Stack      uint64
	StackSize  uint64
	TLS        uint64
	SetTID     uint64
	SetTIDSize uint64
	Cgroup     uint64
}

func NewLinuxX64CloneArgsV1(
	start runtimeabi.KernelThreadStartV1,
	childTID uint64,
	parentTID uint64,
	tls uint64,
) (LinuxX64CloneArgsV1, error) {
	value := LinuxX64CloneArgsV1{
		Flags:     LinuxX64CloneFlagsV1,
		ChildTID:  childTID,
		ParentTID: parentTID,
		Stack:     start.NormalStackBase,
		StackSize: start.NormalStackSize,
		TLS:       tls,
	}
	if err := ValidateLinuxX64CloneArgsV1(value, start); err != nil {
		return LinuxX64CloneArgsV1{}, err
	}
	return value, nil
}

func ValidateLinuxX64CloneArgsV1(
	value LinuxX64CloneArgsV1,
	start runtimeabi.KernelThreadStartV1,
) error {
	if value.Flags != LinuxX64CloneFlagsV1 {
		return fmt.Errorf("CLONE3V1001 flags = %#x, want %#x", value.Flags, LinuxX64CloneFlagsV1)
	}
	if value.PIDFD != 0 || value.ExitSignal != 0 || value.SetTID != 0 ||
		value.SetTIDSize != 0 || value.Cgroup != 0 {
		return fmt.Errorf("CLONE3V1002 reserved clone_args field is nonzero")
	}
	if value.ChildTID == 0 || value.ParentTID == 0 || value.ChildTID == value.ParentTID ||
		value.ChildTID%LinuxX64ChildTIDAlignV1 != 0 ||
		value.ParentTID%LinuxX64ParentTIDAlignV1 != 0 {
		return fmt.Errorf("CLONE3V1003 parent/child TID words are not distinct aligned addresses")
	}
	wantSize, err := runtimeabi.KernelThreadStackSizeV1(start.Class)
	if err != nil {
		return fmt.Errorf("CLONE3V1004 thread class: %w", err)
	}
	if start.NormalStackSize != wantSize || value.Stack != start.NormalStackBase ||
		value.StackSize != wantSize || value.Stack == 0 ||
		value.Stack%runtimeabi.WorkerShadowMappingAlignV1 != 0 ||
		value.Stack > ^uint64(0)-value.StackSize {
		return fmt.Errorf("CLONE3V1005 usable stack base or class extent mismatch")
	}
	if start.Class != runtimeabi.KernelThreadClassCPUV1 && value.TLS != 0 {
		return fmt.Errorf("CLONE3V1006 auxiliary clone has nonzero TLS")
	}
	return nil
}

func ValidateLinuxX64CloneAdmissionV1(
	value LinuxX64CloneArgsV1,
	start runtimeabi.KernelThreadStartV1,
	kernelReady bool,
) error {
	if kernelReady {
		return fmt.Errorf("CLONE3V1007 post-READY thread creation is forbidden")
	}
	return ValidateLinuxX64CloneArgsV1(value, start)
}

func EncodeLinuxX64CloneArgsV1(value LinuxX64CloneArgsV1) [LinuxX64CloneArgsBytesV1]byte {
	var wire [LinuxX64CloneArgsBytesV1]byte
	fields := [...]uint64{
		value.Flags,
		value.PIDFD,
		value.ChildTID,
		value.ParentTID,
		value.ExitSignal,
		value.Stack,
		value.StackSize,
		value.TLS,
		value.SetTID,
		value.SetTIDSize,
		value.Cgroup,
	}
	for index, field := range fields {
		binary.LittleEndian.PutUint64(wire[index*8:(index+1)*8], field)
	}
	return wire
}

func DecodeLinuxX64CloneArgsV1(wire []byte) (LinuxX64CloneArgsV1, error) {
	if len(wire) != LinuxX64CloneArgsBytesV1 {
		return LinuxX64CloneArgsV1{}, fmt.Errorf(
			"CLONE3V1008 clone_args bytes = %d, want %d",
			len(wire),
			LinuxX64CloneArgsBytesV1,
		)
	}
	fields := [11]uint64{}
	for index := range fields {
		fields[index] = binary.LittleEndian.Uint64(wire[index*8 : (index+1)*8])
	}
	return LinuxX64CloneArgsV1{
		Flags: fields[0], PIDFD: fields[1], ChildTID: fields[2], ParentTID: fields[3],
		ExitSignal: fields[4], Stack: fields[5], StackSize: fields[6], TLS: fields[7],
		SetTID: fields[8], SetTIDSize: fields[9], Cgroup: fields[10],
	}, nil
}

type LinuxX64FirstChildV1 struct {
	Class                 runtimeabi.KernelThreadClassV1
	Code                  []byte
	RDSSPOffset           int
	StatusSyscallOffset   int
	DisableProbeOffset    int
	EnableWRSSProbeOffset int
	PublishOffset         int
	FirstCallOffset       int
	FirstCallSymbol       string
}

// LinuxX64FirstChildObservationV1 is the complete state observed at the sole
// admitted first CALL boundary. The native provider supplies these values from
// its call-free child trampoline; this package validates them without deriving
// a generic shadow-stack size or trusting READY publication.
type LinuxX64FirstChildObservationV1 struct {
	EntryRSP                 uint64
	EntrySSP                 uint64
	Status                   uint64
	DisableSHSTKErrno        int
	EnableWRSSErrno          int
	FSBase                   uint64
	WorkerLocalPtr           uint64
	ShadowContext            runtimeabi.WorkerShadowContextV1
	CallCountBeforeProof     uint32
	ReadyPublishedBeforeCall bool
}

func ValidateLinuxX64FirstChildObservationV1(
	plan LinuxX64FirstChildV1,
	start runtimeabi.KernelThreadStartV1,
	shadowMappingBase uint64,
	observation LinuxX64FirstChildObservationV1,
) error {
	if err := ValidateLinuxX64FirstChildV1(plan); err != nil {
		return err
	}
	if plan.Class != start.Class {
		return fmt.Errorf("FIRSTCHILD1005 plan/start class mismatch")
	}
	if err := runtimeabi.ValidateKernelThreadStartV1(start, shadowMappingBase); err != nil {
		return fmt.Errorf("FIRSTCHILD1006 start record: %w", err)
	}
	normalEnd := start.NormalStackBase + start.NormalStackSize
	if observation.EntryRSP != normalEnd || observation.EntryRSP&15 != 0 {
		return fmt.Errorf("FIRSTCHILD1007 entry RSP does not equal the exact aligned stack top")
	}
	if observation.EntrySSP < start.NormalStackSize || observation.EntrySSP&7 != 0 {
		return fmt.Errorf("FIRSTCHILD1008 entry SSP cannot define the exact class range")
	}
	shadowBase := observation.EntrySSP - start.NormalStackSize
	if shadowBase < uint64(1)<<32 || shadowBase%runtimeabi.WorkerShadowMappingAlignV1 != 0 {
		return fmt.Errorf("FIRSTCHILD1009 shadow base is below 4 GiB or misaligned")
	}
	if rangesOverlapV1(
		start.NormalStackBase,
		normalEnd,
		shadowBase,
		observation.EntrySSP,
	) {
		return fmt.Errorf("FIRSTCHILD1010 normal and shadow stacks overlap")
	}
	if observation.Status != 1 || observation.DisableSHSTKErrno != LinuxEPERM ||
		observation.EnableWRSSErrno != LinuxEPERM {
		return fmt.Errorf("FIRSTCHILD1011 SHSTK status or mutation-lock proof failed")
	}
	row := observation.ShadowContext
	if row.WorkerGeneration != start.ActivationGeneration ||
		row.ShadowBase != shadowBase || row.ShadowExtent != start.NormalStackSize ||
		row.SavedSSP != observation.EntrySSP || row.RestoreTokenAddr != 0 ||
		row.ContextGeneration != start.ShadowContextGeneration ||
		runtimeabi.WorkerShadowStateV1(row.StateFlags) != runtimeabi.WorkerShadowActiveNoTokenV1 {
		return fmt.Errorf("FIRSTCHILD1012 WorkerShadow publication does not bind the child entry")
	}
	if err := runtimeabi.ValidateWorkerShadowContextV1(
		start.FixedShadowRowIndex,
		row,
		observation.EntrySSP,
		0,
	); err != nil {
		return fmt.Errorf("FIRSTCHILD1013 WorkerShadow publication: %w", err)
	}
	if start.Class == runtimeabi.KernelThreadClassCPUV1 {
		if observation.WorkerLocalPtr != start.WorkerLocalPtr {
			return fmt.Errorf("FIRSTCHILD1014 CPU WorkerLocal identity mismatch")
		}
	} else if observation.WorkerLocalPtr != 0 || observation.FSBase != 0 {
		return fmt.Errorf("FIRSTCHILD1015 auxiliary thread has WorkerLocal or nonzero FS")
	}
	if observation.CallCountBeforeProof != 0 || observation.ReadyPublishedBeforeCall {
		return fmt.Errorf("FIRSTCHILD1016 CALL or READY crossed the proof boundary")
	}
	return nil
}

func rangesOverlapV1(firstBase, firstEnd, secondBase, secondEnd uint64) bool {
	return firstBase < secondEnd && secondBase < firstEnd
}

func BuildLinuxX64FirstChildV1(
	class runtimeabi.KernelThreadClassV1,
) (LinuxX64FirstChildV1, error) {
	if _, err := runtimeabi.KernelThreadStackSizeV1(class); err != nil {
		return LinuxX64FirstChildV1{}, err
	}
	plan := LinuxX64FirstChildV1{
		Class:           class,
		FirstCallSymbol: "__tetra_kernel_thread_entry_v1",
	}
	// Entry ABI for the future V1-041 provider: r12 points at the immutable
	// KernelThreadStartV1, r13 at its fixed WorkerShadow row and r14 at one
	// eight-byte scratch word. Every byte through PublishOffset is call-free.
	if class != runtimeabi.KernelThreadClassCPUV1 {
		plan.Code = append(plan.Code, 0x4d, 0x31, 0xff) // xor r15,r15
	}
	plan.RDSSPOffset = len(plan.Code)
	plan.Code = append(plan.Code, 0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	plan.Code = append(plan.Code, 0x48, 0x89, 0xc3)             // mov rbx,rax

	plan.StatusSyscallOffset = appendArchPrctlV1(&plan.Code, 0x5005, true, 0)
	plan.DisableProbeOffset = appendArchPrctlV1(&plan.Code, 0x5002, false, 1)
	plan.EnableWRSSProbeOffset = appendArchPrctlV1(&plan.Code, 0x5001, false, 2)
	if class == runtimeabi.KernelThreadClassCPUV1 {
		plan.Code = append(plan.Code, 0x4d, 0x8b, 0x7c, 0x24, 0x28) // mov r15,[r12+40]
	} else {
		_ = appendArchPrctlV1(&plan.Code, 0x1003, true, 0) // ARCH_GET_FS into scratch
	}
	plan.PublishOffset = len(plan.Code)
	plan.Code = append(plan.Code,
		0x49, 0xc7, 0x45, 0x38, 0x03, 0x00, 0x00, 0x00, // movq $ACTIVE_NO_TOKEN,56(r13)
	)
	plan.FirstCallOffset = len(plan.Code)
	plan.Code = append(plan.Code, 0xe8, 0x00, 0x00, 0x00, 0x00)
	if err := ValidateLinuxX64FirstChildV1(plan); err != nil {
		return LinuxX64FirstChildV1{}, err
	}
	return plan, nil
}

func ValidateLinuxX64FirstChildV1(plan LinuxX64FirstChildV1) error {
	want, err := buildLinuxX64FirstChildUncheckedV1(plan.Class)
	if err != nil {
		return err
	}
	if plan.FirstCallSymbol != want.FirstCallSymbol ||
		plan.RDSSPOffset != want.RDSSPOffset ||
		plan.StatusSyscallOffset != want.StatusSyscallOffset ||
		plan.DisableProbeOffset != want.DisableProbeOffset ||
		plan.EnableWRSSProbeOffset != want.EnableWRSSProbeOffset ||
		plan.PublishOffset != want.PublishOffset ||
		plan.FirstCallOffset != want.FirstCallOffset ||
		!bytes.Equal(plan.Code, want.Code) {
		return fmt.Errorf("FIRSTCHILD1001 first-child byte template drift")
	}
	if plan.RDSSPOffset >= plan.StatusSyscallOffset ||
		plan.StatusSyscallOffset >= plan.DisableProbeOffset ||
		plan.DisableProbeOffset >= plan.EnableWRSSProbeOffset ||
		plan.EnableWRSSProbeOffset >= plan.PublishOffset ||
		plan.PublishOffset >= plan.FirstCallOffset {
		return fmt.Errorf("FIRSTCHILD1002 proof operations are reordered")
	}
	if plan.FirstCallOffset+5 != len(plan.Code) || plan.Code[plan.FirstCallOffset] != 0xe8 {
		return fmt.Errorf("FIRSTCHILD1003 CALL or RET crosses the proof boundary")
	}
	if err := validateLinuxX64ProofPrefixV1(plan.Code, plan.FirstCallOffset); err != nil {
		return fmt.Errorf("FIRSTCHILD1003 CALL or RET crosses the proof boundary: %w", err)
	}
	if plan.Class != runtimeabi.KernelThreadClassCPUV1 &&
		!bytes.HasPrefix(plan.Code, []byte{0x4d, 0x31, 0xff}) {
		return fmt.Errorf("FIRSTCHILD1004 auxiliary entry does not clear r15 first")
	}
	return nil
}

func buildLinuxX64FirstChildUncheckedV1(
	class runtimeabi.KernelThreadClassV1,
) (LinuxX64FirstChildV1, error) {
	if _, err := runtimeabi.KernelThreadStackSizeV1(class); err != nil {
		return LinuxX64FirstChildV1{}, err
	}
	plan := LinuxX64FirstChildV1{Class: class, FirstCallSymbol: "__tetra_kernel_thread_entry_v1"}
	if class != runtimeabi.KernelThreadClassCPUV1 {
		plan.Code = append(plan.Code, 0x4d, 0x31, 0xff)
	}
	plan.RDSSPOffset = len(plan.Code)
	plan.Code = append(plan.Code, 0xf3, 0x48, 0x0f, 0x1e, 0xc8, 0x48, 0x89, 0xc3)
	plan.StatusSyscallOffset = appendArchPrctlV1(&plan.Code, 0x5005, true, 0)
	plan.DisableProbeOffset = appendArchPrctlV1(&plan.Code, 0x5002, false, 1)
	plan.EnableWRSSProbeOffset = appendArchPrctlV1(&plan.Code, 0x5001, false, 2)
	if class == runtimeabi.KernelThreadClassCPUV1 {
		plan.Code = append(plan.Code, 0x4d, 0x8b, 0x7c, 0x24, 0x28)
	} else {
		_ = appendArchPrctlV1(&plan.Code, 0x1003, true, 0)
	}
	plan.PublishOffset = len(plan.Code)
	plan.Code = append(plan.Code, 0x49, 0xc7, 0x45, 0x38, 0x03, 0x00, 0x00, 0x00)
	plan.FirstCallOffset = len(plan.Code)
	plan.Code = append(plan.Code, 0xe8, 0x00, 0x00, 0x00, 0x00)
	return plan, nil
}

func appendArchPrctlV1(
	code *[]byte,
	operation uint32,
	pointerArgument bool,
	scalarArgument uint32,
) int {
	*code = append(*code, 0xb8, 0x9e, 0x00, 0x00, 0x00) // mov eax,158
	*code = append(*code, 0xbf)
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], operation)
	*code = append(*code, raw[:]...)
	if pointerArgument {
		*code = append(*code, 0x4c, 0x89, 0xf6) // mov rsi,r14
	} else {
		*code = append(*code, 0xbe)
		binary.LittleEndian.PutUint32(raw[:], scalarArgument)
		*code = append(*code, raw[:]...)
	}
	offset := len(*code)
	*code = append(*code, 0x0f, 0x05)
	return offset
}
