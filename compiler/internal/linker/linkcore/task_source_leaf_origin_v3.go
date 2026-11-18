package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/tasksourceabi"
)

const taskSourceFatalSymbolV3 = "__tetra_actor_program_fatal_v2"

type taskSourceControlInventoryV3 struct {
	instructions int
	localEdges   int
	external     int
	returns      int
	syscalls     int
	traps        int
}

type taskSourceLeafReplayV3 interface {
	VerifyReplayV3(*semantics.CheckedProgram) error
	ObjectV3() (*tobj.Object, error)
	EdgesV3() []tasksourceabi.TaskSourceEdgeV3
	LocatorSiteV3() tasksourceabi.TaskSourceLocatorSiteV3
	RelocationManifestDigestV3() [32]byte
}

// TaskSourceLeafOriginV3 retains one replayed stage-1 artifact. Its fields are
// private so a caller cannot replace its P61 row, object, edge set, or checked
// source identity. It is compiler-origin input only when the compiler package
// captures it at its private checked-source transaction. It is never a permit.
type TaskSourceLeafOriginV3 struct {
	leaf         taskSourceLeafReplayV3
	checked      *semantics.CheckedProgram
	object       *tobj.Object
	wire         []byte
	entrySymbol  string
	rowBytes     []byte
	sourceDigest [32]byte
	plirDigest   [32]byte
	edges        []tasksourceabi.TaskSourceEdgeV3
	locator      tasksourceabi.TaskSourceLocatorSiteV3
	manifest     [32]byte
	control      taskSourceControlInventoryV3
	seal         [32]byte
}

// CaptureTaskSourceLeafOriginV3 repeats the stage-1 replay and inventories the
// complete single-row object. The exported boundary lets the compiler package
// retain the result. Calling it with an arbitrary replay input or checked model
// does not prove compiler call origin and cannot create final-image authority.
func CaptureTaskSourceLeafOriginV3(
	leaf taskSourceLeafReplayV3,
	checked *semantics.CheckedProgram,
) (*TaskSourceLeafOriginV3, error) {
	if !taskSourceLeafReplayPointerV3(leaf) || checked == nil {
		return nil, fmt.Errorf("Task source origin: replay input is absent")
	}
	if err := leaf.VerifyReplayV3(checked); err != nil {
		return nil, fmt.Errorf("Task source origin: stage-1 replay: %w", err)
	}
	object, err := leaf.ObjectV3()
	if err != nil {
		return nil, fmt.Errorf("Task source origin: object: %w", err)
	}
	origin := &TaskSourceLeafOriginV3{
		leaf: leaf, checked: checked, object: object,
		edges:   append([]tasksourceabi.TaskSourceEdgeV3(nil), leaf.EdgesV3()...),
		locator: leaf.LocatorSiteV3(), manifest: leaf.RelocationManifestDigestV3(),
	}
	if err := captureTaskSourceLeafObjectV3(origin); err != nil {
		return nil, err
	}
	origin.seal, err = taskSourceLeafOriginSealV3(origin)
	if err != nil {
		return nil, err
	}
	return origin, nil
}

// ObjectV3 returns the retained object pointer that must enter the exact link
// transaction. A byte-identical object parsed later has no retained origin.
func (origin *TaskSourceLeafOriginV3) ObjectV3() *tobj.Object {
	if origin == nil {
		return nil
	}
	return origin.object
}

func (origin *TaskSourceLeafOriginV3) EntrySymbolV3() string {
	if origin == nil {
		return ""
	}
	return origin.entrySymbol
}

func (origin *TaskSourceLeafOriginV3) ManifestDigestV3() [32]byte {
	if origin == nil {
		return [32]byte{}
	}
	return origin.manifest
}

