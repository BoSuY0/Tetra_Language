package actorprogramrt

import (
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

// A payload fragment has resolved internal branches and unresolved direct calls
// to the two owned hash helpers. It is private compiler state, never an object,
// imported function, serialized permit or source of runtime authority.
type payloadFragmentV2 struct {
	code []byte
	hash []nativePatchV2
}

func finishPayloadFragmentV2(e *nativeEmitterV2) (payloadFragmentV2, error) {
	var hash, local []nativePatchV2
	for _, patch := range e.patches {
		if patch.label == "sha256" || patch.label == "sha_segments" {
			if patch.offset < 1 || patch.offset+4 > len(e.code) ||
				e.code[patch.offset-1] != 0xe8 {
				return payloadFragmentV2{}, fmt.Errorf("P68 payload: invalid owned hash call")
			}
			hash = append(hash, patch)
		} else {
			local = append(local, patch)
		}
	}
	e.patches = local
	code, err := e.finish()
	if err != nil {
		return payloadFragmentV2{}, err
	}
	return payloadFragmentV2{code: code, hash: hash}, nil
}

func appendPayloadFragmentV2(e *nativeEmitterV2, label string, fragment payloadFragmentV2) {
	e.label(label)
	base := len(e.code)
	e.code = append(e.code, fragment.code...)
	for _, patch := range fragment.hash {
		patch.offset += base
		e.patches = append(e.patches, patch)
	}
}

// The enclosing owned Code slice contains one copy of each hash helper, even
// when several payload checks share it. All call targets remain inside it.
func finishOwnedPayloadChecksV2(e *nativeEmitterV2) ([]byte, error) {
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	segments, err := trustedunits.BuildOwnedSHA256SegmentsCodeV1()
	if err != nil {
		return nil, err
	}
	e.label("sha256")
	e.code = append(e.code, sha...)
	e.label("sha_segments")
	e.code = append(e.code, segments...)
	if len(e.code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		return nil, fmt.Errorf("P68 payload: owned Code exceeds provider bound")
	}
	return e.finish()
}
