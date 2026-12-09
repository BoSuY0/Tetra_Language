package actors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"tetra_language/compiler/codegen/backend/x64decode"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower/tasks"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/buildruntime/actorprogramrt"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/tasksourceabi"
	"tetra_language/compiler/sema/semantics"
)

const taskSourceFatalSymbolV3 = "__tetra_actor_program_fatal_v2"

// These aliases keep the stage-1 API stable while the linker consumes only
// leaf-free replay values. Linkcore must not import this actors package.
type TaskSourceEdgeV3 = tasksourceabi.TaskSourceEdgeV3

type TaskSourceLocatorSiteV3 = tasksourceabi.TaskSourceLocatorSiteV3

// TaskOwnedSourceLeafV3 owns a complete replayable source-leaf artifact.
// It grants no selected runtime, source admission or final-image permit.
type TaskOwnedSourceLeafV3 struct {
	name         string
	sourceDigest [32]byte
	plirDigest   [32]byte
	workerABI    string
	resultABI    runtimeabi.TaskOwnedEntryABIV2
	wire         []byte
	edges        []TaskSourceEdgeV3
	locator      TaskSourceLocatorSiteV3
	manifest     [32]byte
}

func (leaf *TaskOwnedSourceLeafV3) ObjectV3() (*tobj.Object, error) {
	if leaf == nil {
		return nil, fmt.Errorf("Task source leaf: absent artifact")
	}
	return tobj.ParseObject(append([]byte(nil), leaf.wire...))
}

func (leaf *TaskOwnedSourceLeafV3) EdgesV3() []TaskSourceEdgeV3 {
	if leaf == nil {
		return nil
	}
	return append([]TaskSourceEdgeV3(nil), leaf.edges...)
}

func (leaf *TaskOwnedSourceLeafV3) LocatorSiteV3() TaskSourceLocatorSiteV3 {
	if leaf == nil {
		return TaskSourceLocatorSiteV3{}
	}
	return leaf.locator
}

func (leaf *TaskOwnedSourceLeafV3) RelocationManifestDigestV3() [32]byte {
	if leaf == nil {
		return [32]byte{}
	}
	return leaf.manifest
}

func (leaf *TaskOwnedSourceLeafV3) VerifyReplayV3(checked *semantics.CheckedProgram) error {
	if leaf == nil {
		return fmt.Errorf("Task source leaf: absent artifact")
	}
	want, err := BuildTaskOwnedSourceLeafV3(checked, leaf.name)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(leaf, want) {
		return fmt.Errorf("Task source leaf: checked source or complete emission changed")
	}
	return nil
}

