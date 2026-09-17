package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

func VerifyLeafDropOperationV1(binding ReleaseBindingV1, path string, op Operation) error {
	if op.Kind != OpRelease || !releaseLeafOperationMatchesV1(binding.ValueID, path, op.Inputs) {
		return fmt.Errorf("plir: partial drop scope does not match source operation")
	}
	return nil
}

func (b *builder) partialLeafDropUseV1(input string) (ReleaseUseV1, bool) {
	root, tail, field := strings.Cut(input, ".")
	if !field || b.releaseLifecycleHasControlFlow() {
		return ReleaseUseV1{}, false
	}
	binding, ok := b.releaseBindingForValue(root)
	if !ok {
		return ReleaseUseV1{}, false
	}
	path := canonicalSourceFieldPathV1(tail)
	if err := releasecontract.ValidateLeafDropV1(binding, path,
		releaseDescriptorsInPool(b.releasePool)); err != nil {
		return ReleaseUseV1{}, false
	}
	use, ok := b.releaseUseForValue(root, ReleaseUseDrop)
	use.LeafPath = path
	return use, ok // The parent and its siblings remain live until root cleanup.
}

func canonicalSourceFieldPathV1(tail string) string {
	path := ""
	for _, field := range strings.Split(tail, ".") {
		if field == "" {
			return ""
		}
		path = releasecontract.AppendReleasePathSegmentV1(path, field)
	}
	return path
}

func releaseLeafOperationMatchesV1(bindingValue, leafPath string, inputs []string) bool {
	if len(inputs) != 1 {
		return false
	}
	root, tail, field := strings.Cut(inputs[0], ".")
	return field && releaseOperationValueMatches(bindingValue, root) &&
		canonicalSourceFieldPathV1(tail) == leafPath
}
