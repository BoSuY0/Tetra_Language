package actors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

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
