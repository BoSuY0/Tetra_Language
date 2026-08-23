package actors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"unsafe"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorContextSwitchSymbolV2 = "__tetra_actor_context_switch_v2"
	ActorSafepointSymbolV2     = "__tetra_actor_safe_point_v2"
	ActorReadSSPSymbolV2       = "__tetra_actor_read_ssp_v2"

	ActorContextFrameBytesLinuxX64V2 = 48
	ActorSafepointMIRIntervalV2      = 4_096
	actorWorkerTLSSelfOffsetV2       = 32
)

var (
	actorTLSR15CheckV2 = []byte{
		0x64, 0x4c, 0x3b, 0x3c, 0x25, 0x20, 0x00, 0x00, 0x00,
	}
	actorShadowPivotV2 = []byte{
		0xf3, 0x0f, 0x01, 0x2a, // RSTORSSP [rdx]
		0xf3, 0x0f, 0x01, 0xea, // SAVEPREVSSP
	}
)

type ActorSwitchV2LinuxX64Profile struct {
	ContextFrameBytes              uint32
	ContextSaveOrder               []string
	ContextCodeSHA256              [32]byte
	RSTORSSPSAVEPREVSSPPairs       uint32
	SavesR15                       bool
	TLSR15Authenticated            bool
	WorkerLocalCurrentActorOffset  uint32
	WorkerLocalHandoffActionOffset uint32
	WorkerLocalSchedulerRSPOffset  uint32
	WorkerLocalShadowContextOffset uint32
}

type ActorSafepointReasonV2 uint8

const (
	ActorSafepointCallV2 ActorSafepointReasonV2 = iota + 1
	ActorSafepointAwaitV2
	ActorSafepointReceiveV2
	ActorSafepointBackedgeV2
	ActorSafepointIntervalV2
)

type ActorSafepointSiteV2 struct {
	InstructionIndex int
	Reason           ActorSafepointReasonV2
}

type actorNativeEmitterV2 struct {
	code []byte
}

func (emitter *actorNativeEmitterV2) emit(values ...byte) {
	emitter.code = append(emitter.code, values...)
}

func (emitter *actorNativeEmitterV2) emitBytes(values []byte) {
	emitter.code = append(emitter.code, values...)
}

func (emitter *actorNativeEmitterV2) emitUint32(value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	emitter.emitBytes(raw[:])
}

func (emitter *actorNativeEmitterV2) branchRel32(opcode ...byte) int {
	emitter.emit(opcode...)
	emitter.emit(0, 0, 0, 0)
	return len(emitter.code) - 4
}

func (emitter *actorNativeEmitterV2) patchRel32(at int, target int) error {
	if at < 0 || at+4 > len(emitter.code) {
		return fmt.Errorf("ACTORSWITCH2001 rel32 patch is outside native code")
	}
	delta := int64(target) - int64(at+4)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return fmt.Errorf("ACTORSWITCH2002 rel32 patch exceeds linux-x64 range")
	}
	binary.LittleEndian.PutUint32(emitter.code[at:at+4], uint32(int32(delta)))
	return nil
}

func emitActorTLSR15CheckV2(emitter *actorNativeEmitterV2) int {
	emitter.emitBytes(actorTLSR15CheckV2)
	return emitter.branchRel32(0x0f, 0x85) // JNE trap
}

func emitActorContextSwitchV2(emitter *actorNativeEmitterV2) error {
	var trapBranches []int
	trapBranches = append(trapBranches, emitActorTLSR15CheckV2(emitter))

	// The saved frame is exactly r14,r13,r12,rbp,rbx,resume_rip. r15 is the
	// authenticated WorkerLocal pointer and is deliberately not in the frame.
	emitter.emit(0x48, 0x83, 0xec, 0x30)       // sub rsp,48
	emitter.emit(0x4c, 0x89, 0x34, 0x24)       // mov [rsp+0],r14
	emitter.emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8],r13
	emitter.emit(0x4c, 0x89, 0x64, 0x24, 0x10) // mov [rsp+16],r12
	emitter.emit(0x48, 0x89, 0x6c, 0x24, 0x18) // mov [rsp+24],rbp
	emitter.emit(0x48, 0x89, 0x5c, 0x24, 0x20) // mov [rsp+32],rbx
	emitter.emit(0x48, 0x8d, 0x05)             // lea rax,[rip+resume]
	resumeAddressPatch := len(emitter.code)
	emitter.emitUint32(0)
	emitter.emit(0x48, 0x89, 0x44, 0x24, 0x28) // mov [rsp+40],rax
	emitter.emit(0x48, 0x89, 0x27)             // mov [rdi],rsp
	emitter.emitBytes(actorShadowPivotV2)      // adjacent, call-free pivot
	emitter.emit(0x48, 0x8b, 0x26)             // mov rsp,[rsi]
	emitter.emit(0x4c, 0x8b, 0x34, 0x24)       // mov r14,[rsp+0]
	emitter.emit(0x4c, 0x8b, 0x6c, 0x24, 0x08) // mov r13,[rsp+8]
	emitter.emit(0x4c, 0x8b, 0x64, 0x24, 0x10) // mov r12,[rsp+16]
	emitter.emit(0x48, 0x8b, 0x6c, 0x24, 0x18) // mov rbp,[rsp+24]
	emitter.emit(0x48, 0x8b, 0x5c, 0x24, 0x20) // mov rbx,[rsp+32]
	emitter.emit(0x48, 0x8b, 0x44, 0x24, 0x28) // mov rax,[rsp+40]
	emitter.emit(0x48, 0x83, 0xc4, 0x30)       // add rsp,48
	emitter.emit(0xff, 0xe0)                   // jmp rax
	resume := len(emitter.code)
	trapBranches = append(trapBranches, emitActorTLSR15CheckV2(emitter))
	emitter.emit(0xc3) // ret to the original context-switch caller
	trap := len(emitter.code)
	emitter.emit(0x0f, 0x0b) // ud2: fail closed on TLS/r15 substitution

	if err := emitter.patchRel32(resumeAddressPatch, resume); err != nil {
		return err
	}
	for _, branch := range trapBranches {
		if err := emitter.patchRel32(branch, trap); err != nil {
			return err
		}
	}
	return nil
}

