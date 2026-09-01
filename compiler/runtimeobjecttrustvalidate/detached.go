// Package runtimeobjecttrustvalidate exposes path-free validation of the
// compiler-owned runtime-object-trust closure to repository tools.
package runtimeobjecttrustvalidate

import internal "tetra_language/compiler/internal/runtimeobjecttrustvalidate"

// DetachedValidationV1 contains identities derived from one supplied runtime
// trust inventory, link-evidence document, and final ELF image.
type DetachedValidationV1 = internal.DetachedValidationV1

// ValidateDetachedV1 validates one exact runtime-object-trust transaction
// without a repository path, environment input, or network input.
func ValidateDetachedV1(
	inventoryRaw []byte,
	evidenceRaw []byte,
	binaryRaw []byte,
) (DetachedValidationV1, error) {
	return internal.ValidateDetachedV1(inventoryRaw, evidenceRaw, binaryRaw)
}
