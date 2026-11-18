package plir

import (
	"strings"

	"tetra_language/compiler/internal/semantics"
)

// optionalPayloadReturnDescriptorMatchV12 permits one authenticated descriptor
// change: a concrete consumed payload becomes the exact value child of the
// function's concrete optional result. The release use still names the live
// payload binding; the result root supplies the guarded physical ABI.
func (b *builder) optionalPayloadReturnDescriptorMatchV12(
	value string,
	role ReleaseUseRole,
	expectedDescriptorID string,
) bool {
	if b == nil || role != ReleaseUseTransfer || expectedDescriptorID == "" {
		return false
	}
	proof, proved := semantics.CheckedOptionalPayloadReturnV12(
		b.fn,
		b.funcs,
		b.types,
		b.releasePool.Descriptors,
	)
	if !proved || proof.ReturnDescriptorID != expectedDescriptorID {
		return false
	}
	binding, live := b.releaseBindingForValue(value)
	if !live || binding.TypeName != proof.ParameterType ||
		binding.DescriptorID != proof.ParameterDescriptorID ||
		!releaseOperationValueMatches(binding.ValueID, value) {
		return false
	}
	_, path, qualified := strings.Cut(binding.ValueID, ":")
	return qualified && path == proof.ParameterName
}
