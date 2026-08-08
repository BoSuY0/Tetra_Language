package runtimeabi

import "fmt"

const (
	IslandMetadataSchemaV1       = "tetra.runtime.island-metadata.v1"
	IslandMetadataTargetLinuxX64 = "linux-x64"

	IslandDebugHeaderCursorOffset     int32 = 0
	IslandDebugHeaderCapacityOffset   int32 = 4
	IslandDebugHeaderTotalBytesOffset int32 = 8
	IslandDebugHeaderLiveStateOffset  int32 = 12
	IslandDebugHeaderWordBytes        int32 = 4
)

type IslandMetadataHook string

const (
	IslandMetadataHookIslandID    IslandMetadataHook = "island_id"
	IslandMetadataHookEpoch       IslandMetadataHook = "epoch"
	IslandMetadataHookBaseID      IslandMetadataHook = "base_id"
	IslandMetadataHookBounds      IslandMetadataHook = "bounds"
	IslandMetadataHookLiveState   IslandMetadataHook = "live_state"
	IslandMetadataHookAccounting  IslandMetadataHook = "accounting"
	IslandMetadataHookQuota       IslandMetadataHook = "quota"
	IslandMetadataHookSanitizer   IslandMetadataHook = "sanitizer_trap"
	IslandMetadataHookScopeLeak   IslandMetadataHook = "scope_leak"
	IslandMetadataHookDebugHeader IslandMetadataHook = "debug_header"
)

type IslandLiveState string

const (
	IslandLiveStateLive  IslandLiveState = "live"
	IslandLiveStateDead  IslandLiveState = "dead"
	IslandLiveStateReset IslandLiveState = "reset"
)

type IslandAccountingKind string

const (
	IslandAccountingUntracked     IslandAccountingKind = "untracked"
	IslandAccountingQuotaChecked  IslandAccountingKind = "quota_checked"
	IslandAccountingQuotaExceeded IslandAccountingKind = "quota_exceeded"
)

type IslandMetadataCheckStatus string

const (
	IslandMetadataCheckOK      IslandMetadataCheckStatus = "ok"
	IslandMetadataCheckTrapped IslandMetadataCheckStatus = "trapped"
)

type IslandMetadataTrapCode string

const (
	IslandMetadataTrapInvalidABI IslandMetadataTrapCode = "invalid_abi"
	IslandMetadataTrapIslandID   IslandMetadataTrapCode = "island_id"
	IslandMetadataTrapEpoch      IslandMetadataTrapCode = "epoch"
	IslandMetadataTrapBounds     IslandMetadataTrapCode = "bounds"
	IslandMetadataTrapQuota      IslandMetadataTrapCode = "quota"
	IslandMetadataTrapLiveState  IslandMetadataTrapCode = "live_state"
	IslandMetadataTrapScopeLeak  IslandMetadataTrapCode = "scope_leak"
)

type IslandDebugHeaderLayout struct {
	HeaderBytes      int32 `json:"header_bytes"`
	CursorOffset     int32 `json:"cursor_offset"`
	CapacityOffset   int32 `json:"capacity_offset"`
	TotalBytesOffset int32 `json:"total_bytes_offset"`
	LiveStateOffset  int32 `json:"live_state_offset"`
	WordBytes        int32 `json:"word_bytes"`
}

type IslandMetadataABI struct {
	Schema      string                  `json:"schema"`
	Target      string                  `json:"target"`
	TableSymbol string                  `json:"table_symbol"`
	DebugHeader IslandDebugHeaderLayout `json:"debug_header"`
	Hooks       []IslandMetadataHook    `json:"hooks"`
	RuntimePath AllocationRuntimePath   `json:"runtime_path"`
	ReportHooks []AllocationReportHook  `json:"report_hooks"`
}

type IslandMetadataRow struct {
	IslandID       string               `json:"island_id"`
	Epoch          uint64               `json:"epoch"`
	BaseID         string               `json:"base_id"`
	CursorBytes    int64                `json:"cursor_bytes"`
	CapacityBytes  int64                `json:"capacity_bytes"`
	TotalBytes     int64                `json:"total_bytes"`
	QuotaBytes     int64                `json:"quota_bytes,omitempty"`
	LiveState      IslandLiveState      `json:"live_state"`
	AccountingKind IslandAccountingKind `json:"accounting_kind,omitempty"`
}

