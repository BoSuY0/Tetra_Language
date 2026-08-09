package runtimeabi

import (
	"strings"
	"testing"
)

func TestRuntimeIslandMetadataABIDefinesLinuxX64Table(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	if err := ValidateRuntimeIslandMetadataABI(abi); err != nil {
		t.Fatalf("ValidateRuntimeIslandMetadataABI: %v", err)
	}
	if abi.Schema != IslandMetadataSchemaV1 {
		t.Fatalf("schema = %q, want %q", abi.Schema, IslandMetadataSchemaV1)
	}
	if abi.Target != IslandMetadataTargetLinuxX64 {
		t.Fatalf("target = %q, want %q", abi.Target, IslandMetadataTargetLinuxX64)
	}
	if abi.TableSymbol != "__tetra_island_table" {
		t.Fatalf("table symbol = %q, want __tetra_island_table", abi.TableSymbol)
	}
	for _, hook := range RequiredIslandMetadataHooks() {
		if !abi.HasHook(hook) {
			t.Fatalf("metadata ABI missing hook %s", hook)
		}
	}
	if abi.DebugHeader.CursorOffset != IslandDebugHeaderCursorOffset ||
		abi.DebugHeader.CapacityOffset != IslandDebugHeaderCapacityOffset ||
		abi.DebugHeader.TotalBytesOffset != IslandDebugHeaderTotalBytesOffset ||
		abi.DebugHeader.LiveStateOffset != IslandDebugHeaderLiveStateOffset {
		t.Fatalf("debug header layout = %+v, want cursor/capacity/total/live offsets", abi.DebugHeader)
	}
}

func TestRuntimeIslandMetadataABIRejectsWeakSpecs(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	abi.Hooks = removeIslandMetadataHook(abi.Hooks, IslandMetadataHookEpoch)
	err := ValidateRuntimeIslandMetadataABI(abi)
	if err == nil || !strings.Contains(err.Error(), "epoch") {
		t.Fatalf("ValidateRuntimeIslandMetadataABI error = %v, want epoch hook diagnostic", err)
	}

	abi = RuntimeIslandMetadataABI("linux-x64")
	abi.Target = "wasm32-wasi"
	err = ValidateRuntimeIslandMetadataABI(abi)
	if err == nil || !strings.Contains(err.Error(), "linux-x64") {
		t.Fatalf("ValidateRuntimeIslandMetadataABI error = %v, want linux-x64 target diagnostic", err)
	}

	abi = RuntimeIslandMetadataABI("linux-x64")
	abi.DebugHeader.LiveStateOffset = abi.DebugHeader.TotalBytesOffset
	err = ValidateRuntimeIslandMetadataABI(abi)
	if err == nil || !strings.Contains(err.Error(), "live_state") {
		t.Fatalf("ValidateRuntimeIslandMetadataABI error = %v, want live_state layout diagnostic", err)
	}
}

func TestIslandMetadataRowsRejectInvalidIdentityEpochBoundsAndQuota(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	row := IslandMetadataRow{
		IslandID:       "island:main",
		Epoch:          7,
		BaseID:         "base:main",
		CursorBytes:    16,
		CapacityBytes:  64,
		TotalBytes:     80,
		QuotaBytes:     128,
		LiveState:      IslandLiveStateLive,
		AccountingKind: IslandAccountingQuotaChecked,
	}
	if check := ValidateIslandMetadataRow(abi, row); !check.OK() {
		t.Fatalf("valid island metadata row rejected: %+v", check)
	}

	missingID := row
	missingID.IslandID = ""
	if check := ValidateIslandMetadataRow(abi, missingID); check.Trap != IslandMetadataTrapIslandID {
		t.Fatalf("missing island id check = %+v, want %s", check, IslandMetadataTrapIslandID)
	}

	staleEpoch := row
	staleEpoch.Epoch = 0
	if check := ValidateIslandMetadataRow(abi, staleEpoch); check.Trap != IslandMetadataTrapEpoch {
		t.Fatalf("zero epoch check = %+v, want %s", check, IslandMetadataTrapEpoch)
	}

	overCursor := row
	overCursor.CursorBytes = 96
	if check := ValidateIslandMetadataRow(abi, overCursor); check.Trap != IslandMetadataTrapBounds {
		t.Fatalf("over-cursor check = %+v, want %s", check, IslandMetadataTrapBounds)
	}

	overQuota := row
	overQuota.TotalBytes = 256
	if check := ValidateIslandMetadataRow(abi, overQuota); check.Trap != IslandMetadataTrapQuota {
		t.Fatalf("over-quota check = %+v, want %s", check, IslandMetadataTrapQuota)
	}
}