func emitActorSafepointPollV2(emitter *actorNativeEmitterV2) error {
	var trapBranches []int
	trapBranches = append(trapBranches, emitActorTLSR15CheckV2(emitter))
	currentActorOffset := uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.CurrentActor))
	handoffActionOffset := uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.HandoffAction))
	if currentActorOffset > math.MaxUint8 {
		return fmt.Errorf("ACTORSWITCH2003 current_actor offset does not fit disp8")
	}
	emitter.emit(0x49, 0x8b, 0x47, byte(currentActorOffset)) // mov rax,[r15+current_actor]
	emitter.emit(0x48, 0x85, 0xc0)                           // test rax,rax
	trapBranches = append(trapBranches, emitter.branchRel32(0x0f, 0x84))
	emitter.emit(0x41, 0x8b, 0x87) // mov eax,[r15+handoff_action]
	emitter.emitUint32(handoffActionOffset)
	emitter.emit(0xc3)
	trap := len(emitter.code)
	emitter.emit(0x0f, 0x0b)
	for _, branch := range trapBranches {
		if err := emitter.patchRel32(branch, trap); err != nil {
			return err
		}
	}
	return nil
}

func emitActorReadSSPV2(emitter *actorNativeEmitterV2) error {
	trapBranch := emitActorTLSR15CheckV2(emitter)
	emitter.emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	emitter.emit(0xc3)
	trap := len(emitter.code)
	emitter.emit(0x0f, 0x0b)
	return emitter.patchRel32(trapBranch, trap)
}

func BuildActorSwitchV2LinuxX64() (*tobj.Object, error) {
	object, err := buildActorSwitchV2LinuxX64Unvalidated()
	if err != nil {
		return nil, err
	}
	if _, err := ValidateActorSwitchV2LinuxX64(object); err != nil {
		return nil, err
	}
	return object, nil
}

func buildActorSwitchV2LinuxX64Unvalidated() (*tobj.Object, error) {
	emitter := &actorNativeEmitterV2{}
	symbols := make([]tobj.Symbol, 0, 3)
	emitFunction := func(name string, params, returns int, emit func(*actorNativeEmitterV2) error) error {
		if len(emitter.code) > math.MaxUint32 {
			return fmt.Errorf("ACTORSWITCH2004 native code offset exceeds TOBJ u32")
		}
		symbols = append(symbols, tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(emitter.code)),
			HasSignature: true, ParamSlots: params, ReturnSlots: returns,
		})
		return emit(emitter)
	}
	if err := emitFunction(ActorContextSwitchSymbolV2, 3, 0, emitActorContextSwitchV2); err != nil {
		return nil, err
	}
	if err := emitFunction(ActorSafepointSymbolV2, 0, 0, emitActorSafepointPollV2); err != nil {
		return nil, err
	}
	if err := emitFunction(ActorReadSSPSymbolV2, 0, 1, emitActorReadSSPV2); err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementActorRuntimeIntegratedV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__actorswitch_v2_linux_x64",
		RequirementProfile: &profile, Code: emitter.code, Symbols: symbols,
	}
	return object, nil
}

