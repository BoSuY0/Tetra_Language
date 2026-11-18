package linkcore

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"sync"

	"tetra_language/compiler/internal/format/tobj"
)

// The P3 v5 permit binds the async source continuation to C's v5 final permit,
// whose closed set places the async source leaf. Its denials are exact.
const (
	AsyncAuthorityCPermitAbsentV5  = "async authority v5: C v5 final permit is absent"
	AsyncAuthorityCPermitUsedV5    = "async authority v5: C v5 final permit was already used"
	AsyncAuthorityCPermitForeignV5 = "async authority v5: C v5 final permit is bound " +
		"to another image or origin"
	AsyncAuthorityCImageChangedV5 = "async authority v5: C v5 closed image content changed"
	AsyncAuthorityLeafUnplacedV5  = "async authority v5: C v5 closed image has no async " +
		"source leaf placement"
	AsyncAuthorityCPermitIssuedV5 = "async authority v5: C v5 final permit already " +
		"yielded its async permit"
)

// asyncAuthorityPermitInputV5 joins one retained P1/P2 source binding of the
// final image Text with Package C's v5 final permit for that image.
type asyncAuthorityPermitInputV5 struct {
	origin  *AsyncSourceOriginV3
	binding *AsyncSourceCodeBindingV3
	cPermit *TaskAuthorityFinalPermitV5
	cInput  TaskAuthorityFinalInputV5
}

type asyncAuthorityPermitV5 struct {
	noCopy        noCopyV1
	mu            sync.Mutex
	state         uint8
	cPermit       *TaskAuthorityFinalPermitV5
	cInput        TaskAuthorityFinalInputV5
	origin        *AsyncSourceOriginV3
	binding       *AsyncSourceCodeBindingV3
	authoritySeal [32]byte
}

// asyncAuthorityGrantV5 is the one successful P3 v5 use: C's v5 grant and the
// async leaf's checked edge patches. It selects and launches nothing.
type asyncAuthorityGrantV5 struct {
	c       *TaskAuthorityFinalGrantV5
	patches []AsyncSourcePatchV3
}

// prepareAsyncAuthorityPermitV5 is the private future creator. It checks C's
// READY v5 permit and the same closed image without using C, then marks C's
// permit so it yields exactly one async permit.
func prepareAsyncAuthorityPermitV5(
	input asyncAuthorityPermitInputV5,
) (*asyncAuthorityPermitV5, error) {
	if input.origin == nil || input.binding == nil || input.binding.origin != input.origin {
		return nil, fmt.Errorf("async authority v5: source binding is absent")
	}
	if err := input.origin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := input.binding.VerifyV3(); err != nil {
		return nil, err
	}
	if input.cPermit == nil {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitAbsentV5)
	}
	bound, boundDigest, ready := input.cPermit.readyV5()
	if !ready {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitUsedV5)
	}
	if !taskAuthoritySameInputV5(bound, input.cInput) ||
		input.cInput.AsyncOrigin != input.origin {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitForeignV5)
	}
	digest, err := asyncAuthorityClosedImageV5(input.cInput, boundDigest)
	if err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV5(input.cInput, input.origin, input.binding); err != nil {
		return nil, err
	}
	if !input.cPermit.issueAsyncV5(digest) {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitIssuedV5)
	}
	permit := &asyncAuthorityPermitV5{
		state:   asyncAuthorityPermitReadyV3,
		cPermit: input.cPermit,
		cInput:  input.cInput,
		origin:  input.origin,
		binding: input.binding,
	}
	permit.authoritySeal = asyncAuthoritySealV5(input.origin, input.binding, digest)
	return permit, nil
}