// BuildTaskOwnedSourceLeafV3 directly compiles the first proved source body.
// This stage accepts a parameterless, nonthrowing return of make_u8 with one
// positive constant length. Other bodies remain refused, not ordinary-call
// adapters. PLIR and physical token proofs precede emission. No selector calls it.
func BuildTaskOwnedSourceLeafV3(
	checked *semantics.CheckedProgram, name string,
) (*TaskOwnedSourceLeafV3, error) {
	entry, err := tasks.BuildOwnedEntryPlanV2(checked, name)
	if err != nil {
		return nil, err
	}
	var source *semantics.CheckedFunc
	for i := range checked.Funcs {
		if checked.Funcs[i].Name == name {
			source = &checked.Funcs[i]
		}
	}
	if source == nil || source.Decl == nil || len(source.Decl.Body) != 1 {
		return nil, fmt.Errorf("Task source leaf: first body requires one direct owned make_u8 return")
	}
	ret, ok := source.Decl.Body[0].(*frontend.ReturnStmt)
	if !ok {
		return nil, fmt.Errorf("Task source leaf: unsupported source statement")
	}
	call, ok := ret.Value.(*frontend.CallExpr)
	if !ok || (call.Name != "make_u8" && call.Name != "core.make_u8") ||
		len(call.TypeArgs) != 0 || len(call.Args) != 1 {
		return nil, fmt.Errorf("Task source leaf: first body requires the checked make_u8 builtin")
	}
	for _, label := range call.ArgLabels {
		if label != "" {
			return nil, fmt.Errorf("Task source leaf: labelled allocation argument is not proved")
		}
	}
	length, ok := call.Args[0].(*frontend.NumberExpr)
	if !ok {
		return nil, fmt.Errorf("Task source leaf: dynamic result length is not proved")
	}
	n, ok := length.Int32Value()
	if !ok || n <= 0 || n > runtimeabi.TaskResultTransportV2MaxBytes {
		return nil, fmt.Errorf("Task source leaf: positive result length must be at most 8388608")
	}
	for _, fn := range checked.Funcs {
		if fn.Name == call.Name {
			return nil, fmt.Errorf("Task source leaf: source cannot substitute the allocation builtin")
		}
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		return nil, err
	}
	if err := plir.VerifyProgram(program); err != nil {
		return nil, err
	}
	var body *plir.Function
	for i := range program.Funcs {
		if program.Funcs[i].Name == name {
			body = &program.Funcs[i]
		}
	}
	if body == nil {
		return nil, fmt.Errorf("Task source leaf: checked source IR is absent")
	}
	allocations := 0
	for _, value := range body.Values {
		if value.Kind != plir.ValueAllocIntent {
			continue
		}
		allocations++
		intent := value.Alloc
		if value.Type != "[]u8" || intent == nil || intent.ElementSize != 1 ||
			!intent.LengthConstKnown || intent.LengthConst != int64(n) ||
			(intent.Builtin != "core.make_u8" && intent.Builtin != "make_u8") {
			return nil, fmt.Errorf("Task source leaf: source allocation and checked IR differ")
		}
	}
	if allocations != 1 {
		return nil, fmt.Errorf("Task source leaf: one checked allocation intent is required")
	}
	bodyWire, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	sourceWire, err := json.Marshal(source.Decl)
	if err != nil {
		return nil, err
	}
	sig := checked.FuncSigs[name]
	logicalText, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		return nil, err
	}
	logical, err := taskSourceDigestV3(logicalText)
	if err != nil {
		return nil, err
	}
	abi := entry.ABI()
	resultDigest, err := taskSourceDigestV3(abi.ResultDescriptorDigest)
	if err != nil {
		return nil, err
	}
	transferDigest, err := taskSourceDigestV3(abi.TransferPlanDigest)
	if err != nil {
		return nil, err
	}
	definition, err := taskSourceDefinitionV3(name, logical, resultDigest, transferDigest)
	if err != nil {
		return nil, err
	}
	plan, err := BuildSourceEntryPlanV3(name, definition, checked)
	if err != nil {
		return nil, err
	}
	registry, err := actorprogram.GenerateActorTaskProgramRegistryV1(
		[]actorprogram.ProgramInputV1{plan.Input},
	)
	if err != nil {
		return nil, err
	}
	leaf := &TaskOwnedSourceLeafV3{
		name: name, sourceDigest: sha256.Sum256(sourceWire), plirDigest: sha256.Sum256(bodyWire),
		workerABI: plan.OrdinaryCallABIDigest, resultABI: abi,
	}
	object, edges, locator, err := emitTaskSourceLeafV3(
		plan, registry.Bytes(), uint64(n), resultDigest, transferDigest,
		definition.StateOrPayloadDescriptorDigest,
	)
	if err != nil {
		return nil, err
	}
	leaf.edges, leaf.locator = edges, locator
	manifestWire, err := json.Marshal(struct {
		Source, PLIR [32]byte
		WorkerABI    string
		Candidate    [32]byte
		Edges        []TaskSourceEdgeV3
		Locator      TaskSourceLocatorSiteV3
		Relocs       []tobj.Reloc
		Code         [32]byte
	}{leaf.sourceDigest, leaf.plirDigest, leaf.workerABI,
		runtimeabi.TaskSourceCandidateLayoutDigestV3(), edges, locator, object.Relocs,
		sha256.Sum256(object.Code)})
	if err != nil {
		return nil, err
	}
	leaf.manifest = sha256.Sum256(manifestWire)
	// These immutable compiler identities supplement the P61 row. They are
	// not a serial permit. The future image consumer must replay all bytes.
	for _, digest := range [][32]byte{leaf.sourceDigest, leaf.plirDigest, leaf.manifest} {
		object.RData = append(object.RData, digest[:]...)
	}
	leaf.wire, err = tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return leaf, nil
}

func taskSourceDigestV3(text string) ([32]byte, error) {
	var result [32]byte
	if !strings.HasPrefix(text, "sha256:") || len(text) != 71 {
		return result, fmt.Errorf("Task source leaf: noncanonical digest")
	}
	raw, err := hex.DecodeString(text[7:])
	if err != nil {
		return result, err
	}
	copy(result[:], raw)
	return result, nil
}