// VerifyReplayV3 binds the retained object to the same leaf and checked model,
// then repeats complete stage-1 construction. It also rejects mutation of the
// retained object and of this opaque origin record.
func (origin *TaskSourceLeafOriginV3) VerifyReplayV3(
	leaf taskSourceLeafReplayV3,
	checked *semantics.CheckedProgram,
) error {
	if origin == nil || !taskSourceLeafReplaySameV3(origin.leaf, leaf) ||
		origin.checked != checked {
		return fmt.Errorf("Task source origin: retained replay identity changed")
	}
	if err := origin.verifyCurrentV3(); err != nil {
		return err
	}
	current, err := CaptureTaskSourceLeafOriginV3(leaf, checked)
	if err != nil {
		return err
	}
	if current.seal != origin.seal || current.entrySymbol != origin.entrySymbol ||
		!bytes.Equal(current.wire, origin.wire) {
		return fmt.Errorf("Task source origin: checked source or replay artifact changed")
	}
	return nil
}

func taskSourceLeafReplayPointerV3(leaf taskSourceLeafReplayV3) bool {
	if leaf == nil {
		return false
	}
	value := reflect.ValueOf(leaf)
	return value.Kind() == reflect.Pointer && !value.IsNil()
}

func taskSourceLeafReplaySameV3(
	left taskSourceLeafReplayV3,
	right taskSourceLeafReplayV3,
) bool {
	if !taskSourceLeafReplayPointerV3(left) || !taskSourceLeafReplayPointerV3(right) {
		return false
	}
	leftValue, rightValue := reflect.ValueOf(left), reflect.ValueOf(right)
	return leftValue.Type() == rightValue.Type() &&
		leftValue.Pointer() == rightValue.Pointer()
}

func (origin *TaskSourceLeafOriginV3) verifyCurrentV3() error {
	if origin == nil || origin.leaf == nil || origin.checked == nil || origin.object == nil ||
		len(origin.wire) == 0 || origin.entrySymbol == "" || len(origin.rowBytes) == 0 {
		return fmt.Errorf("Task source origin: retained artifact is incomplete")
	}
	wire, err := tobj.MarshalObject(origin.object)
	if err != nil || !bytes.Equal(wire, origin.wire) {
		return fmt.Errorf("Task source origin: retained object wire changed: %v", err)
	}
	seal, err := taskSourceLeafOriginSealV3(origin)
	if err != nil {
		return err
	}
	if seal != origin.seal {
		return fmt.Errorf("Task source origin: retained identity or edge inventory changed")
	}
	return nil
}