// consumeV5 erases this permit first and then uses C's v5 permit exactly
// once, so a later failure can reuse neither single-use authority.
func (permit *asyncAuthorityPermitV5) consumeV5(
	cInput TaskAuthorityFinalInputV5,
	binding *AsyncSourceCodeBindingV3,
) (*asyncAuthorityGrantV5, error) {
	if permit == nil {
		return nil, fmt.Errorf("async authority v5: missing single-use permit")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != asyncAuthorityPermitReadyV3 {
		return nil, fmt.Errorf("async authority v5: permit was already consumed")
	}
	cPermit := permit.cPermit
	boundC := permit.cInput
	boundOrigin := permit.origin
	boundBinding := permit.binding
	boundSeal := permit.authoritySeal
	permit.state = asyncAuthorityPermitUsedV3
	permit.cPermit = nil
	permit.cInput = TaskAuthorityFinalInputV5{}
	permit.origin = nil
	permit.binding = nil
	permit.authoritySeal = [32]byte{}
	grant, err := cPermit.consumeForAsyncV5(cInput)
	if err != nil {
		return nil, fmt.Errorf("async authority v5: C v5 permit use: %w", err)
	}
	if !taskAuthoritySameInputV5(boundC, cInput) || boundOrigin == nil ||
		cInput.AsyncOrigin != boundOrigin || binding == nil || boundBinding != binding {
		return nil, fmt.Errorf("async authority v5: retained authority identity changed")
	}
	if err := boundOrigin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := binding.VerifyV3(); err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV5(cInput, boundOrigin, binding); err != nil {
		return nil, err
	}
	want := asyncAuthoritySealV5(boundOrigin, binding, grant.DigestV5())
	if boundSeal == ([32]byte{}) || want != boundSeal {
		return nil, fmt.Errorf("async authority v5: retained authority content changed")
	}
	patches := binding.PatchesV3()
	edges := grant.LeafEdgesV5()
	if len(patches) != len(edges) {
		return nil, fmt.Errorf("async authority v5: leaf patches differ from C v5 edges")
	}
	for index, patch := range patches {
		edge := edges[index]
		if patch.At != edge.TextAt || patch.TargetAt != edge.TargetAt ||
			patch.Name != edge.Name {
			return nil, fmt.Errorf("async authority v5: leaf patches differ from C v5 edges")
		}
	}
	return &asyncAuthorityGrantV5{c: grant, patches: patches}, nil
}

// asyncAuthorityClosedImageV5 reruns C's complete sixteen-object check.
// Missing or foreign B, A, startup, async leaf, edge, or placement origins
// deny with C's message.
func asyncAuthorityClosedImageV5(
	cInput TaskAuthorityFinalInputV5,
	boundDigest [32]byte,
) ([32]byte, error) {
	checked, err := checkTaskAuthorityFinalV5(cInput)
	if err != nil {
		return [32]byte{}, fmt.Errorf("async authority v5: C v5 closed image: %w", err)
	}
	if boundDigest == ([32]byte{}) || checked.digest != boundDigest {
		return [32]byte{}, fmt.Errorf("%s", AsyncAuthorityCImageChangedV5)
	}
	return checked.digest, nil
}

// asyncAuthorityJoinV5 requires every source edge to target the one closed C
// object that defines it, at that object's C placement, and the binding to
// be the C image Text itself with the leaf at its C placement.
func asyncAuthorityJoinV5(
	cInput TaskAuthorityFinalInputV5,
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
) error {
	image := cInput.Base.Image
	if origin == nil || binding == nil || binding.origin != origin ||
		image == nil || image.normalStackOriginLedgerV2 == nil {
		return fmt.Errorf("async authority v5: source binding is absent")
	}
	if cInput.AsyncOrigin != origin || cInput.AsyncLeaf != origin.object {
		return fmt.Errorf("async authority v5: source binding is not the C v5 async leaf")
	}
	base := cInput.Base
	closed := []*tobj.Object{base.Main, base.Producer, base.Join}
	closed = append(closed, base.Owner[:]...)
	for _, target := range binding.targets {
		var definer *tobj.Object
		for _, object := range closed {
			for _, symbol := range object.Symbols {
				if symbol.Name != target.Name || symbol.Section != tobj.SymbolSectionCodeV1 {
					continue
				}
				if definer != nil {
					return fmt.Errorf(
						"async authority v5: target %q has two C v5 closed definers",
						target.Name,
					)
				}
				definer = object
			}
		}
		if definer == nil || target.Object != definer {
			return fmt.Errorf(
				"async authority v5: target %q is not its C v5 closed definer",
				target.Name,
			)
		}
	}
	ledger := image.normalStackOriginLedgerV2.placement
	place, err := ledger.placementForV3(origin.object)
	if err != nil {
		return fmt.Errorf("%s", AsyncAuthorityLeafUnplacedV5)
	}
	if binding.sourceAt != place.codeBase {
		return fmt.Errorf("async authority v5: source binding is not at the C v5 leaf placement")
	}
	if !bytes.Equal(binding.code, image.Text) {
		return fmt.Errorf("async authority v5: source binding is not the C v5 image Text")
	}
	for _, target := range binding.targets {
		targetPlace, err := ledger.placementForV3(target.Object)
		if err != nil || targetPlace.codeBase != target.CodeOffset {
			return fmt.Errorf(
				"async authority v5: target %q is not at its C v5 placement",
				target.Name,
			)
		}
	}
	return nil
}

func asyncAuthoritySealV5(
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
	cDigest [32]byte,
) [32]byte {
	seal := append([]byte("tetra.async-authority.permit.v5\x00"), origin.seal[:]...)
	seal = append(seal, binding.seal[:]...)
	return sha256.Sum256(append(seal, cDigest[:]...))
}
