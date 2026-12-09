package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"runtime"
	"sort"
	"sync"
	"tetra_language/compiler/codegen/backend/x64decode"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/asyncauthorityabi"
	"tetra_language/compiler/runtime/buildruntime/actorprogramrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/tasksourceabi"
	"tetra_language/compiler/sema/semantics"
	"weak"
)

const (
	taskAuthorityFinalModuleV4  = "__tetra_task_owned_source_leaf_v4"
	taskAuthorityFinalVersionV4 = "tetra-task-source-leaf-v4"
	taskAuthorityLocatorBytesV4 = 4096
	taskAuthorityPermitReadyV4  = 1
	taskAuthorityPermitUsedV4   = 2
)

// taskSourceLeafReplayV4 is the package-A post-validator leaf surface. It is
// comparison input only: the origin derives the expected V4 object from a
// separately captured V3 origin and refuses any other byte.
type taskSourceLeafReplayV4 interface {
	VerifyReplayV4(*semantics.CheckedProgram) error
	ObjectV4() (*tobj.Object, error)
	EdgesV4() []tasksourceabi.TaskSourceEdgeV3
	LocatorSiteV4() tasksourceabi.TaskSourceLocatorSiteV3
	RelocationManifestDigestV4() [32]byte
	PredecessorManifestDigestV4() [32]byte
	ActivationDigestV4() [32]byte
}

// taskAuthorityOwnerReplayV4 is the package-A closed construction surface.
type taskAuthorityOwnerReplayV4 interface {
	VerifyReplayV3(
		*semantics.CheckedProgram,
		*runtimeabi.ActorTaskMemoryIdentityCatalogV2,
		*runtimeabi.MemoryActorChildBindingCatalogV2,
	) error
	ObjectV3(runtimeabi.TaskOwnerObjectRoleV3) (*tobj.Object, error)
	ObjectSetV3() runtimeabi.TaskOwnerObjectDigestSetV3
	PrivateBindingSitesV3() []runtimeabi.TaskOwnerPrivateBindingSiteV3
}

// TaskSourceLeafOriginV4 retains one replayed V4 leaf whose bytes equal the
// independent derivation from a retained V3 origin. It is never a permit.
type TaskSourceLeafOriginV4 struct {
	leaf        taskSourceLeafReplayV4
	predecessor *TaskSourceLeafOriginV3
	checked     *semantics.CheckedProgram
	object      *tobj.Object
	wire        []byte
	postAt      int
	proofAt     uint32
	manifest    [32]byte
	seal        [32]byte
}

// CaptureTaskSourceLeafOriginV4 replays the V4 leaf, re-derives its complete
// object from the retained V3 origin and the replayed post-validator snapshot,
// and refuses any difference in Code, relocations, RData, or identity.
func CaptureTaskSourceLeafOriginV4(
	leaf taskSourceLeafReplayV4,
	predecessor *TaskSourceLeafOriginV3,
	checked *semantics.CheckedProgram,
) (*TaskSourceLeafOriginV4, error) {
	if !taskAuthorityPointerV4(leaf) || predecessor == nil || checked == nil ||
		predecessor.checked != checked {
		return nil, fmt.Errorf("Task authority final v4: leaf origin is absent")
	}
	if err := predecessor.verifyCurrentV3(); err != nil {
		return nil, fmt.Errorf("Task authority final v4: leaf predecessor: %w", err)
	}
	if err := leaf.VerifyReplayV4(checked); err != nil {
		return nil, fmt.Errorf("Task authority final v4: leaf replay: %w", err)
	}
	object, err := leaf.ObjectV4()
	if err != nil {
		return nil, fmt.Errorf("Task authority final v4: leaf object: %w", err)
	}
	want, postAt, proofAt, err := deriveTaskSourceLeafObjectV4(
		predecessor, leaf.RelocationManifestDigestV4(),
	)
	if err != nil {
		return nil, err
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, fmt.Errorf("Task authority final v4: leaf wire: %w", err)
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil || !bytes.Equal(wire, wantWire) {
		return nil, fmt.Errorf("Task authority final v4: leaf object differs from V3 derivation")
	}
	if leaf.PredecessorManifestDigestV4() != predecessor.manifest ||
		leaf.ActivationDigestV4() != actorprogramrt.PostValidatorActivationProofDigestV4() ||
		leaf.RelocationManifestDigestV4() == ([32]byte{}) ||
		!reflect.DeepEqual(leaf.EdgesV4(), predecessor.edges) ||
		leaf.LocatorSiteV4() != predecessor.locator {
		return nil, fmt.Errorf("Task authority final v4: leaf manifest or edge identity differs")
	}
	origin := &TaskSourceLeafOriginV4{
		leaf: leaf, predecessor: predecessor, checked: checked, object: object,
		wire: wire, postAt: postAt, proofAt: proofAt,
		manifest: leaf.RelocationManifestDigestV4(),
	}
	origin.seal = taskSourceLeafOriginSealV4(origin)
	return origin, nil
}

// ObjectV4 returns the retained object pointer. A byte-identical copy parsed
// later is not the retained origin.
func (origin *TaskSourceLeafOriginV4) ObjectV4() *tobj.Object {
	if origin == nil {
		return nil
	}
	return origin.object
}

func (origin *TaskSourceLeafOriginV4) verifyCurrentV4() error {
	if origin == nil || origin.object == nil || origin.predecessor == nil {
		return fmt.Errorf("Task authority final v4: leaf origin is absent")
	}
	if err := origin.predecessor.verifyCurrentV3(); err != nil {
		return fmt.Errorf("Task authority final v4: leaf predecessor: %w", err)
	}
	wire, err := tobj.MarshalObject(origin.object)
	if err != nil || !bytes.Equal(wire, origin.wire) ||
		taskSourceLeafOriginSealV4(origin) != origin.seal {
		return fmt.Errorf("Task authority final v4: retained leaf origin changed")
	}
	return nil
}

func deriveTaskSourceLeafObjectV4(
	predecessor *TaskSourceLeafOriginV3,
	manifest [32]byte,
) (*tobj.Object, int, uint32, error) {
	wire, err := tobj.MarshalObject(predecessor.object)
	if err != nil {
		return nil, 0, 0, err
	}
	object, err := tobj.ParseObject(wire)
	if err != nil {
		return nil, 0, 0, err
	}
	fresh, err := actorprogramrt.BuildActivationSnapshotV2(actorprogram.EntryKindTaskV1)
	if err != nil {
		return nil, 0, 0, err
	}
	post, err := actorprogramrt.BuildActivationPostValidatorSnapshotV4(
		actorprogram.EntryKindTaskV1,
	)
	if err != nil {
		return nil, 0, 0, err
	}
	freshAt := bytes.Index(object.Code, fresh)
	if freshAt < 0 || bytes.Index(object.Code[freshAt+1:], fresh) >= 0 {
		return nil, 0, 0, fmt.Errorf("Task authority final v4: V3 activation is not unique")
	}
	for len(object.Code)%16 != 0 {
		object.Code = append(object.Code, 0x90)
	}
	postAt := len(object.Code)
	object.Code = append(object.Code, post.Code...)
	count := 0
	for at := 0; at < postAt; {
		instruction, err := x64decode.Decode(object.Code[at:])
		if err != nil || instruction.Len == 0 || instruction.Op == x64decode.OpInvalid {
			return nil, 0, 0, fmt.Errorf("Task authority final v4: V3 Code is undecodable")
		}
		if instruction.Op == x64decode.OpCALL {
			relative, direct := instruction.Args[0].Relative()
			if direct && at+instruction.Len+int(relative) == freshAt {
				field := at + instruction.PCRelOff
				delta := int64(postAt) - int64(field+4)
				if delta < -1<<31 || delta > 1<<31-1 {
					return nil, 0, 0, fmt.Errorf("Task authority final v4: rel32 overflow")
				}
				binary.LittleEndian.PutUint32(
					object.Code[field:field+4], uint32(int32(delta)),
				)
				count++
			}
		}
		at += instruction.Len
	}
	if count != 2 {
		return nil, 0, 0, fmt.Errorf("Task authority final v4: activation call count is %d", count)
	}
	proofAt := uint32(postAt) + post.ProofStateRel32
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: proofAt,
		Name: runtimeabi.TaskOwnerNativeStateSymbolV3,
	})
	object.Module = taskAuthorityFinalModuleV4
	object.CompilerVersion = taskAuthorityFinalVersionV4
	registry := actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if len(object.RData) < registry {
		return nil, 0, 0, fmt.Errorf("Task authority final v4: V3 registry is truncated")
	}
	object.RData = append([]byte(nil), object.RData[:registry]...)
	for _, digest := range [][32]byte{
		predecessor.sourceDigest, predecessor.plirDigest, manifest,
	} {
		object.RData = append(object.RData, digest[:]...)
	}
	return object, postAt, proofAt, nil
}