func captureTaskSourceLeafObjectV3(origin *TaskSourceLeafOriginV3) error {
	object := origin.object
	const registryBytes = actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if object == nil || object.Target != "linux-x64" ||
		object.Module != "__tetra_task_owned_source_leaf_v3" ||
		object.CompilerVersion != "tetra-task-source-leaf-v3" ||
		len(object.Code) == 0 || len(object.RData) != registryBytes+96 ||
		len(object.Data) != 0 || object.BSSBytes != 0 || object.BSSAlign != 0 ||
		object.RDataAlign != 64 || len(object.Symbols) != 1 ||
		object.RequirementProfile == nil || object.EmittedISARequirement !=
		tobj.EmittedISARequirementPortable {
		return fmt.Errorf("Task source origin: stage-1 object extent or metadata changed")
	}
	if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
		return fmt.Errorf("Task source origin: object requirement profile: %w", err)
	}
	wantProfile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementActorEntryABIV1|
			tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(*object.RequirementProfile, wantProfile) {
		return fmt.Errorf("Task source origin: object requirements changed")
	}
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(
		object.RData[:registryBytes],
	)
	if err != nil {
		return fmt.Errorf("Task source origin: P61 registry: %w", err)
	}
	if len(registry.Rows) != 1 || registry.Header.RowCount != 1 ||
		registry.Header.ActorRowCount != 0 || registry.Header.TaskRowCount != 1 {
		return fmt.Errorf("Task source origin: exact single Task P61 row is absent")
	}
	row := registry.Rows[0]
	wantABI, err := runtimeabi.BuildTaskOwnedEntryABIV2("[]u8")
	if err != nil {
		return err
	}
	wantCallABI, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleTaskLeafV3,
	)
	if err != nil {
		return err
	}
	resultDigest, err := taskSourceTextDigestV3(wantABI.ResultDescriptorDigest)
	if err != nil {
		return err
	}
	transferDigest, err := taskSourceTextDigestV3(wantABI.TransferPlanDigest)
	if err != nil {
		return err
	}
	symbol := object.Symbols[0]
	wantSymbol := "__tetra_task_program_leaf_v2_l" +
		hex.EncodeToString(row.EntryLogicalABIDigest[:])
	if row.EntryID != actorprogram.FirstEntryIDV1 ||
		row.Kind != actorprogram.EntryKindTaskV1 ||
		row.TaskResultDescriptorDigest != actorprogram.DigestV1(resultDigest) ||
		row.TaskResultTransferPlanDigest != actorprogram.DigestV1(transferDigest) ||
		symbol.Name != wantSymbol || symbol.Section != tobj.SymbolSectionCodeV1 ||
		symbol.Offset != 0 || !symbol.HasSignature || symbol.ParamSlots != 0 ||
		symbol.ReturnSlots != 1 || !symbol.HasContractDigest ||
		symbol.ContractDigest != [32]byte(row.EntryLogicalABIDigest) ||
		!symbol.HasCallABIDigest || symbol.CallABIDigest != wantCallABI {
		return fmt.Errorf("Task source origin: P61 row or specialized leaf symbol changed")
	}
	copy(origin.sourceDigest[:], object.RData[registryBytes:registryBytes+32])
	copy(origin.plirDigest[:], object.RData[registryBytes+32:registryBytes+64])
	var storedManifest [32]byte
	copy(storedManifest[:], object.RData[registryBytes+64:])
	if origin.sourceDigest == ([32]byte{}) || origin.plirDigest == ([32]byte{}) ||
		origin.manifest == ([32]byte{}) || storedManifest != origin.manifest {
		return fmt.Errorf("Task source origin: source, PLIR, or relocation identity is absent")
	}
	origin.entrySymbol = symbol.Name
	origin.rowBytes = row.Bytes()
	origin.control, err = inspectTaskSourceLeafCodeV3(
		object, origin.edges, origin.locator,
	)
	if err != nil {
		return err
	}
	origin.wire, err = tobj.MarshalObject(object)
	if err != nil {
		return fmt.Errorf("Task source origin: object wire: %w", err)
	}
	return nil
}

