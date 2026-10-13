package linkcore

import "tetra_language/compiler/internal/format/tobj"

// InspectX64ObjectsForRuntimeTrustV1 performs the preliminary ordinary layout
// used only to choose and validate an RTM profile. Its private-root addresses
// are not executable authority. The caller must discard this Code and perform
// LinkX64ObjectsWithRuntimeTrustPlanV1 before producing an executable image.
// Legacy image linkers deliberately use LinkX64Objects instead.
func InspectX64ObjectsForRuntimeTrustV1(
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	return linkX64ObjectsV1(objects, nil, nil, true, mainName,
		entryStub, entryStubCallAt, entryOffset, expectedEntryParamSlots...)
}