type IslandMetadataAccess struct {
	IslandID         string `json:"island_id"`
	Epoch            uint64 `json:"epoch"`
	OffsetBytes      int64  `json:"offset_bytes"`
	AccessWidthBytes int64  `json:"access_width_bytes"`
}

type IslandMetadataCheck struct {
	Status   IslandMetadataCheckStatus `json:"status"`
	Trap     IslandMetadataTrapCode    `json:"trap,omitempty"`
	IslandID string                    `json:"island_id,omitempty"`
	Reason   string                    `json:"reason,omitempty"`
}

func RuntimeIslandMetadataABI(target string) IslandMetadataABI {
	if target == "" {
		target = IslandMetadataTargetLinuxX64
	}
	return IslandMetadataABI{
		Schema:      IslandMetadataSchemaV1,
		Target:      target,
		TableSymbol: "__tetra_island_table",
		DebugHeader: IslandDebugHeaderLayout{
			HeaderBytes:      RegionDebugHeaderBytes,
			CursorOffset:     IslandDebugHeaderCursorOffset,
			CapacityOffset:   IslandDebugHeaderCapacityOffset,
			TotalBytesOffset: IslandDebugHeaderTotalBytesOffset,
			LiveStateOffset:  IslandDebugHeaderLiveStateOffset,
			WordBytes:        IslandDebugHeaderWordBytes,
		},
		Hooks:       RequiredIslandMetadataHooks(),
		RuntimePath: AllocationPathExplicitIsland,
		ReportHooks: RequiredIslandAllocationReportHooks(),
	}
}

func RequiredIslandMetadataHooks() []IslandMetadataHook {
	return []IslandMetadataHook{
		IslandMetadataHookIslandID,
		IslandMetadataHookEpoch,
		IslandMetadataHookBaseID,
		IslandMetadataHookBounds,
		IslandMetadataHookLiveState,
		IslandMetadataHookAccounting,
		IslandMetadataHookQuota,
		IslandMetadataHookSanitizer,
		IslandMetadataHookScopeLeak,
		IslandMetadataHookDebugHeader,
	}
}

func ValidateRuntimeIslandMetadataABI(abi IslandMetadataABI) error {
	if abi.Schema != IslandMetadataSchemaV1 {
		return fmt.Errorf("runtime island metadata ABI: schema = %q, want %q", abi.Schema, IslandMetadataSchemaV1)
	}
	if abi.Target != IslandMetadataTargetLinuxX64 {
		return fmt.Errorf("runtime island metadata ABI: target = %q, want %s", abi.Target, IslandMetadataTargetLinuxX64)
	}
	if abi.TableSymbol == "" {
		return fmt.Errorf("runtime island metadata ABI: table symbol is required")
	}
	if abi.RuntimePath != AllocationPathExplicitIsland {
		return fmt.Errorf("runtime island metadata ABI: runtime path = %q, want %q", abi.RuntimePath, AllocationPathExplicitIsland)
	}
	if err := validateIslandDebugHeaderLayout(abi.DebugHeader); err != nil {
		return err
	}
	for _, hook := range RequiredIslandMetadataHooks() {
		if !abi.HasHook(hook) {
			return fmt.Errorf("runtime island metadata ABI: missing hook %s", hook)
		}
	}
	for _, hook := range RequiredIslandAllocationReportHooks() {
		if !hasAllocationReportHook(abi.ReportHooks, hook) {
			return fmt.Errorf("runtime island metadata ABI: missing report hook %s", hook)
		}
	}
	return nil
}

func (abi IslandMetadataABI) HasHook(hook IslandMetadataHook) bool {
	for _, candidate := range abi.Hooks {
		if candidate == hook {
			return true
		}
	}
	return false
}

func ValidateIslandMetadataRow(abi IslandMetadataABI, row IslandMetadataRow) IslandMetadataCheck {
	if err := ValidateRuntimeIslandMetadataABI(abi); err != nil {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapInvalidABI, err.Error())
	}
	if row.IslandID == "" {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapIslandID, "island_id is required")
	}
	if row.Epoch == 0 {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapEpoch, "epoch must be positive")
	}
	if row.BaseID == "" {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "base_id is required for island bounds")
	}
	if row.CursorBytes < 0 || row.CapacityBytes < 0 || row.TotalBytes < 0 {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "island cursor/capacity/total bytes must be non-negative")
	}
	if row.CursorBytes > row.CapacityBytes {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "island cursor exceeds capacity")
	}
	if row.TotalBytes > 0 && row.CapacityBytes > row.TotalBytes {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "island capacity exceeds total bytes")
	}
	if row.QuotaBytes > 0 && row.TotalBytes > row.QuotaBytes {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapQuota, "island total bytes exceeds quota")
	}
	if !validIslandLiveState(row.LiveState) {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapLiveState, "island live_state is required")
	}
	return IslandMetadataCheck{Status: IslandMetadataCheckOK, IslandID: row.IslandID}
}