func ValidateActorSwitchV2LinuxX64(
	object *tobj.Object,
) (ActorSwitchV2LinuxX64Profile, error) {
	if object == nil || object.Target != "linux-x64" || len(object.Code) == 0 {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2005 linux-x64 Actor switch object is missing")
	}
	expected, err := buildActorSwitchV2LinuxX64Unvalidated()
	if err != nil {
		return ActorSwitchV2LinuxX64Profile{}, err
	}
	if object.Module != expected.Module || len(object.RData) != 0 || len(object.Data) != 0 ||
		len(object.Relocs) != 0 || !bytes.Equal(object.Code, expected.Code) ||
		!reflect.DeepEqual(object.Symbols, expected.Symbols) ||
		!reflect.DeepEqual(object.RequirementProfile, expected.RequirementProfile) {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2005 linux-x64 Actor switch object bytes are not exact")
	}
	symbolOffsets := make(map[string]uint32, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if _, exists := symbolOffsets[symbol.Name]; exists {
			return ActorSwitchV2LinuxX64Profile{},
				fmt.Errorf("ACTORSWITCH2006 duplicate native symbol %q", symbol.Name)
		}
		symbolOffsets[symbol.Name] = symbol.Offset
	}
	for _, name := range []string{
		ActorContextSwitchSymbolV2,
		ActorSafepointSymbolV2,
		ActorReadSSPSymbolV2,
	} {
		if _, exists := symbolOffsets[name]; !exists {
			return ActorSwitchV2LinuxX64Profile{},
				fmt.Errorf("ACTORSWITCH2007 native symbol %q is missing", name)
		}
	}
	contextStart := int(symbolOffsets[ActorContextSwitchSymbolV2])
	contextEnd := len(object.Code)
	for _, offset := range symbolOffsets {
		if int(offset) > contextStart && int(offset) < contextEnd {
			contextEnd = int(offset)
		}
	}
	if contextStart < 0 || contextStart >= contextEnd || contextEnd > len(object.Code) {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2008 context-switch symbol range is invalid")
	}
	context := object.Code[contextStart:contextEnd]
	pairs := bytes.Count(context, actorShadowPivotV2)
	if pairs != 1 || bytes.Count(context, actorTLSR15CheckV2) != 2 {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2009 context pivot/TLS sequence is not exact")
	}
	saveSequence := []byte{
		0x48, 0x83, 0xec, 0x30,
		0x4c, 0x89, 0x34, 0x24,
		0x4c, 0x89, 0x6c, 0x24, 0x08,
		0x4c, 0x89, 0x64, 0x24, 0x10,
		0x48, 0x89, 0x6c, 0x24, 0x18,
		0x48, 0x89, 0x5c, 0x24, 0x20,
	}
	restoreSequence := []byte{
		0x4c, 0x8b, 0x34, 0x24,
		0x4c, 0x8b, 0x6c, 0x24, 0x08,
		0x4c, 0x8b, 0x64, 0x24, 0x10,
		0x48, 0x8b, 0x6c, 0x24, 0x18,
		0x48, 0x8b, 0x5c, 0x24, 0x20,
		0x48, 0x8b, 0x44, 0x24, 0x28,
		0x48, 0x83, 0xc4, 0x30,
	}
	if !bytes.Contains(context, saveSequence) || !bytes.Contains(context, restoreSequence) {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2010 context frame save/restore order is not exact")
	}
	savesR15 := bytes.Contains(context, []byte{0x41, 0x57}) ||
		bytes.Contains(context, []byte{0x41, 0x5f})
	if savesR15 {
		return ActorSwitchV2LinuxX64Profile{},
			fmt.Errorf("ACTORSWITCH2011 r15 must not be stored in the Actor frame")
	}
	return ActorSwitchV2LinuxX64Profile{
		ContextFrameBytes:              ActorContextFrameBytesLinuxX64V2,
		ContextSaveOrder:               []string{"r14", "r13", "r12", "rbp", "rbx", "resume_rip"},
		ContextCodeSHA256:              sha256.Sum256(context),
		RSTORSSPSAVEPREVSSPPairs:       uint32(pairs),
		SavesR15:                       savesR15,
		TLSR15Authenticated:            true,
		WorkerLocalCurrentActorOffset:  uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.CurrentActor)),
		WorkerLocalHandoffActionOffset: uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.HandoffAction)),
		WorkerLocalSchedulerRSPOffset:  uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.SchedulerRSP)),
		WorkerLocalShadowContextOffset: uint32(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.ShadowContextPtr)),
	}, nil
}

