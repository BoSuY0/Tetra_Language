package runtimeabi

import "testing"

func TestIslandSanitizerDebugModeCatchesMetadataViolations(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	row := IslandMetadataRow{
		IslandID:       "island:buf",
		Epoch:          3,
		BaseID:         "base:buf",
		CursorBytes:    32,
		CapacityBytes:  32,
		TotalBytes:     48,
		QuotaBytes:     64,
		LiveState:      IslandLiveStateLive,
		AccountingKind: IslandAccountingQuotaChecked,
	}
	policy := RuntimeIslandSanitizerPolicy(IslandSanitizerModeDebug)
	if !policy.Enabled || policy.Mode != IslandSanitizerModeDebug {
		t.Fatalf("debug sanitizer policy = %+v, want enabled debug mode", policy)
	}

	access := IslandSanitizerAccess{
		ExpectedIslandID: "island:buf",
		PointerIslandID:  "island:buf",
		Epoch:            3,
		OffsetBytes:      8,
		AccessWidthBytes: 4,
	}
	if check := SanitizeIslandAccess(abi, policy, row, access); check.Decision != IslandRuntimeCheckKeep {
		t.Fatalf("valid debug access decision = %+v, want keep normal runtime check", check)
	}

	wrongID := access
	wrongID.ExpectedIslandID = "island:other"
	wrongID.PointerIslandID = "island:other"
	if check := SanitizeIslandAccess(abi, policy, row, wrongID); check.Trap != IslandSanitizerTrapWrongIslandID {
		t.Fatalf("wrong island id sanitizer check = %+v, want %s", check, IslandSanitizerTrapWrongIslandID)
	}

	staleEpoch := access
	staleEpoch.Epoch = 2
	if check := SanitizeIslandAccess(abi, policy, row, staleEpoch); check.Trap != IslandSanitizerTrapStaleEpoch {
		t.Fatalf("stale epoch sanitizer check = %+v, want %s", check, IslandSanitizerTrapStaleEpoch)
	}

	outOfBounds := access
	outOfBounds.OffsetBytes = 31
	outOfBounds.AccessWidthBytes = 4
	if check := SanitizeIslandAccess(abi, policy, row, outOfBounds); check.Trap != IslandSanitizerTrapBounds {
		t.Fatalf("bounds sanitizer check = %+v, want %s", check, IslandSanitizerTrapBounds)
	}

	crossIsland := access
	crossIsland.PointerIslandID = "island:other"
	if check := SanitizeIslandAccess(abi, policy, row, crossIsland); check.Trap != IslandSanitizerTrapCrossIslandPointer {
		t.Fatalf("cross-island sanitizer check = %+v, want %s", check, IslandSanitizerTrapCrossIslandPointer)
	}

	reset := row
	reset.LiveState = IslandLiveStateReset
	if check := SanitizeIslandAccess(abi, policy, reset, access); check.Trap != IslandSanitizerTrapUseAfterReset {
		t.Fatalf("reset island sanitizer check = %+v, want %s", check, IslandSanitizerTrapUseAfterReset)
	}
}

func TestIslandSanitizerReleaseErasesOnlyWithValidatedProof(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	policy := RuntimeIslandSanitizerPolicy(IslandSanitizerModeRelease)
	row := IslandMetadataRow{
		IslandID:      "island:buf",
		Epoch:         9,
		BaseID:        "base:buf",
		CursorBytes:   16,
		CapacityBytes: 16,
		TotalBytes:    32,
		LiveState:     IslandLiveStateLive,
	}
	access := IslandSanitizerAccess{
		ExpectedIslandID: "island:buf",
		PointerIslandID:  "island:buf",
		Epoch:            9,
		OffsetBytes:      4,
		AccessWidthBytes: 4,
	}

	if check := DecideIslandRuntimeCheckErasure(abi, policy, row, access, IslandRuntimeProof{}); check.Decision != IslandRuntimeCheckKeep {
		t.Fatalf("missing proof decision = %+v, want keep runtime check", check)
	}

	staleProof := IslandRuntimeProof{ProofID: "proof:stale", Kind: "bounds", IslandID: "island:buf", BaseID: "base:buf", Epoch: 8, Validated: true}
	if check := DecideIslandRuntimeCheckErasure(abi, policy, row, access, staleProof); check.Decision != IslandRuntimeCheckKeep || check.Trap != IslandSanitizerTrapProofMismatch {
		t.Fatalf("stale proof decision = %+v, want keep with %s", check, IslandSanitizerTrapProofMismatch)
	}

	proof := IslandRuntimeProof{ProofID: "proof:ok", Kind: "bounds", IslandID: "island:buf", BaseID: "base:buf", Epoch: 9, Validated: true}
	if check := DecideIslandRuntimeCheckErasure(abi, policy, row, access, proof); check.Decision != IslandRuntimeCheckErase {
		t.Fatalf("validated proof decision = %+v, want erase runtime check", check)
	}
}

func TestIslandSanitizerCatchesStorageProofMismatch(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	policy := RuntimeIslandSanitizerPolicy(IslandSanitizerModeDebug)
	row := IslandMetadataRow{
		IslandID:      "island:buf",
		Epoch:         4,
		BaseID:        "base:buf",
		CursorBytes:   8,
		CapacityBytes: 16,
		TotalBytes:    32,
		LiveState:     IslandLiveStateLive,
	}
	proof := IslandStorageProof{
		ProofID:      "proof:storage",
		IslandID:     "island:buf",
		Epoch:        4,
		BaseID:       "base:buf",
		StorageClass: "ExplicitIsland",
		ProofTarget:  "linux-x64",
		Validated:    true,
	}
	op := IslandStorageOperation{
		IslandID:     "island:buf",
		Epoch:        4,
		BaseID:       "base:buf",
		StorageClass: "heap",
		Target:       "linux-x64",
	}
	if check := SanitizeIslandStorageProof(abi, policy, row, op, proof); check.Trap != IslandSanitizerTrapStorageMismatch {
		t.Fatalf("storage mismatch sanitizer check = %+v, want %s", check, IslandSanitizerTrapStorageMismatch)
	}

	op.StorageClass = "ExplicitIsland"
	if check := SanitizeIslandStorageProof(abi, policy, row, op, proof); check.Decision != IslandRuntimeCheckKeep {
		t.Fatalf("matching storage proof decision = %+v, want keep runtime check", check)
	}
}