func TestIslandMetadataAccessTrapsWrongIDWrongEpochAndBounds(t *testing.T) {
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
	access := IslandMetadataAccess{
		IslandID:         "island:buf",
		Epoch:            3,
		OffsetBytes:      8,
		AccessWidthBytes: 4,
	}
	if check := CheckIslandMetadataAccess(abi, row, access); !check.OK() {
		t.Fatalf("valid island access rejected: %+v", check)
	}

	wrongID := access
	wrongID.IslandID = "island:other"
	if check := CheckIslandMetadataAccess(abi, row, wrongID); check.Trap != IslandMetadataTrapIslandID {
		t.Fatalf("wrong island id check = %+v, want %s", check, IslandMetadataTrapIslandID)
	}

	wrongEpoch := access
	wrongEpoch.Epoch = 2
	if check := CheckIslandMetadataAccess(abi, row, wrongEpoch); check.Trap != IslandMetadataTrapEpoch {
		t.Fatalf("wrong epoch check = %+v, want %s", check, IslandMetadataTrapEpoch)
	}

	outOfBounds := access
	outOfBounds.OffsetBytes = 31
	outOfBounds.AccessWidthBytes = 4
	if check := CheckIslandMetadataAccess(abi, row, outOfBounds); check.Trap != IslandMetadataTrapBounds {
		t.Fatalf("out-of-bounds check = %+v, want %s", check, IslandMetadataTrapBounds)
	}

	freed := row
	freed.LiveState = IslandLiveStateDead
	if check := CheckIslandMetadataAccess(abi, freed, access); check.Trap != IslandMetadataTrapLiveState {
		t.Fatalf("freed island check = %+v, want %s", check, IslandMetadataTrapLiveState)
	}
}

func TestIslandMetadataScopeEndReportsLiveLeaks(t *testing.T) {
	abi := RuntimeIslandMetadataABI("linux-x64")
	rows := []IslandMetadataRow{
		{
			IslandID:      "island:closed",
			Epoch:         1,
			BaseID:        "base:closed",
			CursorBytes:   0,
			CapacityBytes: 16,
			TotalBytes:    32,
			LiveState:     IslandLiveStateDead,
		},
		{
			IslandID:      "island:leaked",
			Epoch:         1,
			BaseID:        "base:leaked",
			CursorBytes:   0,
			CapacityBytes: 16,
			TotalBytes:    32,
			LiveState:     IslandLiveStateLive,
		},
	}
	diagnostics := CheckIslandScopeEnd(abi, rows)
	if len(diagnostics) != 1 || diagnostics[0].Trap != IslandMetadataTrapScopeLeak {
		t.Fatalf("scope-end diagnostics = %+v, want one %s", diagnostics, IslandMetadataTrapScopeLeak)
	}
}

func removeIslandMetadataHook(hooks []IslandMetadataHook, remove IslandMetadataHook) []IslandMetadataHook {
	out := make([]IslandMetadataHook, 0, len(hooks))
	for _, hook := range hooks {
		if hook != remove {
			out = append(out, hook)
		}
	}
	return out
}