func CheckIslandMetadataAccess(abi IslandMetadataABI, row IslandMetadataRow, access IslandMetadataAccess) IslandMetadataCheck {
	if check := ValidateIslandMetadataRow(abi, row); !check.OK() {
		return check
	}
	if row.LiveState != IslandLiveStateLive {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapLiveState, "island is not live")
	}
	if access.IslandID != row.IslandID {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapIslandID, "access island_id does not match metadata row")
	}
	if access.Epoch != row.Epoch {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapEpoch, "access epoch does not match metadata row")
	}
	if access.AccessWidthBytes <= 0 {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "access width must be positive")
	}
	if access.OffsetBytes < 0 || access.OffsetBytes > row.CapacityBytes-access.AccessWidthBytes {
		return trappedIslandMetadata(row.IslandID, IslandMetadataTrapBounds, "access exceeds island bounds")
	}
	return IslandMetadataCheck{Status: IslandMetadataCheckOK, IslandID: row.IslandID}
}

func CheckIslandScopeEnd(abi IslandMetadataABI, rows []IslandMetadataRow) []IslandMetadataCheck {
	if err := ValidateRuntimeIslandMetadataABI(abi); err != nil {
		return []IslandMetadataCheck{trappedIslandMetadata("", IslandMetadataTrapInvalidABI, err.Error())}
	}
	var diagnostics []IslandMetadataCheck
	for _, row := range rows {
		if row.LiveState == IslandLiveStateLive {
			diagnostics = append(diagnostics, trappedIslandMetadata(row.IslandID, IslandMetadataTrapScopeLeak, "live island remains at scope end"))
		}
	}
	return diagnostics
}

func (check IslandMetadataCheck) OK() bool {
	return check.Status == IslandMetadataCheckOK && check.Trap == ""
}

func validateIslandDebugHeaderLayout(layout IslandDebugHeaderLayout) error {
	if layout.HeaderBytes != RegionDebugHeaderBytes {
		return fmt.Errorf("runtime island metadata ABI: debug header bytes = %d, want %d", layout.HeaderBytes, RegionDebugHeaderBytes)
	}
	if layout.WordBytes != IslandDebugHeaderWordBytes {
		return fmt.Errorf("runtime island metadata ABI: debug header word bytes = %d, want %d", layout.WordBytes, IslandDebugHeaderWordBytes)
	}
	if layout.CursorOffset != IslandDebugHeaderCursorOffset {
		return fmt.Errorf("runtime island metadata ABI: cursor offset = %d, want %d", layout.CursorOffset, IslandDebugHeaderCursorOffset)
	}
	if layout.CapacityOffset != IslandDebugHeaderCapacityOffset {
		return fmt.Errorf("runtime island metadata ABI: capacity offset = %d, want %d", layout.CapacityOffset, IslandDebugHeaderCapacityOffset)
	}
	if layout.TotalBytesOffset != IslandDebugHeaderTotalBytesOffset {
		return fmt.Errorf("runtime island metadata ABI: total bytes offset = %d, want %d", layout.TotalBytesOffset, IslandDebugHeaderTotalBytesOffset)
	}
	if layout.LiveStateOffset != IslandDebugHeaderLiveStateOffset {
		return fmt.Errorf("runtime island metadata ABI: live_state offset = %d, want %d", layout.LiveStateOffset, IslandDebugHeaderLiveStateOffset)
	}
	return nil
}

func validIslandLiveState(state IslandLiveState) bool {
	switch state {
	case IslandLiveStateLive, IslandLiveStateDead, IslandLiveStateReset:
		return true
	default:
		return false
	}
}

func trappedIslandMetadata(islandID string, trap IslandMetadataTrapCode, reason string) IslandMetadataCheck {
	return IslandMetadataCheck{
		Status:   IslandMetadataCheckTrapped,
		Trap:     trap,
		IslandID: islandID,
		Reason:   reason,
	}
}

func hasAllocationReportHook(hooks []AllocationReportHook, hook AllocationReportHook) bool {
	for _, candidate := range hooks {
		if candidate == hook {
			return true
		}
	}
	return false
}