func taskSourceDefinitionV3(
	name string, logical, result, transfer [32]byte,
) (actorprogram.EntryDefinitionV1, error) {
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementActorEntryABIV1|
			tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return actorprogram.EntryDefinitionV1{}, err
	}
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		return actorprogram.EntryDefinitionV1{}, err
	}
	unit := sha256.Sum256([]byte("tetra.task.source.payload-unit.v3\nbytes=0;owners=0\n"))
	noError := sha256.Sum256([]byte("tetra.task.source.no-error.v3\nsource-throws=none\n"))
	shape := make([]byte, actorprogram.CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape, 1)
	binary.LittleEndian.PutUint16(shape[2:], actorprogram.CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape[4:], actorprogram.SpawnOperationTaskV1)
	binary.LittleEndian.PutUint16(shape[6:], uint16(actorprogram.EntryKindTaskV1))
	binary.LittleEndian.PutUint32(shape[16:], 48)
	shape[22] = 16
	binary.LittleEndian.PutUint32(shape[24:], actorprogram.CallShapeFlagsTaskSpawnV1)
	copy(shape[32:], logical[:])
	copy(shape[64:], unit[:])
	copy(shape[128:], result[:])
	copy(shape[192:], authority.ActorEntryABIDigest[:])
	shapeHash := sha256.Sum256(append([]byte(actorprogram.CallShapeDigestDomainV1), shape[:224]...))
	copy(shape[224:], shapeHash[:])
	return actorprogram.EntryDefinitionV1{
		Target: "linux-x64", Kind: actorprogram.EntryKindTaskV1,
		EntrySymbol: tobj.Symbol{
			Name: name, HasContractDigest: true, ContractDigest: logical,
		},
		StateOrPayloadDescriptorDigest: unit, MessageOrErrorDescriptorDigest: noError,
		TaskResultDescriptorDigest: result, TaskResultTransferPlanDigest: transfer,
		CallShapeBytes: shape, ObjectRequirements: profile,
	}, nil
}

func taskSourceAllocateEdgeV3(at uint32) (TaskSourceEdgeV3, error) {
	object, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return TaskSourceEdgeV3{}, err
	}
	for _, symbol := range object.Symbols {
		if symbol.Name != runtimeabi.MemoryRuntimeAllocateV2Symbol {
			continue
		}
		if !symbol.HasSignature || symbol.ParamSlots != 5 || symbol.ReturnSlots != 1 ||
			!symbol.HasContractDigest || symbol.Section != tobj.SymbolSectionCodeV1 {
			return TaskSourceEdgeV3{}, fmt.Errorf("Task source leaf: exact allocate ABI is absent")
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return TaskSourceEdgeV3{}, err
		}
		end := len(object.Code)
		for _, next := range object.Symbols {
			if next.Section == tobj.SymbolSectionCodeV1 && next.Offset > symbol.Offset &&
				int(next.Offset) < end {
				end = int(next.Offset)
			}
		}
		return TaskSourceEdgeV3{
			At: at, Target: symbol.Name, ContractDigest: symbol.ContractDigest,
			CallABIDigest: sha256.Sum256([]byte(
				"tetra.task.source.raw-allocate-call.v3\n" +
					"sysv=requested,alignment,domain,authority,out40;return=packed-status-u64\n")),
			CodeDigest:   sha256.Sum256(object.Code[symbol.Offset:end]),
			ObjectDigest: sha256.Sum256(wire),
		}, nil
	}
	return TaskSourceEdgeV3{}, fmt.Errorf("Task source leaf: allocate target is absent")
}

