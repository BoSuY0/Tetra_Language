package controlseal

import runtimeobjecttrustvalidate "tetra_language/compiler/runtimeobjecttrustvalidate"

// RuntimeTrustStaticClosureV8 is the detached runtime-object-trust identity
// bound to the exact candidate image before any protected child starts.
type RuntimeTrustStaticClosureV8 struct {
	Validation runtimeobjecttrustvalidate.DetachedValidationV1
}

// ValidateRuntimeTrustStaticInputsV8 validates the supplied runtime-trust
// inventory and link evidence against the exact candidate ELF bytes. It does
// not accept or discover a repository path.
func ValidateRuntimeTrustStaticInputsV8(
	inputs RuntimeInputBytesV8,
) (RuntimeTrustStaticClosureV8, error) {
	validation, err := runtimeobjecttrustvalidate.ValidateDetachedV1(
		inputs.RTMManifest,
		inputs.RTMLinkEvidence,
		inputs.CandidateELF,
	)
	if err != nil {
		return RuntimeTrustStaticClosureV8{}, failure(
			"CSE3001",
			"static runtime-trust closure: %v",
			err,
		)
	}
	return RuntimeTrustStaticClosureV8{Validation: validation}, nil
}