func inspectTaskSourceLeafCodeV3(
	object *tobj.Object,
	edges []tasksourceabi.TaskSourceEdgeV3,
	locator tasksourceabi.TaskSourceLocatorSiteV3,
) (taskSourceControlInventoryV3, error) {
	var inventory taskSourceControlInventoryV3
	if object == nil || len(object.Code) < 7 ||
		!bytes.Equal(object.Code[:3], []byte{0x4c, 0x8d, 0x1d}) ||
		!taskSourceZeroFieldV3(object.Code, 3) || locator.At < 3 ||
		uint64(locator.At)+4 > uint64(len(object.Code)) ||
		!bytes.Equal(object.Code[int(locator.At)-3:int(locator.At)], []byte{0x48, 0x8d, 0x3d}) ||
		!taskSourceZeroFieldV3(object.Code, int(locator.At)) {
		return inventory, fmt.Errorf("Task source origin: row or locator LEA preimage changed")
	}
	if err := validateTaskSourceLeafEdgeIdentitiesV3(edges, locator); err != nil {
		return inventory, err
	}
	expectedRelocs := make(map[uint32]tobj.Reloc, len(edges)+1)
	expectedRelocs[3] = tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: 3, Addend: actorprogram.HeaderBytesV1,
	}
	for _, edge := range edges {
		expectedRelocs[edge.At] = tobj.Reloc{
			Kind: tobj.RelocCallRel32, At: edge.At, Name: edge.Target,
		}
	}
	if len(object.Relocs) != len(expectedRelocs) {
		return inventory, fmt.Errorf("Task source origin: complete relocation inventory changed")
	}
	seenRelocs := make(map[uint32]bool, len(object.Relocs))
	for _, relocation := range object.Relocs {
		want, ok := expectedRelocs[relocation.At]
		if !ok || relocation != want || seenRelocs[relocation.At] ||
			relocation.At == locator.At {
			return inventory, fmt.Errorf(
				"Task source origin: extra, duplicate, or changed relocation",
			)
		}
		seenRelocs[relocation.At] = true
	}
	edgeAt := make(map[uint32]tasksourceabi.TaskSourceEdgeV3, len(edges))
	for _, edge := range edges {
		edgeAt[edge.At] = edge
	}
	starts := make(map[int]bool, len(object.Code)/3)
	var localTargets []int
	for at := 0; at < len(object.Code); {
		inst, err := x64decode.Decode(object.Code[at:])
		if err != nil || inst.Len <= 0 || inst.Len > 15 ||
			inst.Len > len(object.Code)-at || inst.Op == x64decode.OpInvalid {
			return inventory, fmt.Errorf(
				"Task source origin: undecodable instruction at %d: %v", at, err,
			)
		}
		starts[at] = true
		inventory.instructions++
		fieldAt := uint32(0)
		if inst.PCRel == 4 && inst.PCRelOff >= 0 && inst.PCRelOff+4 <= inst.Len {
			fieldAt = uint32(at + inst.PCRelOff)
		}
		if edge, external := edgeAt[fieldAt]; external {
			if (inst.Op != x64decode.OpCALL && inst.Op != x64decode.OpJMP) ||
				!taskSourceZeroFieldV3(object.Code, int(fieldAt)) ||
				(inst.Op == x64decode.OpCALL &&
					edge.Target != runtimeabi.MemoryRuntimeAllocateV2Symbol) ||
				(inst.Op == x64decode.OpJMP && edge.Target != taskSourceFatalSymbolV3) {
				return inventory, fmt.Errorf("Task source origin: external control site changed")
			}
			inventory.external++
			at += inst.Len
			continue
		}
		if inst.Op == x64decode.OpCALL || inst.Op == x64decode.OpJMP {
			if _, direct := inst.Args[0].Relative(); !direct {
				return inventory, fmt.Errorf("Task source origin: indirect control is not proved")
			}
		}
		for _, arg := range inst.Args {
			if _, rip := arg.RIPMemory(); rip {
				if fieldAt != 3 && fieldAt != locator.At {
					return inventory, fmt.Errorf(
						"Task source origin: unrecorded RIP-relative data site",
					)
				}
				continue
			}
			if relative, ok := arg.Relative(); ok {
				localTargets = append(localTargets, at+inst.Len+int(relative))
				inventory.localEdges++
			}
		}
		switch inst.Op {
		case x64decode.OpRET:
			inventory.returns++
		case x64decode.OpSYSCALL:
			inventory.syscalls++
		case x64decode.OpUD2, x64decode.OpHLT:
			inventory.traps++
		}
		at += inst.Len
	}
	for _, target := range localTargets {
		if !starts[target] {
			return inventory, fmt.Errorf(
				"Task source origin: local control enters an instruction interior",
			)
		}
	}
	want := taskSourceControlInventoryV3{
		instructions: 12643,
		localEdges:   511,
		external:     2,
		returns:      11,
		syscalls:     1,
		traps:        0,
	}
	if inventory != want || inventory.external != len(edges) {
		return inventory, fmt.Errorf(
			"Task source origin: control inventory changed: got %+v, want %+v",
			inventory,
			want,
		)
	}
	return inventory, nil
}