// checkTaskSourceInstructionsV3 records every instruction and direct edge.
// No indirect call or jump is allowed in this first closed source subset.
func checkTaskSourceInstructionsV3(code []byte, external map[uint32]bool) error {
	starts := make(map[int]bool)
	var targets []int
	for at := 0; at < len(code); {
		inst, err := x64decode.Decode(code[at:])
		if err != nil || inst.Len == 0 || inst.Op == x64decode.OpInvalid {
			return fmt.Errorf("Task source leaf: undecodable instruction at %d: %v", at, err)
		}
		starts[at] = true
		if inst.Op == x64decode.OpCALL || inst.Op == x64decode.OpJMP {
			if _, direct := inst.Args[0].Relative(); !direct {
				return fmt.Errorf("Task source leaf: unproved indirect edge at %d", at)
			}
		}
		for _, arg := range inst.Args {
			if rel, ok := arg.Relative(); ok && !external[uint32(at+inst.PCRelOff)] {
				targets = append(targets, at+inst.Len+int(rel))
			}
		}
		at += inst.Len
	}
	for _, target := range targets {
		if !starts[target] {
			return fmt.Errorf("Task source leaf: direct edge leaves owned instruction boundaries")
		}
	}
	return nil
}

// TaskOwnedSourceLeafV4 is the replayed post-validator successor to V3. It
// keeps the same checked source, P61 row, candidate, and external call edges.
// Its activation helper accepts only dispatch count one and consumes the
// scheduler proof published after the exact validator returns.
type TaskOwnedSourceLeafV4 struct {
	name                string
	sourceDigest        [32]byte
	plirDigest          [32]byte
	workerABI           string
	resultABI           runtimeabi.TaskOwnedEntryABIV2
	wire                []byte
	edges               []TaskSourceEdgeV3
	locator             TaskSourceLocatorSiteV3
	manifest            [32]byte
	predecessorManifest [32]byte
	activationDigest    [32]byte
}

func (leaf *TaskOwnedSourceLeafV4) ObjectV4() (*tobj.Object, error) {
	if leaf == nil {
		return nil, fmt.Errorf("Task source leaf v4: absent artifact")
	}
	return tobj.ParseObject(append([]byte(nil), leaf.wire...))
}

func (leaf *TaskOwnedSourceLeafV4) EdgesV4() []TaskSourceEdgeV3 {
	if leaf == nil {
		return nil
	}
	return append([]TaskSourceEdgeV3(nil), leaf.edges...)
}

func (leaf *TaskOwnedSourceLeafV4) LocatorSiteV4() TaskSourceLocatorSiteV3 {
	if leaf == nil {
		return TaskSourceLocatorSiteV3{}
	}
	return leaf.locator
}

func (leaf *TaskOwnedSourceLeafV4) RelocationManifestDigestV4() [32]byte {
	if leaf == nil {
		return [32]byte{}
	}
	return leaf.manifest
}

func (leaf *TaskOwnedSourceLeafV4) PredecessorManifestDigestV4() [32]byte {
	if leaf == nil {
		return [32]byte{}
	}
	return leaf.predecessorManifest
}

func (leaf *TaskOwnedSourceLeafV4) ActivationDigestV4() [32]byte {
	if leaf == nil {
		return [32]byte{}
	}
	return leaf.activationDigest
}

func (leaf *TaskOwnedSourceLeafV4) VerifyReplayV4(
	checked *semantics.CheckedProgram,
) error {
	if leaf == nil {
		return fmt.Errorf("Task source leaf v4: absent artifact")
	}
	want, err := BuildTaskOwnedSourceLeafV4(checked, leaf.name)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(leaf, want) {
		return fmt.Errorf("Task source leaf v4: checked source or complete emission changed")
	}
	return nil
}

