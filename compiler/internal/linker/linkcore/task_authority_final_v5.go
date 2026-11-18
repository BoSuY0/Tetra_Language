package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"sync"

	"tetra_language/compiler/internal/asyncauthorityabi"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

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