func validateTaskSourceLeafEdgeIdentitiesV3(
	edges []tasksourceabi.TaskSourceEdgeV3,
	locator tasksourceabi.TaskSourceLocatorSiteV3,
) error {
	if len(edges) != 2 || locator.At == 0 ||
		locator.Module != actorprogramrt.StartupLocatorPageModuleV2 ||
		locator.ObjectDigest == ([32]byte{}) {
		return fmt.Errorf("Task source origin: external edge or locator inventory is incomplete")
	}
	page, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		return err
	}
	pageWire, err := tobj.MarshalObject(page)
	if err != nil || sha256.Sum256(pageWire) != locator.ObjectDigest {
		return fmt.Errorf("Task source origin: locator constructor identity changed")
	}
	fatalABI, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleFatalV3,
	)
	if err != nil {
		return err
	}
	fatal, err := actorprogramrt.BuildFatalV2(0x400000, 0x500000)
	if err != nil {
		return err
	}
	messageAt := actorprogramrt.FatalMessageLEADisplacementOffsetV2
	clear(fatal.Code[messageAt : messageAt+4])
	wantAllocateABI := sha256.Sum256([]byte(
		"tetra.task.source.raw-allocate-call.v3\n" +
			"sysv=requested,alignment,domain,authority,out40;return=packed-status-u64\n",
	))
	seen := make(map[string]bool, len(edges))
	for _, edge := range edges {
		if edge.At == 0 || seen[edge.Target] || edge.ContractDigest == ([32]byte{}) ||
			edge.CallABIDigest == ([32]byte{}) || edge.CodeDigest == ([32]byte{}) {
			return fmt.Errorf("Task source origin: external edge identity is incomplete")
		}
		seen[edge.Target] = true
		switch edge.Target {
		case runtimeabi.MemoryRuntimeAllocateV2Symbol:
			// VerifyReplayV3 reconstructs this target through the stage-1
			// producer. Final placement independently compares the retained
			// digests with the pinned exact full Memory object and target Code.
			if edge.CallABIDigest != wantAllocateABI {
				return fmt.Errorf("Task source origin: allocate edge ABI changed")
			}
		case taskSourceFatalSymbolV3:
			if edge.ContractDigest != fatalABI || edge.CallABIDigest != fatalABI ||
				edge.CodeDigest != sha256.Sum256(fatal.Code) ||
				edge.ObjectDigest != ([32]byte{}) {
				return fmt.Errorf("Task source origin: fatal edge target changed")
			}
		default:
			return fmt.Errorf("Task source origin: foreign external edge %q", edge.Target)
		}
	}
	if !seen[runtimeabi.MemoryRuntimeAllocateV2Symbol] || !seen[taskSourceFatalSymbolV3] {
		return fmt.Errorf("Task source origin: required external edge is absent")
	}
	return nil
}

func taskSourceTargetCodeV3(
	object *tobj.Object,
	name string,
) (tobj.Symbol, []byte, error) {
	symbol, err := p68UniqueCodeSymbolV2(object, name)
	if err != nil {
		return tobj.Symbol{}, nil, err
	}
	end := len(object.Code)
	for _, next := range object.Symbols {
		if next.Section == tobj.SymbolSectionCodeV1 && next.Offset > symbol.Offset &&
			int(next.Offset) < end {
			end = int(next.Offset)
		}
	}
	if end <= int(symbol.Offset) {
		return tobj.Symbol{}, nil, fmt.Errorf("Task source origin: target Code extent is empty")
	}
	return symbol, append([]byte(nil), object.Code[symbol.Offset:end]...), nil
}

func taskSourceTextDigestV3(text string) ([32]byte, error) {
	var digest [32]byte
	if len(text) != 71 || text[:7] != "sha256:" {
		return digest, fmt.Errorf("Task source origin: noncanonical ABI digest")
	}
	raw, err := hex.DecodeString(text[7:])
	if err != nil {
		return digest, err
	}
	copy(digest[:], raw)
	return digest, nil
}

func taskSourceZeroFieldV3(code []byte, at int) bool {
	return at >= 0 && at+4 <= len(code) &&
		bytes.Equal(code[at:at+4], []byte{0, 0, 0, 0})
}

func taskSourceLeafOriginSealV3(origin *TaskSourceLeafOriginV3) ([32]byte, error) {
	if origin == nil {
		return [32]byte{}, fmt.Errorf("Task source origin: absent seal input")
	}
	wire, err := json.Marshal(struct {
		Object       []byte
		Entry        string
		Row          []byte
		Source, PLIR [32]byte
		Edges        []tasksourceabi.TaskSourceEdgeV3
		Locator      tasksourceabi.TaskSourceLocatorSiteV3
		Manifest     [32]byte
		Control      [6]int
	}{
		origin.wire, origin.entrySymbol, origin.rowBytes,
		origin.sourceDigest, origin.plirDigest, origin.edges,
		origin.locator, origin.manifest, [6]int{
			origin.control.instructions,
			origin.control.localEdges,
			origin.control.external,
			origin.control.returns,
			origin.control.syscalls,
			origin.control.traps,
		},
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task source origin: seal: %w", err)
	}
	return sha256.Sum256(wire), nil
}