// BuildTaskOwnedSourceLeafV4 replays the complete V3 artifact, then replaces
// only its two calls to the fresh-entry activation helper with one appended,
// replayed post-validator helper. The V3 bytes remain independently replayable.
func BuildTaskOwnedSourceLeafV4(
	checked *semantics.CheckedProgram,
	name string,
) (*TaskOwnedSourceLeafV4, error) {
	predecessor, err := BuildTaskOwnedSourceLeafV3(checked, name)
	if err != nil {
		return nil, err
	}
	if err := predecessor.VerifyReplayV3(checked); err != nil {
		return nil, err
	}
	object, err := predecessor.ObjectV3()
	if err != nil {
		return nil, err
	}
	fresh, err := actorprogramrt.BuildActivationSnapshotV2(actorprogram.EntryKindTaskV1)
	if err != nil {
		return nil, err
	}
	post, err := actorprogramrt.BuildActivationPostValidatorSnapshotV4(
		actorprogram.EntryKindTaskV1,
	)
	if err != nil {
		return nil, err
	}
	freshAt := bytes.Index(object.Code, fresh)
	if freshAt < 0 || bytes.Index(object.Code[freshAt+1:], fresh) >= 0 {
		return nil, fmt.Errorf("Task source leaf v4: predecessor activation is not unique")
	}
	for len(object.Code)%16 != 0 {
		object.Code = append(object.Code, 0x90)
	}
	postAt := len(object.Code)
	object.Code = append(object.Code, post.Code...)
	callCount, err := taskSourceRetargetCallsV4(object.Code, postAt, freshAt, postAt)
	if err != nil {
		return nil, err
	}
	if callCount != 2 {
		return nil, fmt.Errorf(
			"Task source leaf v4: post-validator activation call count is %d",
			callCount,
		)
	}
	proofAt := uint32(postAt) + post.ProofStateRel32
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32,
		At:   proofAt,
		Name: runtimeabi.TaskOwnerNativeStateSymbolV3,
	})
	object.Module = "__tetra_task_owned_source_leaf_v4"
	object.CompilerVersion = "tetra-task-source-leaf-v4"

	external := make(map[uint32]bool)
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocCallRel32 && relocation.Name != "" {
			external[relocation.At] = true
		}
	}
	if err := checkTaskSourceInstructionsV3(object.Code, external); err != nil {
		return nil, err
	}
	if len(object.Code) > actorprogram.LeafMaxOwnedCodeBytesV2 {
		return nil, fmt.Errorf("Task source leaf v4: complete owned Code exceeds 65536")
	}

	leaf := &TaskOwnedSourceLeafV4{
		name:                name,
		sourceDigest:        predecessor.sourceDigest,
		plirDigest:          predecessor.plirDigest,
		workerABI:           predecessor.workerABI,
		resultABI:           predecessor.resultABI,
		edges:               predecessor.EdgesV3(),
		locator:             predecessor.LocatorSiteV3(),
		predecessorManifest: predecessor.RelocationManifestDigestV3(),
		activationDigest:    actorprogramrt.PostValidatorActivationProofDigestV4(),
	}
	manifestWire, err := json.Marshal(struct {
		Source, PLIR, Predecessor, Activation [32]byte
		WorkerABI                             string
		Candidate                             [32]byte
		Edges                                 []TaskSourceEdgeV3
		Locator                               TaskSourceLocatorSiteV3
		Relocs                                []tobj.Reloc
		Code                                  [32]byte
		ProofAt                               uint32
	}{
		leaf.sourceDigest,
		leaf.plirDigest,
		leaf.predecessorManifest,
		leaf.activationDigest,
		leaf.workerABI,
		runtimeabi.TaskSourceCandidateLayoutDigestV3(),
		leaf.edges,
		leaf.locator,
		object.Relocs,
		sha256.Sum256(object.Code),
		proofAt,
	})
	if err != nil {
		return nil, err
	}
	leaf.manifest = sha256.Sum256(manifestWire)
	registryBytes := actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if len(object.RData) < registryBytes {
		return nil, fmt.Errorf("Task source leaf v4: predecessor registry is truncated")
	}
	object.RData = append([]byte(nil), object.RData[:registryBytes]...)
	for _, digest := range [][32]byte{leaf.sourceDigest, leaf.plirDigest, leaf.manifest} {
		object.RData = append(object.RData, digest[:]...)
	}
	leaf.wire, err = tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return leaf, nil
}

func taskSourceRetargetCallsV4(
	code []byte,
	decodeEnd int,
	oldTarget int,
	newTarget int,
) (int, error) {
	count := 0
	for at := 0; at < decodeEnd; {
		instruction, err := x64decode.Decode(code[at:])
		if err != nil || instruction.Len == 0 || instruction.Op == x64decode.OpInvalid {
			return 0, fmt.Errorf("Task source leaf v4: undecodable instruction at %d: %v", at, err)
		}
		if instruction.Op == x64decode.OpCALL {
			relative, direct := instruction.Args[0].Relative()
			if direct && at+instruction.Len+int(relative) == oldTarget {
				field := at + instruction.PCRelOff
				delta := int64(newTarget) - int64(field+4)
				if delta < -1<<31 || delta > 1<<31-1 {
					return 0, fmt.Errorf("Task source leaf v4: activation rel32 exceeds range")
				}
				binary.LittleEndian.PutUint32(code[field:field+4], uint32(int32(delta)))
				count++
			}
		}
		at += instruction.Len
	}
	return count, nil
}