func taskSourceLeafOriginSealV4(origin *TaskSourceLeafOriginV4) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-authority.leaf-origin.v4\x00"))
	h.Write(origin.predecessor.seal[:])
	h.Write(origin.wire)
	h.Write(origin.manifest[:])
	var word [8]byte
	binary.LittleEndian.PutUint64(word[:], uint64(origin.postAt))
	h.Write(word[:])
	binary.LittleEndian.PutUint64(word[:], uint64(origin.proofAt))
	h.Write(word[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// TaskAuthorityFinalInputV4 names one complete closed image: the startup main,
// the package-B producer and join, and the twelve package-A roles. Image must
// come from LinkX64ObjectsWithKernelNormalStackOriginCandidateV2 over exactly
// those objects. The struct is comparison input and selects nothing.
type TaskAuthorityFinalInputV4 struct {
	Image       *Result
	MainName    string
	Main        *tobj.Object
	Producer    *tobj.Object
	Join        *tobj.Object
	Owner       [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object
	Constructor taskAuthorityOwnerReplayV4
	Leaf        *TaskSourceLeafOriginV4
	Checked     *semantics.CheckedProgram
	Identity    *runtimeabi.ActorTaskMemoryIdentityCatalogV2
	Bindings    *runtimeabi.MemoryActorChildBindingCatalogV2
}

// TaskAuthorityFinalPatchV4 is one checked private rel32 value for Text.
type TaskAuthorityFinalPatchV4 struct {
	Kind       runtimeabi.TaskOwnerPrivateBindingKindV3
	SourceRole runtimeabi.TaskOwnerObjectRoleV3
	TargetRole runtimeabi.TaskOwnerObjectRoleV3
	TextAt     int
	Value      uint32
}

// TaskAuthorityFinalGrantV4 is the result of the one successful permit use.
// It carries the private patch list for the retained image and grants no
// selection or launch.
type TaskAuthorityFinalGrantV4 struct {
	patches []TaskAuthorityFinalPatchV4
	digest  [32]byte
}

func (grant *TaskAuthorityFinalGrantV4) PatchesV4() []TaskAuthorityFinalPatchV4 {
	if grant == nil {
		return nil
	}
	return append([]TaskAuthorityFinalPatchV4(nil), grant.patches...)
}

func (grant *TaskAuthorityFinalGrantV4) DigestV4() [32]byte {
	if grant == nil {
		return [32]byte{}
	}
	return grant.digest
}

// TaskAuthorityFinalPermitV4 is single-use. Its first consume attempt erases
// the retained input even when the attempt fails.
type TaskAuthorityFinalPermitV4 struct {
	noCopy  noCopyV1
	mu      sync.Mutex
	state   uint8
	input   TaskAuthorityFinalInputV4
	patches []TaskAuthorityFinalPatchV4
	digest  [32]byte
}

// taskAuthorityFinalIssuedV4 marks every retained image that already received
// a permit. The mark is never cleared while the image is reachable, so one
// image yields at most one permit and therefore at most one grant. The weak
// key does not keep the image alive; its cleanup drops the mark only after
// no caller can present that image again.
var taskAuthorityFinalIssuedV4 struct {
	mu     sync.Mutex
	images map[weak.Pointer[Result]]struct{}
}

func taskAuthorityFinalIssuedBeforeV4(image *Result) bool {
	if image == nil {
		return false
	}
	key := weak.Make(image)
	taskAuthorityFinalIssuedV4.mu.Lock()
	defer taskAuthorityFinalIssuedV4.mu.Unlock()
	_, issued := taskAuthorityFinalIssuedV4.images[key]
	return issued
}

// taskAuthorityFinalIssueV4 sets the once-only mark and reports whether this
// call set it.
func taskAuthorityFinalIssueV4(image *Result) bool {
	key := weak.Make(image)
	taskAuthorityFinalIssuedV4.mu.Lock()
	defer taskAuthorityFinalIssuedV4.mu.Unlock()
	if _, issued := taskAuthorityFinalIssuedV4.images[key]; issued {
		return false
	}
	if taskAuthorityFinalIssuedV4.images == nil {
		taskAuthorityFinalIssuedV4.images = make(map[weak.Pointer[Result]]struct{})
	}
	taskAuthorityFinalIssuedV4.images[key] = struct{}{}
	runtime.AddCleanup(image, func(key weak.Pointer[Result]) {
		taskAuthorityFinalIssuedV4.mu.Lock()
		defer taskAuthorityFinalIssuedV4.mu.Unlock()
		delete(taskAuthorityFinalIssuedV4.images, key)
	}, key)
	return true
}

// PrepareTaskAuthorityFinalPermitV4 checks the complete closed source set and
// returns exactly one permit for it. A second prepare for the same retained
// image is refused, before or after the first permit is used. It is an
// unselected inspection route.
func PrepareTaskAuthorityFinalPermitV4(
	input TaskAuthorityFinalInputV4,
) (*TaskAuthorityFinalPermitV4, error) {
	if taskAuthorityFinalIssuedBeforeV4(input.Image) {
		return nil, fmt.Errorf("Task authority final v4: image already received its permit")
	}
	patches, digest, err := checkTaskAuthorityFinalV4(input)
	if err != nil {
		return nil, err
	}
	if !taskAuthorityFinalIssueV4(input.Image) {
		return nil, fmt.Errorf("Task authority final v4: image received a concurrent permit")
	}
	return &TaskAuthorityFinalPermitV4{
		state: taskAuthorityPermitReadyV4, input: input,
		patches: patches, digest: digest,
	}, nil
}

// ConsumeV4 uses the permit once against the same objects and unchanged bytes.
func (permit *TaskAuthorityFinalPermitV4) ConsumeV4(
	input TaskAuthorityFinalInputV4,
) (*TaskAuthorityFinalGrantV4, error) {
	if permit == nil {
		return nil, fmt.Errorf("Task authority final v4: permit is absent")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != taskAuthorityPermitReadyV4 {
		return nil, fmt.Errorf("Task authority final v4: permit was already used")
	}
	bound, patches, digest := permit.input, permit.patches, permit.digest
	permit.state = taskAuthorityPermitUsedV4
	permit.input = TaskAuthorityFinalInputV4{}
	permit.patches = nil
	permit.digest = [32]byte{}
	if !taskAuthoritySameInputV4(bound, input) {
		return nil, fmt.Errorf("Task authority final v4: image or origin identity changed")
	}
	currentPatches, current, err := checkTaskAuthorityFinalV4(input)
	if err != nil {
		return nil, fmt.Errorf("Task authority final v4: retained input changed: %w", err)
	}
	if current != digest || !reflect.DeepEqual(currentPatches, patches) {
		return nil, fmt.Errorf("Task authority final v4: image or origin content changed")
	}
	return &TaskAuthorityFinalGrantV4{patches: patches, digest: digest}, nil
}

// readyV4 reports the retained input and digest of a READY permit without
// using it. It is the P3 async permit's read-only accessor.
func (permit *TaskAuthorityFinalPermitV4) readyV4() (
	TaskAuthorityFinalInputV4,
	[32]byte,
	bool,
) {
	if permit == nil {
		return TaskAuthorityFinalInputV4{}, [32]byte{}, false
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != taskAuthorityPermitReadyV4 {
		return TaskAuthorityFinalInputV4{}, [32]byte{}, false
	}
	return permit.input, permit.digest, true
}

// consumeForAsyncV4 is the P3 async permit's one use of this permit. It runs
// ConsumeV4 unchanged. Its only caller is asyncAuthorityPermitV3.consumeV3,
// and TestAsyncAuthorityPermitV3HasNoProductionCaller keeps that unselected.
func (permit *TaskAuthorityFinalPermitV4) consumeForAsyncV4(
	input TaskAuthorityFinalInputV4,
) (*TaskAuthorityFinalGrantV4, error) {
	return permit.ConsumeV4(input)
}

func taskAuthoritySameInputV4(left, right TaskAuthorityFinalInputV4) bool {
	if left.Image != right.Image || left.MainName != right.MainName ||
		left.Main != right.Main || left.Producer != right.Producer ||
		left.Join != right.Join || left.Leaf != right.Leaf ||
		left.Checked != right.Checked || left.Identity != right.Identity ||
		left.Bindings != right.Bindings || left.Owner != right.Owner ||
		!taskAuthorityPointerV4(left.Constructor) ||
		!taskAuthorityPointerV4(right.Constructor) {
		return false
	}
	l, r := reflect.ValueOf(left.Constructor), reflect.ValueOf(right.Constructor)
	return l.Type() == r.Type() && l.Pointer() == r.Pointer()
}

func taskAuthorityPointerV4(value any) bool {
	if value == nil {
		return false
	}
	reflected := reflect.ValueOf(value)
	return reflected.Kind() == reflect.Pointer && !reflected.IsNil()
}

type taskAuthorityPlacedV4 struct {
	object *tobj.Object
	place  p68ObjectPlacementV3
}

func checkTaskAuthorityFinalV4(
	input TaskAuthorityFinalInputV4,
) ([]TaskAuthorityFinalPatchV4, [32]byte, error) {
	var zero [32]byte
	fail := func(format string, args ...any) ([]TaskAuthorityFinalPatchV4, [32]byte, error) {
		return nil, zero, fmt.Errorf("Task authority final v4: "+format, args...)
	}
	if input.Checked == nil || input.Identity == nil || input.Bindings == nil ||
		!taskAuthorityPointerV4(input.Constructor) {
		return fail("A construction origin is absent")
	}
	if input.Leaf == nil || input.Leaf.checked != input.Checked {
		return fail("source leaf origin is absent")
	}
	if err := input.Leaf.verifyCurrentV4(); err != nil {
		return fail("source leaf origin: %v", err)
	}
	if err := input.Leaf.leaf.VerifyReplayV4(input.Checked); err != nil {
		return fail("source leaf replay: %v", err)
	}
	if input.Producer == nil || input.Join == nil {
		return fail("B producer or join origin is absent")
	}
	if err := trustedunits.ValidateTaskTerminalProducerObjectV4(input.Producer); err != nil {
		return fail("B producer origin: %v", err)
	}
	if err := asyncauthorityabi.ValidateTaskTerminalJoinObjectV3(input.Join); err != nil {
		return fail("B join origin: %v", err)
	}
	if input.Main == nil || input.MainName == "" {
		return fail("startup origin is absent")
	}
	constructor := input.Constructor
	if err := constructor.VerifyReplayV3(
		input.Checked, input.Identity, input.Bindings,
	); err != nil {
		return fail("A construction replay: %v", err)
	}
	set := constructor.ObjectSetV3()
	if err := set.ValidateV3(); err != nil {
		return fail("A object set: %v", err)
	}
	ownerWires := make([][]byte, len(input.Owner))
	for index, object := range input.Owner {
		role := runtimeabi.TaskOwnerObjectRoleV3(index + 1)
		if object == nil {
			return fail("A role %d origin is absent", role)
		}
		want, err := constructor.ObjectV3(role)
		if err != nil {
			return fail("A role %d origin: %v", role, err)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return fail("A role %d wire: %v", role, err)
		}
		wantWire, err := tobj.MarshalObject(want)
		if err != nil || !bytes.Equal(wire, wantWire) ||
			sha256.Sum256(wire) != set.ObjectDigestV3(role) {
			return fail("A role %d origin is foreign", role)
		}
		ownerWires[index] = wire
	}
	leafRole := runtimeabi.TaskOwnerObjectSourceLeafV3
	if input.Owner[leafRole-1] != input.Leaf.object ||
		!bytes.Equal(ownerWires[leafRole-1], input.Leaf.wire) {
		return fail("A source-leaf role is not the retained V4 leaf origin")
	}
	closed := []*tobj.Object{input.Main, input.Producer, input.Join}
	closed = append(closed, input.Owner[:]...)
	placed, err := taskAuthorityPlacementsV4(input.Image, closed)
	if err != nil {
		return fail("%v", err)
	}
	if err := checkTaskAuthorityStartupV4(input, placed); err != nil {
		return fail("%v", err)
	}
	if err := checkTaskAuthorityEdgesV4(input.Image, placed); err != nil {
		return fail("%v", err)
	}
	patches, err := taskAuthorityPrivatePatchesV4(input, set, placed)
	if err != nil {
		return fail("%v", err)
	}
	digest := taskAuthorityFinalDigestV4(input, set, placed, patches)
	return patches, digest, nil
}

func taskAuthorityPlacementsV4(
	image *Result,
	closed []*tobj.Object,
) (map[*tobj.Object]p68ObjectPlacementV3, error) {
	if image == nil || image.normalStackOriginLedgerV2 == nil {
		return nil, fmt.Errorf("retained final image is absent")
	}
	// The ledger also seals these fields. The direct checks run first so each
	// refusal names its own cause; the ledger check still runs before return.
	if len(image.ImportCalls) != 0 || len(image.IATRelocs) != 0 ||
		image.hasPrivateMemrtRoot || image.runtimeTrustOrdinary != nil {
		return nil, fmt.Errorf("final image has a foreign import or provider route")
	}
	ledger := image.normalStackOriginLedgerV2.placement
	if len(ledger.entries) != len(closed) {
		return nil, fmt.Errorf("final image object set is not the closed source set")
	}
	placed := make(map[*tobj.Object]p68ObjectPlacementV3, len(closed))
	for _, object := range closed {
		if _, duplicate := placed[object]; duplicate {
			return nil, fmt.Errorf("closed source object is duplicated")
		}
		place, err := ledger.placementForV3(object)
		if err != nil {
			return nil, fmt.Errorf("closed source object is not linked: %v", err)
		}
		if !taskAuthorityExtentV4(place.codeBase, len(object.Code), len(image.Text)) ||
			!taskAuthorityExtentV4(place.rdataBase, len(object.RData), len(image.RData)) ||
			!taskAuthorityExtentV4(place.dataBase, len(object.Data), len(image.Data)) ||
			(object.BSSBytes != 0 &&
				!taskAuthorityExtentV4(place.bssBase, int(object.BSSBytes), image.BSSSize)) {
			return nil, fmt.Errorf("closed source placement is out of range")
		}
		if !bytes.Equal(image.RData[place.rdataBase:place.rdataBase+len(object.RData)],
			object.RData) ||
			!bytes.Equal(image.Data[place.dataBase:place.dataBase+len(object.Data)],
				object.Data) {
			return nil, fmt.Errorf("closed source RData or Data bytes differ")
		}
		placed[object] = place
	}
	if err := image.normalStackOriginLedgerV2.validateCurrent(image); err != nil {
		return nil, err
	}
	return placed, nil
}

func taskAuthorityExtentV4(base, size, limit int) bool {
	return size == 0 || (base >= 0 && base <= limit && size <= limit-base)
}

func checkTaskAuthorityStartupV4(
	input TaskAuthorityFinalInputV4,
	placed map[*tobj.Object]p68ObjectPlacementV3,
) error {
	count := 0
	for _, symbol := range input.Main.Symbols {
		if symbol.Name != input.MainName {
			continue
		}
		count++
		at, ok := input.Image.Symbols[input.MainName]
		if symbol.Section != tobj.SymbolSectionCodeV1 || !ok ||
			at != placed[input.Main].codeBase+int(symbol.Offset) {
			return fmt.Errorf("startup origin does not own the entry symbol")
		}
	}
	if count != 1 || input.Main.BSSBytes != 0 {
		return fmt.Errorf("startup origin is not one ordinary entry object")
	}
	for _, object := range append([]*tobj.Object{input.Producer, input.Join},
		input.Owner[:]...) {
		for _, symbol := range object.Symbols {
			if symbol.Name == input.MainName {
				return fmt.Errorf("startup symbol is defined by a closed role")
			}
		}
	}
	return nil
}

// checkTaskAuthorityEdgesV4 accounts for every relocation field of every
// closed object and refuses every unpatched byte difference in Text.
func checkTaskAuthorityEdgesV4(
	image *Result,
	placed map[*tobj.Object]p68ObjectPlacementV3,
) error {
	owners := make(map[string]int, 512)
	for object, place := range placed {
		for _, symbol := range object.Symbols {
			if symbol.Section != tobj.SymbolSectionCodeV1 {
				continue
			}
			if _, duplicate := owners[symbol.Name]; duplicate {
				return fmt.Errorf("closed Code symbol %q is duplicated", symbol.Name)
			}
			owners[symbol.Name] = place.codeBase + int(symbol.Offset)
		}
	}
	bssRelocs := make(map[int]int, len(image.BSSRelocs))
	for _, reloc := range image.BSSRelocs {
		bssRelocs[reloc.At]++
	}
	rdataRelocs := make(map[int]int, len(image.RDataRelocs))
	for _, reloc := range image.RDataRelocs {
		rdataRelocs[reloc.At]++
	}
	dataRelocs := make(map[int]int, len(image.DataRelocs))
	for _, reloc := range image.DataRelocs {
		dataRelocs[reloc.At]++
	}
	dataSection := make(map[[3]int]int,
		len(image.DataFuncDispRelocs)+len(image.DataFuncAbsRelocs)+len(image.DataDataAbsRelocs))
	for _, reloc := range image.DataFuncDispRelocs {
		dataSection[[3]int{int(tobj.RelocDataFuncDisp32), reloc.At, reloc.TargetOff}]++
	}
	for _, reloc := range image.DataFuncAbsRelocs {
		dataSection[[3]int{int(tobj.RelocDataFuncAbs64), reloc.At, reloc.TargetOff}]++
	}
	for _, reloc := range image.DataDataAbsRelocs {
		dataSection[[3]int{int(tobj.RelocDataDataAbs64), reloc.At, reloc.TargetOff}]++
	}
	for object, place := range placed {
		fields := make(map[int]bool, len(object.Relocs)*4)
		for _, reloc := range object.Relocs {
			if width, ok := taskAuthorityDataSectionWidthV4(reloc.Kind); ok {
				target := place.codeBase + int(reloc.Addend)
				if reloc.Kind == tobj.RelocDataDataAbs64 {
					target = place.dataBase + int(reloc.Addend)
				}
				key := [3]int{int(reloc.Kind), place.dataBase + int(reloc.At), target}
				if uint64(reloc.At)+uint64(width) > uint64(len(object.Data)) ||
					dataSection[key] != 1 {
					return fmt.Errorf("Data-section edge of %q is not unique", object.Module)
				}
				continue
			}
			at := place.codeBase + int(reloc.At)
			if uint64(reloc.At)+4 > uint64(len(object.Code)) {
				return fmt.Errorf("edge field of %q is out of range", object.Module)
			}
			switch reloc.Kind {
			case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32:
				target, ok := owners[reloc.Name]
				if !ok || image.Symbols[reloc.Name] != target {
					return fmt.Errorf("edge %q of %q has a foreign target",
						reloc.Name, object.Module)
				}
				delta := int64(int32(binary.LittleEndian.Uint32(image.Text[at : at+4])))
				if int64(at)+4+delta != int64(target) {
					return fmt.Errorf("edge %q of %q is not resolved", reloc.Name, object.Module)
				}
			case tobj.RelocBSSDisp32:
				if bssRelocs[at] != 1 {
					return fmt.Errorf("NOBITS edge of %q is not unique", object.Module)
				}
			case tobj.RelocRDataDisp32:
				if rdataRelocs[at] != 1 {
					return fmt.Errorf("RData edge of %q is not unique", object.Module)
				}
			case tobj.RelocDataDisp32:
				if dataRelocs[at] != 1 {
					return fmt.Errorf("Data edge of %q is not unique", object.Module)
				}
			default:
				return fmt.Errorf("edge kind %d of %q is not admitted", reloc.Kind, object.Module)
			}
			for offset := 0; offset < 4; offset++ {
				if fields[int(reloc.At)+offset] {
					return fmt.Errorf("edge fields of %q overlap", object.Module)
				}
				fields[int(reloc.At)+offset] = true
			}
		}
		text := image.Text[place.codeBase : place.codeBase+len(object.Code)]
		for index := range object.Code {
			if !fields[index] && text[index] != object.Code[index] {
				return fmt.Errorf("unpatched Text of %q differs at %d", object.Module, index)
			}
		}
	}
	return nil
}

func taskAuthorityDataSectionWidthV4(kind tobj.RelocKind) (int, bool) {
	switch kind {
	case tobj.RelocDataFuncDisp32:
		return 4, true
	case tobj.RelocDataFuncAbs64, tobj.RelocDataDataAbs64:
		return 8, true
	}
	return 0, false
}

func taskAuthorityPrivatePatchesV4(
	input TaskAuthorityFinalInputV4,
	set runtimeabi.TaskOwnerObjectDigestSetV3,
	placed map[*tobj.Object]p68ObjectPlacementV3,
) ([]TaskAuthorityFinalPatchV4, error) {
	sites := input.Constructor.PrivateBindingSitesV3()
	if len(sites) < 5 || len(sites) > 256 {
		return nil, fmt.Errorf("private site inventory is incomplete")
	}
	image := input.Image
	layout := elf.LinuxX64LayoutV8(
		len(image.Text), len(image.RData), len(image.Data), false,
		elf.NOBITSRequest{Size: image.BSSSize, Align: image.BSSAlign},
	)
	rdataFromText := layout.RDataOffset - layout.CodeOffset
	bssFromText := layout.BSSOffset - layout.CodeOffset
	relocated := make(map[int]bool)
	for object, place := range placed {
		for _, reloc := range object.Relocs {
			if _, data := taskAuthorityDataSectionWidthV4(reloc.Kind); data {
				continue
			}
			for offset := 0; offset < 4; offset++ {
				relocated[place.codeBase+int(reloc.At)+offset] = true
			}
		}
	}
	seen := make(map[int]bool, len(sites))
	counts := make(map[runtimeabi.TaskOwnerPrivateBindingKindV3]int, 4)
	patches := make([]TaskAuthorityFinalPatchV4, 0, len(sites))
	for _, site := range sites {
		if site.SourceRole == 0 || site.SourceRole >= runtimeabi.TaskOwnerObjectRoleLimitV3 ||
			site.TargetRole == 0 || site.TargetRole >= runtimeabi.TaskOwnerObjectRoleLimitV3 {
			return nil, fmt.Errorf("private site role is invalid")
		}
		source := input.Owner[site.SourceRole-1]
		target := input.Owner[site.TargetRole-1]
		if site.TargetModule != target.Module ||
			site.SourceObjectDigest != set.ObjectDigestV3(site.SourceRole) ||
			site.TargetObjectDigest != set.ObjectDigestV3(site.TargetRole) ||
			site.SourceOffset < 3 || uint64(site.SourceOffset)+4 > uint64(len(source.Code)) {
			return nil, fmt.Errorf("private site identity differs")
		}
		at := placed[source].codeBase + int(site.SourceOffset)
		if seen[at] || relocated[at] || relocated[at+3] ||
			!bytes.Equal(image.Text[at:at+4], []byte{0, 0, 0, 0}) ||
			image.Text[at-2] != 0x8d || image.Text[at-3]&0xf8 != 0x48 ||
			image.Text[at-1]&0xc7 != 0x05 {
			return nil, fmt.Errorf("private source field is not a virgin RIP LEA")
		}
		seen[at] = true
		targetPlace := placed[target]
		var targetAt int
		switch site.Kind {
		case runtimeabi.TaskOwnerPrivateLocatorV3:
			if site.TargetRole != runtimeabi.TaskOwnerObjectLocatorPageV3 ||
				target.BSSBytes != taskAuthorityLocatorBytesV4 || site.TargetOffset != 0 ||
				(layout.BSSOffset+targetPlace.bssBase)%taskAuthorityLocatorBytesV4 != 0 {
				return nil, fmt.Errorf("private locator target differs")
			}
			targetAt = bssFromText + targetPlace.bssBase
		case runtimeabi.TaskOwnerPrivateReturnGateV3:
			if site.SourceRole != runtimeabi.TaskOwnerObjectRuntimeOwnerV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectSchedulerV3 ||
				uint64(site.TargetOffset) >= uint64(len(target.Code)) {
				return nil, fmt.Errorf("private return gate differs")
			}
			targetAt = targetPlace.codeBase + int(site.TargetOffset)
		case runtimeabi.TaskOwnerPrivateProviderBSSV3:
			if site.SourceRole != runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectMemoryProviderV3 ||
				source.BSSBytes != 0 || target.BSSBytes == 0 ||
				uint64(site.TargetOffset) >= uint64(target.BSSBytes) {
				return nil, fmt.Errorf("private provider lifecycle target differs")
			}
			targetAt = bssFromText + targetPlace.bssBase + int(site.TargetOffset)
		case runtimeabi.TaskOwnerPrivateSourceRegistryV4:
			if site.SourceRole != runtimeabi.TaskOwnerObjectSchedulerV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectSourceLeafV3 ||
				site.TargetOffset != 0 || len(target.RData) == 0 {
				return nil, fmt.Errorf("private source registry target differs")
			}
			targetAt = rdataFromText + targetPlace.rdataBase
		default:
			return nil, fmt.Errorf("private site kind differs")
		}
		counts[site.Kind]++
		delta := int64(targetAt) - int64(at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			return nil, fmt.Errorf("private target exceeds rel32")
		}
		patches = append(patches, TaskAuthorityFinalPatchV4{
			Kind: site.Kind, SourceRole: site.SourceRole, TargetRole: site.TargetRole,
			TextAt: at, Value: uint32(int32(delta)),
		})
	}
	if counts[runtimeabi.TaskOwnerPrivateLocatorV3] != 3 ||
		counts[runtimeabi.TaskOwnerPrivateReturnGateV3] != 1 ||
		counts[runtimeabi.TaskOwnerPrivateProviderBSSV3] == 0 ||
		counts[runtimeabi.TaskOwnerPrivateSourceRegistryV4] != 1 {
		return nil, fmt.Errorf("private role cardinality differs")
	}
	sort.Slice(patches, func(left, right int) bool {
		return patches[left].TextAt < patches[right].TextAt
	})
	return patches, nil
}

func taskAuthorityFinalDigestV4(
	input TaskAuthorityFinalInputV4,
	set runtimeabi.TaskOwnerObjectDigestSetV3,
	placed map[*tobj.Object]p68ObjectPlacementV3,
	patches []TaskAuthorityFinalPatchV4,
) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-authority.final-permit.v4\x00"))
	ledger := input.Image.normalStackOriginLedgerV2
	h.Write(ledger.finalSHA[:])
	h.Write(input.Leaf.seal[:])
	seal := set.DigestV3()
	h.Write(seal[:])
	h.Write([]byte(input.MainName))
	var word [8]byte
	closed := []*tobj.Object{input.Main, input.Producer, input.Join}
	closed = append(closed, input.Owner[:]...)
	for _, object := range closed {
		wire, _ := tobj.MarshalObject(object)
		digest := sha256.Sum256(wire)
		h.Write(digest[:])
		place := placed[object]
		for _, value := range []int{
			place.codeBase, place.rdataBase, place.dataBase, place.bssBase,
		} {
			binary.LittleEndian.PutUint64(word[:], uint64(int64(value)))
			h.Write(word[:])
		}
	}
	for _, patch := range patches {
		binary.LittleEndian.PutUint64(word[:], uint64(patch.TextAt))
		h.Write(word[:])
		binary.LittleEndian.PutUint32(word[:4], patch.Value)
		h.Write(word[:4])
		h.Write([]byte{byte(patch.Kind), byte(patch.SourceRole), byte(patch.TargetRole)})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// TaskAuthorityFinalInputV5 names one complete closed image of sixteen
// objects: C v4's fifteen (startup main, B producer and join, A's twelve
// roles) plus exactly one placed P3 async source leaf. Image must come from
// LinkX64ObjectsWithKernelNormalStackOriginCandidateV2 over exactly those
// objects. The struct is comparison input and selects nothing.
type TaskAuthorityFinalInputV5 struct {
	Base        TaskAuthorityFinalInputV4
	AsyncLeaf   *tobj.Object
	AsyncOrigin *AsyncSourceOriginV3
}

// TaskAuthorityFinalEdgeV5 is one resolved call edge of the async source leaf
// in the retained final image Text.
type TaskAuthorityFinalEdgeV5 struct {
	TextAt   int
	TargetAt int
	Name     string
}

// TaskAuthorityFinalGrantV5 is the result of the one successful C v5 permit
// use: A's private patch list, the async leaf's final placement and its
// resolved edges. It grants no selection or launch.
type TaskAuthorityFinalGrantV5 struct {
	patches []TaskAuthorityFinalPatchV4
	leafAt  int
	edges   []TaskAuthorityFinalEdgeV5
	digest  [32]byte
}

func (grant *TaskAuthorityFinalGrantV5) PatchesV5() []TaskAuthorityFinalPatchV4 {
	if grant == nil {
		return nil
	}
	return append([]TaskAuthorityFinalPatchV4(nil), grant.patches...)
}

func (grant *TaskAuthorityFinalGrantV5) LeafEdgesV5() []TaskAuthorityFinalEdgeV5 {
	if grant == nil {
		return nil
	}
	return append([]TaskAuthorityFinalEdgeV5(nil), grant.edges...)
}

// LeafCodeBaseV5 is the async leaf's Text offset, or -1 for an absent grant.
func (grant *TaskAuthorityFinalGrantV5) LeafCodeBaseV5() int {
	if grant == nil {
		return -1
	}
	return grant.leafAt
}

func (grant *TaskAuthorityFinalGrantV5) DigestV5() [32]byte {
	if grant == nil {
		return [32]byte{}
	}
	return grant.digest
}

// TaskAuthorityFinalPermitV5 is single-use. Its first consume attempt erases
// the retained input even when the attempt fails. It also yields at most one
// P3 async permit while READY.
type TaskAuthorityFinalPermitV5 struct {
	noCopy      noCopyV1
	mu          sync.Mutex
	state       uint8
	asyncIssued bool
	input       TaskAuthorityFinalInputV5
	patches     []TaskAuthorityFinalPatchV4
	leafAt      int
	edges       []TaskAuthorityFinalEdgeV5
	digest      [32]byte
}

// PrepareTaskAuthorityFinalPermitV5 checks the complete sixteen-object closed
// set and returns exactly one permit for it. It shares C v4's once-per-image
// mark, so one retained image yields at most one C permit of either version.
// It is an unselected inspection route.
func PrepareTaskAuthorityFinalPermitV5(
	input TaskAuthorityFinalInputV5,
) (*TaskAuthorityFinalPermitV5, error) {
	if taskAuthorityFinalIssuedBeforeV4(input.Base.Image) {
		return nil, fmt.Errorf("Task authority final v5: image already received its permit")
	}
	checked, err := checkTaskAuthorityFinalV5(input)
	if err != nil {
		return nil, err
	}
	if !taskAuthorityFinalIssueV4(input.Base.Image) {
		return nil, fmt.Errorf("Task authority final v5: image received a concurrent permit")
	}
	return &TaskAuthorityFinalPermitV5{
		state: taskAuthorityPermitReadyV4, input: input,
		patches: checked.patches, leafAt: checked.leafAt,
		edges: checked.edges, digest: checked.digest,
	}, nil
}

// ConsumeV5 uses the permit once against the same objects and unchanged bytes.
// A permit that already yielded its P3 async permit is reserved for that
// permit: a direct use is refused and still erases it.
func (permit *TaskAuthorityFinalPermitV5) ConsumeV5(
	input TaskAuthorityFinalInputV5,
) (*TaskAuthorityFinalGrantV5, error) {
	return permit.useV5(input, false)
}

func (permit *TaskAuthorityFinalPermitV5) useV5(
	input TaskAuthorityFinalInputV5,
	forAsync bool,
) (*TaskAuthorityFinalGrantV5, error) {
	if permit == nil {
		return nil, fmt.Errorf("Task authority final v5: permit is absent")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != taskAuthorityPermitReadyV4 {
		return nil, fmt.Errorf("Task authority final v5: permit was already used")
	}
	bound := permit.input
	want := taskAuthorityCheckedV5{
		patches: permit.patches, leafAt: permit.leafAt,
		edges: permit.edges, digest: permit.digest,
	}
	asyncIssued := permit.asyncIssued
	permit.state = taskAuthorityPermitUsedV4
	permit.input = TaskAuthorityFinalInputV5{}
	permit.patches = nil
	permit.leafAt = 0
	permit.edges = nil
	permit.digest = [32]byte{}
	if asyncIssued && !forAsync {
		return nil, fmt.Errorf("Task authority final v5: permit is reserved for its async permit")
	}
	if !asyncIssued && forAsync {
		return nil, fmt.Errorf("Task authority final v5: permit issued no async permit")
	}
	if !taskAuthoritySameInputV5(bound, input) {
		return nil, fmt.Errorf("Task authority final v5: image or origin identity changed")
	}
	current, err := checkTaskAuthorityFinalV5(input)
	if err != nil {
		return nil, fmt.Errorf("Task authority final v5: retained input changed: %w", err)
	}
	if current.digest != want.digest || current.leafAt != want.leafAt ||
		!reflect.DeepEqual(current.patches, want.patches) ||
		!reflect.DeepEqual(current.edges, want.edges) {
		return nil, fmt.Errorf("Task authority final v5: image or origin content changed")
	}
	return &TaskAuthorityFinalGrantV5{
		patches: want.patches, leafAt: want.leafAt, edges: want.edges, digest: want.digest,
	}, nil
}

// readyV5 reports the retained input and digest of a READY permit without
// using it. It is the P3 async permit's read-only accessor.
func (permit *TaskAuthorityFinalPermitV5) readyV5() (
	TaskAuthorityFinalInputV5,
	[32]byte,
	bool,
) {
	if permit == nil {
		return TaskAuthorityFinalInputV5{}, [32]byte{}, false
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != taskAuthorityPermitReadyV4 {
		return TaskAuthorityFinalInputV5{}, [32]byte{}, false
	}
	return permit.input, permit.digest, true
}

// issueAsyncV5 marks that this READY permit yielded its one P3 async permit.
// It reports false when the permit is not READY, the digest differs, or the
// mark was already set.
func (permit *TaskAuthorityFinalPermitV5) issueAsyncV5(digest [32]byte) bool {
	if permit == nil {
		return false
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != taskAuthorityPermitReadyV4 || permit.asyncIssued ||
		digest == ([32]byte{}) || digest != permit.digest {
		return false
	}
	permit.asyncIssued = true
	return true
}

// consumeForAsyncV5 is the P3 async permit's one use of this permit. It
// requires the async mark the P3 prepare set. Its only caller is
// asyncAuthorityPermitV5.consumeV5.
func (permit *TaskAuthorityFinalPermitV5) consumeForAsyncV5(
	input TaskAuthorityFinalInputV5,
) (*TaskAuthorityFinalGrantV5, error) {
	return permit.useV5(input, true)
}

func taskAuthoritySameInputV5(left, right TaskAuthorityFinalInputV5) bool {
	return taskAuthoritySameInputV4(left.Base, right.Base) &&
		left.AsyncLeaf == right.AsyncLeaf && left.AsyncOrigin == right.AsyncOrigin &&
		left.AsyncLeaf != nil && left.AsyncOrigin != nil
}

type taskAuthorityCheckedV5 struct {
	patches []TaskAuthorityFinalPatchV4
	leafAt  int
	edges   []TaskAuthorityFinalEdgeV5
	digest  [32]byte
}

func checkTaskAuthorityFinalV5(input TaskAuthorityFinalInputV5) (taskAuthorityCheckedV5, error) {
	fail := func(format string, args ...any) (taskAuthorityCheckedV5, error) {
		return taskAuthorityCheckedV5{}, fmt.Errorf("Task authority final v5: "+format, args...)
	}
	base := input.Base
	set, err := checkTaskAuthorityOriginsV5(base)
	if err != nil {
		return fail("%v", err)
	}
	origin := input.AsyncOrigin
	if origin == nil || input.AsyncLeaf == nil {
		return fail("async source leaf origin is absent")
	}
	if input.AsyncLeaf != origin.object {
		return fail("async source leaf is not the retained P3 origin")
	}
	if err := origin.verifyCurrentV3(); err != nil {
		return fail("async source leaf origin: %v", err)
	}
	if err := origin.VerifyReplayV3(origin.leaf, origin.certificate); err != nil {
		return fail("async source leaf replay: %v", err)
	}
	closed := []*tobj.Object{base.Main, base.Producer, base.Join}
	closed = append(closed, base.Owner[:]...)
	closed = append(closed, input.AsyncLeaf)
	placed, err := taskAuthorityPlacementsV4(base.Image, closed)
	if err != nil {
		return fail("%v", err)
	}
	if err := checkTaskAuthorityStartupV4(base, placed); err != nil {
		return fail("%v", err)
	}
	for _, symbol := range input.AsyncLeaf.Symbols {
		if symbol.Name == base.MainName {
			return fail("startup symbol is defined by the async source leaf")
		}
	}
	if err := checkTaskAuthorityEdgesV4(base.Image, placed); err != nil {
		return fail("%v", err)
	}
	leafAt := placed[input.AsyncLeaf].codeBase
	edges, err := taskAuthorityAsyncEdgesV5(input, closed[:len(closed)-1], leafAt)
	if err != nil {
		return fail("%v", err)
	}
	patches, err := taskAuthorityPrivatePatchesV4(base, set, placed)
	if err != nil {
		return fail("%v", err)
	}
	for _, patch := range patches {
		if patch.TextAt+4 > leafAt && patch.TextAt < leafAt+len(input.AsyncLeaf.Code) {
			return fail("private patch writes the async source leaf")
		}
	}
	digest := taskAuthorityFinalDigestV4(base, set, placed, patches)
	return taskAuthorityCheckedV5{
		patches: patches, leafAt: leafAt, edges: edges,
		digest: taskAuthorityFinalDigestV5(input, digest, placed, edges),
	}, nil
}

// checkTaskAuthorityOriginsV5 runs C v4's origin checks unchanged: A's
// constructor replay and twelve roles, the retained V4 Task source leaf, B's
// producer and join, and the startup object. It returns A's object set.
func checkTaskAuthorityOriginsV5(
	input TaskAuthorityFinalInputV4,
) (runtimeabi.TaskOwnerObjectDigestSetV3, error) {
	var set runtimeabi.TaskOwnerObjectDigestSetV3
	if input.Checked == nil || input.Identity == nil || input.Bindings == nil ||
		!taskAuthorityPointerV4(input.Constructor) {
		return set, fmt.Errorf("A construction origin is absent")
	}
	if input.Leaf == nil || input.Leaf.checked != input.Checked {
		return set, fmt.Errorf("source leaf origin is absent")
	}
	if err := input.Leaf.verifyCurrentV4(); err != nil {
		return set, fmt.Errorf("source leaf origin: %v", err)
	}
	if err := input.Leaf.leaf.VerifyReplayV4(input.Checked); err != nil {
		return set, fmt.Errorf("source leaf replay: %v", err)
	}
	if input.Producer == nil || input.Join == nil {
		return set, fmt.Errorf("B producer or join origin is absent")
	}
	if err := trustedunits.ValidateTaskTerminalProducerObjectV4(input.Producer); err != nil {
		return set, fmt.Errorf("B producer origin: %v", err)
	}
	if err := asyncauthorityabi.ValidateTaskTerminalJoinObjectV3(input.Join); err != nil {
		return set, fmt.Errorf("B join origin: %v", err)
	}
	if input.Main == nil || input.MainName == "" {
		return set, fmt.Errorf("startup origin is absent")
	}
	constructor := input.Constructor
	if err := constructor.VerifyReplayV3(
		input.Checked, input.Identity, input.Bindings,
	); err != nil {
		return set, fmt.Errorf("A construction replay: %v", err)
	}
	set = constructor.ObjectSetV3()
	if err := set.ValidateV3(); err != nil {
		return set, fmt.Errorf("A object set: %v", err)
	}
	var leafWire []byte
	for index, object := range input.Owner {
		role := runtimeabi.TaskOwnerObjectRoleV3(index + 1)
		if object == nil {
			return set, fmt.Errorf("A role %d origin is absent", role)
		}
		want, err := constructor.ObjectV3(role)
		if err != nil {
			return set, fmt.Errorf("A role %d origin: %v", role, err)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return set, fmt.Errorf("A role %d wire: %v", role, err)
		}
		wantWire, err := tobj.MarshalObject(want)
		if err != nil || !bytes.Equal(wire, wantWire) ||
			sha256.Sum256(wire) != set.ObjectDigestV3(role) {
			return set, fmt.Errorf("A role %d origin is foreign", role)
		}
		if role == runtimeabi.TaskOwnerObjectSourceLeafV3 {
			leafWire = wire
		}
	}
	leafRole := runtimeabi.TaskOwnerObjectSourceLeafV3
	if input.Owner[leafRole-1] != input.Leaf.object || !bytes.Equal(leafWire, input.Leaf.wire) {
		return set, fmt.Errorf("A source-leaf role is not the retained V4 leaf origin")
	}
	return set, nil
}

// taskAuthorityAsyncEdgesV5 requires every async leaf edge to be a call to
// the one fifteen-object closed definer of its symbol, resolved in Text. The
// generic edge check already proved resolution; this check names the definer
// and refuses an edge that the leaf resolves to itself.
func taskAuthorityAsyncEdgesV5(
	input TaskAuthorityFinalInputV5,
	definers []*tobj.Object,
	leafAt int,
) ([]TaskAuthorityFinalEdgeV5, error) {
	image := input.Base.Image
	leaf := input.AsyncLeaf
	if len(leaf.Relocs) == 0 {
		return nil, fmt.Errorf("async source leaf has no closed edge")
	}
	edges := make([]TaskAuthorityFinalEdgeV5, 0, len(leaf.Relocs))
	for _, reloc := range leaf.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 {
			return nil, fmt.Errorf("async source leaf edge kind %d is not a call", reloc.Kind)
		}
		count := 0
		for _, object := range definers {
			for _, symbol := range object.Symbols {
				if symbol.Name == reloc.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
					count++
				}
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("async source leaf edge %q has no unique closed definer",
				reloc.Name)
		}
		at := leafAt + int(reloc.At)
		delta := int64(int32(binary.LittleEndian.Uint32(image.Text[at : at+4])))
		edges = append(edges, TaskAuthorityFinalEdgeV5{
			TextAt: at, TargetAt: int(int64(at) + 4 + delta), Name: reloc.Name,
		})
	}
	return edges, nil
}

func taskAuthorityFinalDigestV5(
	input TaskAuthorityFinalInputV5,
	baseDigest [32]byte,
	placed map[*tobj.Object]p68ObjectPlacementV3,
	edges []TaskAuthorityFinalEdgeV5,
) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-authority.final-permit.v5\x00"))
	h.Write(baseDigest[:])
	h.Write(input.AsyncOrigin.seal[:])
	wire, _ := tobj.MarshalObject(input.AsyncLeaf)
	digest := sha256.Sum256(wire)
	h.Write(digest[:])
	var word [8]byte
	place := placed[input.AsyncLeaf]
	for _, value := range []int{place.codeBase, place.rdataBase, place.dataBase, place.bssBase} {
		binary.LittleEndian.PutUint64(word[:], uint64(int64(value)))
		h.Write(word[:])
	}
	for _, edge := range edges {
		binary.LittleEndian.PutUint64(word[:], uint64(edge.TextAt))
		h.Write(word[:])
		binary.LittleEndian.PutUint64(word[:], uint64(int64(edge.TargetAt)))
		h.Write(word[:])
		h.Write([]byte(edge.Name))
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