func AppendActorSwitchV2LinuxX64(runtimeObject *tobj.Object) error {
	if runtimeObject == nil {
		return fmt.Errorf("ACTORSWITCH2012 target runtime object is missing")
	}
	for _, symbol := range runtimeObject.Symbols {
		if symbol.Name == ActorContextSwitchSymbolV2 ||
			symbol.Name == ActorSafepointSymbolV2 ||
			symbol.Name == ActorReadSSPSymbolV2 {
			return fmt.Errorf("ACTORSWITCH2013 duplicate V2 Actor switch symbol %q", symbol.Name)
		}
	}
	switchObject, err := BuildActorSwitchV2LinuxX64()
	if err != nil {
		return err
	}
	if len(runtimeObject.Code) > math.MaxUint32-len(switchObject.Code) {
		return fmt.Errorf("ACTORSWITCH2014 combined Actor runtime code exceeds TOBJ u32")
	}
	if runtimeObject.Target != "" && runtimeObject.Target != switchObject.Target {
		return fmt.Errorf("ACTORSWITCH2014 target runtime object is not linux-x64")
	}
	var mergedProfile tobj.ObjectRequirementProfileV1
	if runtimeObject.RequirementProfile == nil {
		mergedProfile = tobj.CloneObjectRequirementProfileV1(*switchObject.RequirementProfile)
	} else {
		mergedProfile, err = tobj.MergeObjectRequirementProfilesV1(
			*runtimeObject.RequirementProfile,
			*switchObject.RequirementProfile,
		)
		if err != nil {
			return fmt.Errorf("ACTORSWITCH2014 merge runtime requirement profile: %w", err)
		}
	}
	base := uint32(len(runtimeObject.Code))
	runtimeObject.Code = append(runtimeObject.Code, switchObject.Code...)
	for _, symbol := range switchObject.Symbols {
		symbol.Offset += base
		runtimeObject.Symbols = append(runtimeObject.Symbols, symbol)
	}
	for _, relocation := range switchObject.Relocs {
		relocation.At += base
		runtimeObject.Relocs = append(runtimeObject.Relocs, relocation)
	}
	runtimeObject.RequirementProfile = &mergedProfile
	return nil
}

func PlanActorSafepointsV2(function ir.IRFunc) ([]ActorSafepointSiteV2, error) {
	labels := make(map[int]int)
	for index, instruction := range function.Instrs {
		if instruction.Kind != ir.IRLabel {
			continue
		}
		if _, exists := labels[instruction.Label]; exists {
			return nil, fmt.Errorf(
				"ACTORSAFEPOINT2001 function %q has duplicate label %d",
				function.Name,
				instruction.Label,
			)
		}
		labels[instruction.Label] = index
	}
	sites := make([]ActorSafepointSiteV2, 0)
	since := 0
	for index, instruction := range function.Instrs {
		if instruction.Kind == ir.IRCall && instruction.Name == ActorSafepointSymbolV2 {
			since = 0
			continue
		}
		reason := ActorSafepointReasonV2(0)
		switch {
		case instruction.Kind == ir.IRCall:
			switch {
			case instruction.HasAsyncSuspendPoint:
				reason = ActorSafepointAwaitV2
			case strings.Contains(instruction.Name, "recv") ||
				strings.Contains(instruction.Name, "receive"):
				reason = ActorSafepointReceiveV2
			default:
				reason = ActorSafepointCallV2
			}
		case instruction.Kind == ir.IRJmp || instruction.Kind == ir.IRJmpIfZero:
			target, exists := labels[instruction.Label]
			if !exists {
				return nil, fmt.Errorf(
					"ACTORSAFEPOINT2002 function %q jumps to missing label %d",
					function.Name,
					instruction.Label,
				)
			}
			if target <= index {
				reason = ActorSafepointBackedgeV2
			}
		}
		if reason == 0 && since >= ActorSafepointMIRIntervalV2 {
			reason = ActorSafepointIntervalV2
		}
		if reason != 0 {
			sites = append(sites, ActorSafepointSiteV2{
				InstructionIndex: index,
				Reason:           reason,
			})
			since = 0
		}
		since++
	}
	return sites, nil
}

func InstrumentActorSafepointsV2(function ir.IRFunc) (ir.IRFunc, error) {
	sites, err := PlanActorSafepointsV2(function)
	if err != nil {
		return ir.IRFunc{}, err
	}
	if len(sites) == 0 {
		return function, nil
	}
	indices := make([]int, 0, len(sites))
	for _, site := range sites {
		indices = append(indices, site.InstructionIndex)
	}
	sort.Ints(indices)
	instrumented := function
	instrumented.Instrs = make([]ir.IRInstr, 0, len(function.Instrs)+len(indices))
	next := 0
	for index, instruction := range function.Instrs {
		if next < len(indices) && indices[next] == index {
			instrumented.Instrs = append(instrumented.Instrs, ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     ActorSafepointSymbolV2,
				ArgSlots: 0,
				RetSlots: 0,
				RequirementUses: ir.IRRequirementUseV1(
					tobj.ObjectRequirementActorRuntimeIntegratedV1,
				),
				Pos: instruction.Pos,
			})
			next++
		}
		instrumented.Instrs = append(instrumented.Instrs, instruction)
	}
	return instrumented, nil
}

var _ = actorWorkerTLSSelfOffsetV2
