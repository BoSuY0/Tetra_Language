package execkernel

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

// BuildActorReactorFDOwnerProcessImageNativeCandidateV4 is unselected. Its
// private emitter authors the process-image Memory reclaim edge. The five
// other Memory operations and every native phase/syscall predicate remain
// exact. No caller supplies a callee, resource row, digest, or policy.
//
// Data, return symbols, and BSS ownership retain their genuine V3 origins.
// The new module/compiler identity describes this actual constructor. It is
// not a linker alias, copied object, post-auth rewrite, or runtime permit.
func BuildActorReactorFDOwnerProcessImageNativeCandidateV4() (*tobj.Object, error) {
	object, _, err := buildActorReactorFDOwnerNativeVariantV3(actorReactorNativeProcessImageV4)
	return object, err
}

// ActorReactorFDOwnerProcessImageNativeCandidateSitesV4 returns detached
// observations from this same emitter. They issue no origin or reclaim right.
func ActorReactorFDOwnerProcessImageNativeCandidateSitesV4() (
	ActorReactorFDOwnerNativeSitesV3,
	error,
) {
	_, sites, err := buildActorReactorFDOwnerNativeVariantV3(actorReactorNativeProcessImageV4)
	return sites, err
}

// ValidateActorReactorFDOwnerProcessImageNativeCandidateV4 accepts only the
// complete wire recreated by this fixed constructor. Planned resource or
// lifecycle proof does not arm any emitted zero-default gate.
func ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("reactor process-image native candidate is absent")
	}
	want, err := BuildActorReactorFDOwnerProcessImageNativeCandidateV4()
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("reactor process-image native candidate differs from closed constructor")
	}
	return nil
}
