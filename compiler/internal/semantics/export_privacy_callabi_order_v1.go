package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
)

// exportPrivacyCallABIOrderV1 keeps the CallABI v3 refusal of an @export
// function with normalized 'uses privacy', but reports it only after the
// signature, consent-token and secret-taint checks. Those checks name the
// exact privacy defect, so they must win over the generic ABI refusal. The
// 'uses mem' refusal still fires at signature time, as before.
type exportPrivacyCallABIOrderV1 struct {
	first error
}

// validateSignature runs the immediate CallABI v3 check without the privacy
// effect and records the deferred privacy refusal for an external function.
func (order *exportPrivacyCallABIOrderV1) validateSignature(
	fn *frontend.FuncDecl,
	external bool,
	effects []string,
) error {
	immediate := make([]string, 0, len(effects))
	privacy := false
	for _, effect := range effects {
		if strings.TrimSpace(effect) == "privacy" {
			privacy = true
			continue
		}
		immediate = append(immediate, effect)
	}
	if err := callabi.ValidateExternalMemoryCallABIV3(external, immediate); err != nil {
		return fmt.Errorf("%s: %w", frontend.FormatPos(fn.Pos), err)
	}
	if !privacy || order.first != nil {
		return nil
	}
	if err := callabi.ValidateExternalMemoryCallABIV3(external, []string{"privacy"}); err != nil {
		order.first = fmt.Errorf("%s: %w", frontend.FormatPos(fn.Pos), err)
	}
	return nil
}

// finish returns the first deferred privacy refusal, if any.
func (order *exportPrivacyCallABIOrderV1) finish() error {
	return order.first
}
