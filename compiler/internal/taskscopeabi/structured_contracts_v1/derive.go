package structuredcontractsv1

import (
	"regexp"
	"strconv"
	"strings"
)

// Selected V1-066A values. Every one is re-derived from the authority rows
// and must equal the selection; a different value is a rejected alternative.
const (
	SelectedOwnersV1         = 4097
	SelectedScopesPerOwnerV1 = 32
	SelectedMembershipsV1    = 4096
	SelectedBindingRowsV1    = 33024
	SelectedDeadlineBytesV1  = 548_864
	stateTaskBytesV1         = 536_870_912
	// Task relation bytes plus ActorTaskOwnedRegionV1[4096] (256 bytes each).
	taskLedgerPrefixBytesV1 = 67_108_864 + 4096*256
	pageBytesV1             = 4096
	cacheLineBytesV1        = 64
)

// FieldV1 is one derived record field.
type FieldV1 struct {
	Name   string
	Offset uint64
	Size   uint64
	Type   string
}

// RecordV1 is one derived physical record.
type RecordV1 struct {
	Name   string
	GoName string
	Size   uint64
	Align  uint64
	Count  uint64
	Fields []FieldV1
}

// RegionV1 is one derived mapping region.
type RegionV1 struct {
	Name   string
	Offset uint64
	Stride uint64
	Count  uint64
	Bytes  uint64
}

// DeadlineServiceV1 is the derived KernelDeadlineServiceV1 extent ledger.
type DeadlineServiceV1 struct {
	Bytes       uint64
	HeaderBytes uint64
	NodeOffset  uint64
	NodeBytes   uint64
	HeapOffset  uint64
	HeapBytes   uint64
	TailOffset  uint64
	TailBytes   uint64
	OwnerCount  uint64
	Candidates  uint64
}

// DerivedV1 is the full model re-derived from the authority rows.
type DerivedV1 struct {
	Records              []RecordV1
	Binding              RecordV1
	Regions              []RegionV1
	MappingBytes         uint64
	Owners               uint64
	ScopesPerOwner       uint64
	ScopeRows            uint64
	Depth                uint64
	CompleteFixedBytes   uint64
	DynamicStateBytes    uint64
	ReactorRows          uint64
	BlockingRows         uint64
	BindingMappingBytes  uint64
	Deadline             DeadlineServiceV1
	EventAxis            []string
	ResultAxis           []string
	ObjectKind           uint64
	RequirementBit       uint64
	ScopeRefBytes        uint64
	StructuredRows       []string
	KernelRows           []string
	TransferRows         []string
	TransferFields       map[string]string
	ActorSourceRows      []string
	ActorPhysicalRows    []string
	ObjectRows           []string
	TaskBitsPerOwner     uint64
	EquationsV1          []EquationV1
	RejectedAlternatives []RejectedAlternativeV1
}

// EquationV1 is one recomputed accounting equation.
type EquationV1 struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
	Pass       bool   `json:"pass"`
}

// structuredRecordOrderV1 is the selected physical record order and the Go
// type name each record publishes under.
var structuredRecordOrderV1 = []struct{ name, goName, region string }{
	{"scope_registry", "ActorScopeRegistryV1", "registry"},
	{"scope_owner", "ActorScopeOwnerV1", "owners"},
	{"scope_row", "TaskScopeRowV1", "scopes"},
	{"scope_membership", "TaskScopeMembershipV1", "memberships"},
	{"completion_index", "TaskCompletionIndexV1", "completion_indexes"},
}

// SelectedEventAxisV1 and SelectedResultAxisV1 are the two monotone axes.
var (
	selectedResultAxisV1 = []string{
		"EMPTY", "BUILDING", "RESULT_READY", "TRANSFER_PREPARING",
		"JOIN_CLAIMED", "DROP_CLAIMED", "CONSUMED",
	}
	selectedBindingStatesV1 = []string{
		"FREE", "BINDING", "BOUND", "COMPLETION_READY", "CONSUMING", "UNBINDING", "RETIRED",
	}
)

var (
	headerPatternV1 = regexp.MustCompile(
		`^([A-Za-z][A-Za-z0-9_]*)\|size=([0-9]+)\|align=([0-9]+)((?:\|[a-z_]+=[0-9]+)*)$`)
	fieldPatternV1 = regexp.MustCompile(
		`^([A-Za-z][A-Za-z0-9_]*)\|([0-9]+)\|([a-z][a-z0-9_]*)\|(.+)$`)
	codePatternV1 = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)=([0-9]+)$`)
)

type headerV1 struct {
	name  string
	size  uint64
	align uint64
	extra map[string]uint64
}

func parseUintV1(text string) uint64 {
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return ^uint64(0)
	}
	return value
}

func parseHeaderV1(row string) (headerV1, bool) {
	match := headerPatternV1.FindStringSubmatch(row)
	if match == nil {
		return headerV1{}, false
	}
	header := headerV1{
		name: match[1], size: parseUintV1(match[2]), align: parseUintV1(match[3]),
		extra: map[string]uint64{},
	}
	for _, part := range strings.Split(strings.TrimPrefix(match[4], "|"), "|") {
		if key, value, ok := strings.Cut(part, "="); ok {
			header.extra[key] = parseUintV1(value)
		}
	}
	return header, true
}

// keyValuesV1 parses "prefix|k=v|k=v" rows into numeric values.
func keyValuesV1(row string) map[string]uint64 {
	values := map[string]uint64{}
	for _, part := range strings.Split(row, "|")[1:] {
		if key, value, ok := strings.Cut(part, "="); ok {
			values[key] = parseUintV1(value)
		}
	}
	return values
}

// typeSizeV1 implements the closed field type grammar. A suffix may follow a
// base type after '=', '_', '|' or '['.
func typeSizeV1(fieldType string, scopeRefBytes uint64) (uint64, bool) {
	bases := []struct {
		name string
		size uint64
	}{
		{"atomic_u64", 8}, {"atomic_u32", 4}, {"u64", 8}, {"u32", 4}, {"i32", 4},
		{"ScopeRefV1", scopeRefBytes},
	}
	for _, base := range bases {
		if !strings.HasPrefix(fieldType, base.name) {
			continue
		}
		rest := fieldType[len(base.name):]
		if rest == "" || strings.ContainsRune("=_|", rune(rest[0])) {
			return base.size, true
		}
		if rest[0] == '[' {
			end := strings.IndexByte(rest, ']')
			if end < 2 {
				return 0, false
			}
			count := parseUintV1(rest[1:end])
			if count == 0 || count == ^uint64(0) {
				return 0, false
			}
			return base.size * count, true
		}
		return 0, false
	}
	if strings.HasPrefix(fieldType, "bytes") {
		digits := fieldType[len("bytes"):]
		end := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' })
		if end < 0 {
			end = len(digits)
		}
		if end == 0 || (end < len(digits) && !strings.ContainsRune("=_|", rune(digits[end]))) {
			return 0, false
		}
		count := parseUintV1(digits[:end])
		return count, count != 0 && count != ^uint64(0)
	}
	return 0, false
}

// deriveRecordV1 builds one record from its header and field rows.
func deriveRecordV1(rows []string, header headerV1, goName string,
	scopeRefBytes uint64) (RecordV1, error) {
	record := RecordV1{
		Name: header.name, GoName: goName, Size: header.size, Align: header.align, Count: 1,
	}
	if count, ok := header.extra["count"]; ok {
		record.Count = count
	}
	var end uint64
	for _, row := range rows {
		match := fieldPatternV1.FindStringSubmatch(row)
		if match == nil || match[1] != header.name {
			continue
		}
		field := FieldV1{Name: match[3], Offset: parseUintV1(match[2]), Type: match[4]}
		if strings.Contains(field.Type, "Kernel") || strings.Contains(field.Type, "Binding") {
			if header.name != "KernelScopeOperationBindingV1" {
				return RecordV1{}, rejectV1("R2_LOCAL_BINDING",
					"%s.%s substitutes Kernel record type %q", header.name, field.Name, field.Type)
			}
		}
		size, ok := typeSizeV1(field.Type, scopeRefBytes)
		if !ok {
			return RecordV1{}, rejectV1("R3_TYPE", "%s.%s has type %q outside the grammar",
				header.name, field.Name, field.Type)
		}
		if field.Offset != end {
			return RecordV1{}, rejectV1("R3_OFFSET", "%s.%s offset %d, contiguous end %d",
				header.name, field.Name, field.Offset, end)
		}
		field.Size = size
		end += size
		record.Fields = append(record.Fields, field)
	}
	if len(record.Fields) == 0 {
		return RecordV1{}, rejectV1("R3_RECORD", "%s has no field rows", header.name)
	}
	if end != record.Size {
		return RecordV1{}, rejectV1("R3_SIZE", "%s fields end at %d, size %d",
			header.name, end, record.Size)
	}
	if record.Align == 0 || record.Size%record.Align != 0 {
		return RecordV1{}, rejectV1("R3_ALIGN", "%s size %d is not a multiple of align %d",
			header.name, record.Size, record.Align)
	}
	return record, nil
}

func uniqueRowV1(rows []string, prefix string) (string, error) {
	found := ""
	count := 0
	for _, row := range rows {
		if strings.HasPrefix(row, prefix) {
			found = row
			count++
		}
	}
	if count != 1 {
		return "", rejectV1("R3_ROW", "row with prefix %q count %d", prefix, count)
	}
	return found, nil
}

func requireExactV1(rows []string, code, row string) error {
	count := 0
	for _, candidate := range rows {
		if candidate == row {
			count++
		}
	}
	if count != 1 {
		return rejectV1(code, "required row %q count %d", row, count)
	}
	return nil
}

func deriveV1(blocks BlocksV1, pins PinsV1) (DerivedV1, error) {
	derived := DerivedV1{
		StructuredRows:    splitRowsV1(blocks.Structured),
		KernelRows:        splitRowsV1(blocks.Kernel),
		TransferRows:      splitRowsV1(blocks.Transfer),
		ActorSourceRows:   splitRowsV1(blocks.ActorSource),
		ActorPhysicalRows: splitRowsV1(blocks.ActorPhysical),
		ObjectRows:        splitRowsV1(blocks.Object),
	}
	steps := []func(*DerivedV1, BlocksV1, PinsV1) error{
		checkCrossDigestsV1,
		checkRejectedAlternativesV1,
		checkWaitTargetsV1,
		checkStateCodesV1,
		deriveStructuredRecordsV1,
		deriveRegionsV1,
		deriveBindingV1,
		deriveDeadlineServiceV1,
		deriveAxesV1,
		deriveObjectAndTransferV1,
		deriveEquationsV1,
	}
	for _, step := range steps {
		if err := step(&derived, blocks, pins); err != nil {
			return DerivedV1{}, err
		}
	}
	return derived, nil
}

func checkCrossDigestsV1(d *DerivedV1, blocks BlocksV1, pins PinsV1) error {
	header := map[string]string{}
	for _, row := range d.StructuredRows {
		if key, value, ok := strings.Cut(row, "="); ok && !strings.Contains(key, "|") {
			header[key] = value
		}
	}
	if header["schema"] != "tetra.actor.structured-scope.physical-abi.v1" ||
		header["target"] != "linux-x64" || header["endian"] != "little" {
		return rejectV1("R3_ROW", "structured header schema/target/endian drift")
	}
	if header["source_api_sha256"] != pins.RuntimeSourceAPI {
		return rejectV1("R3_DIGEST", "structured source_api_sha256 %q, want %s",
			header["source_api_sha256"], pins.RuntimeSourceAPI)
	}
	if got := SHA256HexV1(blocks.Transfer); header["transfer_plan_sha256"] != got {
		return rejectV1("R3_DIGEST", "structured transfer_plan_sha256 %q, transfer block %s",
			header["transfer_plan_sha256"], got)
	}
	sourceRow := "source_api_sha256=" + pins.RuntimeSourceAPI
	if err := requireExactV1(d.ActorPhysicalRows, "R3_DIGEST", sourceRow); err != nil {
		return err
	}
	return requireExactV1(d.TransferRows, "R3_DIGEST", sourceRow)
}

func deriveStructuredRecordsV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	scopeRef, err := uniqueRowV1(d.StructuredRows, "ScopeRefV1|size=")
	if err != nil {
		return err
	}
	refValues := keyValuesV1(scopeRef)
	d.ScopeRefBytes = refValues["size"]
	if d.ScopeRefBytes != 16 || refValues["align"] != 8 {
		return rejectV1("R3_SIZE", "ScopeRefV1 size %d align %d", d.ScopeRefBytes,
			refValues["align"])
	}
	selected := map[string]bool{}
	for _, entry := range structuredRecordOrderV1 {
		selected[entry.name] = true
	}
	var headers []headerV1
	for _, row := range d.StructuredRows {
		header, ok := parseHeaderV1(row)
		if !ok {
			continue
		}
		if !selected[header.name] {
			return rejectV1("R2_STATE_OWNER_SIDECAR", "unselected record %q", row)
		}
		headers = append(headers, header)
	}
	for _, row := range d.StructuredRows {
		if match := fieldPatternV1.FindStringSubmatch(row); match != nil && !selected[match[1]] {
			return rejectV1("R2_STATE_OWNER_SIDECAR", "field row of unselected record %q", row)
		}
	}
	if len(headers) != len(structuredRecordOrderV1) {
		return rejectV1("R3_RECORD", "%d record headers, want %d", len(headers),
			len(structuredRecordOrderV1))
	}
	for index, entry := range structuredRecordOrderV1 {
		if headers[index].name != entry.name {
			return rejectV1("R3_RECORD", "record %d is %q, want %q", index,
				headers[index].name, entry.name)
		}
		record, err := deriveRecordV1(d.StructuredRows, headers[index], entry.goName,
			d.ScopeRefBytes)
		if err != nil {
			return err
		}
		if record.Count == 8192 {
			return rejectV1("R2_GLOBAL_POOL", "%s count 8192", record.Name)
		}
		wantAlign := uint64(cacheLineBytesV1)
		if index == 0 {
			wantAlign = pageBytesV1
		}
		if record.Align != wantAlign {
			return rejectV1("R3_ALIGN", "%s align %d, selected %d", record.Name,
				record.Align, wantAlign)
		}
		d.Records = append(d.Records, record)
	}
	for _, field := range d.Records[2].Fields {
		lower := strings.ToLower(field.Name)
		if strings.Contains(lower, "wait") || strings.Contains(lower, "ticket") {
			return rejectV1("R4_SCOPE_ROW_WAITER", "scope_row field %q is an Actor waiter",
				field.Name)
		}
	}
	return checkRegistryPinsV1(d)
}

// registryValueV1 returns the pinned "u64=N"/"u32=N" value of a registry field.
func registryValueV1(record RecordV1, name string) (uint64, bool) {
	for _, field := range record.Fields {
		if field.Name != name {
			continue
		}
		_, value, ok := strings.Cut(field.Type, "=")
		if !ok {
			return 0, false
		}
		return parseUintV1(value), true
	}
	return 0, false
}

func checkRegistryPinsV1(d *DerivedV1) error {
	registry, owner, scope := d.Records[0], d.Records[1], d.Records[2]
	membership, completion := d.Records[3], d.Records[4]
	limit, err := uniqueRowV1(d.StructuredRows, "limit|owners=")
	if err != nil {
		return err
	}
	limits := keyValuesV1(limit)
	if limits["scope_rows"] == 8192 || scope.Count == 8192 {
		return rejectV1("R2_GLOBAL_POOL", "8,192-row process-global scope pool")
	}
	d.Owners, d.ScopesPerOwner = limits["owners"], limits["scopes_per_owner"]
	d.ScopeRows, d.Depth = limits["scope_rows"], limits["depth"]
	if d.Owners != SelectedOwnersV1 || d.ScopesPerOwner != SelectedScopesPerOwnerV1 ||
		d.Owners*d.ScopesPerOwner != d.ScopeRows || d.Depth != d.ScopesPerOwner {
		return rejectV1("R3_COUNT", "limit row %q is not the owner-major selection", limit)
	}
	checks := []struct {
		field string
		want  uint64
	}{
		{"owner_count", owner.Count}, {"owner_count", completion.Count},
		{"owner_count", d.Owners}, {"scopes_per_owner", d.ScopesPerOwner},
		{"scope_row_count", scope.Count}, {"scope_row_count", d.ScopeRows},
		{"owner_row_bytes", owner.Size}, {"scope_row_bytes", scope.Size},
		{"membership_count", membership.Count}, {"membership_count", SelectedMembershipsV1},
		{"membership_row_bytes", membership.Size}, {"completion_row_bytes", completion.Size},
		{"mapping_alignment", registry.Align},
	}
	for _, check := range checks {
		value, ok := registryValueV1(registry, check.field)
		if !ok || value != check.want {
			return rejectV1("R3_COUNT", "registry %s = %d, derived %d", check.field, value,
				check.want)
		}
	}
	return nil
}

func deriveRegionsV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	var end uint64
	for index, entry := range structuredRecordOrderV1 {
		record := d.Records[index]
		region := RegionV1{
			Name: entry.region, Offset: end, Stride: record.Size, Count: record.Count,
			Bytes: record.Size * record.Count,
		}
		d.Regions = append(d.Regions, region)
		end += region.Bytes
	}
	total := (end + pageBytesV1 - 1) / pageBytesV1 * pageBytesV1
	tail := total - end
	d.Regions = append(d.Regions, RegionV1{
		Name: "required_zero_tail", Offset: end, Stride: tail, Count: 1, Bytes: tail,
	})
	d.MappingBytes = total
	mapping := map[string]uint64{}
	count := 0
	for _, row := range d.StructuredRows {
		if strings.HasPrefix(row, "mapping|") {
			count++
			for key, value := range keyValuesV1(row) {
				mapping[key] = value
			}
		}
	}
	want := map[string]uint64{
		"registry_offset": d.Regions[0].Offset, "owner_offset": d.Regions[1].Offset,
		"scope_offset": d.Regions[2].Offset, "membership_offset": d.Regions[3].Offset,
		"completion_offset": d.Regions[4].Offset, "zero_tail_offset": d.Regions[5].Offset,
		"zero_tail_bytes": tail, "total": total,
	}
	if count != 3 || len(mapping) != len(want) {
		return rejectV1("R3_MAPPING", "%d mapping rows with %d keys", count, len(mapping))
	}
	for key, value := range want {
		if mapping[key] != value {
			return rejectV1("R3_MAPPING", "mapping %s = %d, derived %d", key, mapping[key], value)
		}
	}
	if pinned, _ := registryValueV1(d.Records[0], "mapping_bytes"); pinned != total {
		return rejectV1("R5_SCOPE_MAPPING", "registry mapping_bytes %d, derived %d", pinned,
			total)
	}
	d.CompleteFixedBytes = taskLedgerPrefixBytesV1 + total
	if d.CompleteFixedBytes > stateTaskBytesV1 {
		return rejectV1("R3_MAPPING", "fixed state %d exceeds STATE_TASK", d.CompleteFixedBytes)
	}
	d.DynamicStateBytes = stateTaskBytesV1 - d.CompleteFixedBytes
	sealed, err := uniqueRowV1(d.StructuredRows, "limit|result_plans=")
	if err != nil {
		return err
	}
	if keyValuesV1(sealed)["sealed_R0_bytes"] != d.DynamicStateBytes {
		return rejectV1("R3_MAPPING", "sealed_R0_bytes in %q, derived dynamic %d", sealed,
			d.DynamicStateBytes)
	}
	d.TaskBitsPerOwner = 0
	for _, field := range d.Records[4].Fields {
		if field.Name == "ready_bits" {
			d.TaskBitsPerOwner = field.Size * 8
		}
	}
	if d.TaskBitsPerOwner != d.Records[3].Count {
		return rejectV1("R3_COUNT", "ready_bits cover %d Tasks, memberships %d",
			d.TaskBitsPerOwner, d.Records[3].Count)
	}
	return nil
}

var rangePatternV1 = regexp.MustCompile(
	`^KernelScopeBindingRangeV1\|reactor_rows([0-9]+)_to([0-9]+)\|` +
		`blocking_rows([0-9]+)_to([0-9]+)$`)

func deriveBindingV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	headerRow, err := uniqueRowV1(d.KernelRows, "KernelScopeOperationBindingV1|size=")
	if err != nil {
		return err
	}
	header, ok := parseHeaderV1(headerRow)
	if !ok {
		return rejectV1("R3_ROW", "binding header %q", headerRow)
	}
	if header.extra["count"] == 262144 {
		return rejectV1("R2_BINDING_ROWS", "262,144 binding rows in %q", headerRow)
	}
	scopeRef, err := uniqueRowV1(d.KernelRows, "ScopeRefV1|size=")
	if err != nil {
		return err
	}
	if keyValuesV1(scopeRef)["size"] != d.ScopeRefBytes {
		return rejectV1("R3_SIZE", "Kernel ScopeRefV1 %q disagrees with structured", scopeRef)
	}
	binding, err := deriveRecordV1(d.KernelRows, header, header.name, d.ScopeRefBytes)
	if err != nil {
		return err
	}
	if binding.Align != cacheLineBytesV1 {
		return rejectV1("R3_ALIGN", "binding align %d", binding.Align)
	}
	d.Binding = binding
	d.BindingMappingBytes = header.extra["mapping_bytes"]
	if d.BindingMappingBytes != binding.Count*binding.Size {
		return rejectV1("R5_BINDING_MAPPING", "binding mapping_bytes %d, count*size %d",
			d.BindingMappingBytes, binding.Count*binding.Size)
	}
	if pinned, _ := registryValueV1(d.Records[0], "kernel_binding_bytes"); pinned !=
		d.BindingMappingBytes {
		return rejectV1("R5_BINDING_MAPPING", "registry kernel_binding_bytes %d, Kernel %d",
			pinned, d.BindingMappingBytes)
	}
	rangeRow, err := uniqueRowV1(d.KernelRows, "KernelScopeBindingRangeV1|")
	if err != nil {
		return err
	}
	match := rangePatternV1.FindStringSubmatch(rangeRow)
	if match == nil {
		return rejectV1("R3_INDEX_RANGE", "range row %q", rangeRow)
	}
	reactorLow, reactorHigh := parseUintV1(match[1]), parseUintV1(match[2])
	blockingLow, blockingHigh := parseUintV1(match[3]), parseUintV1(match[4])
	if blockingHigh+1 == 33280 || reactorHigh+1 == 33280 {
		return rejectV1("R2_INDEX_33280", "33,280-entry descriptor index in %q", rangeRow)
	}
	if reactorLow != 0 || reactorHigh < reactorLow || blockingLow != reactorHigh+1 ||
		blockingHigh < blockingLow || blockingHigh+1 != binding.Count {
		return rejectV1("R3_INDEX_RANGE", "range %q does not close %d binding rows",
			rangeRow, binding.Count)
	}
	d.ReactorRows = reactorHigh + 1
	d.BlockingRows = blockingHigh + 1 - blockingLow
	if binding.Count != SelectedBindingRowsV1 {
		return rejectV1("R3_COUNT", "binding count %d, selected %d", binding.Count,
			SelectedBindingRowsV1)
	}
	return nil
}

var (
	deadlineHeaderPatternV1 = regexp.MustCompile(
		`^KernelDeadlineServiceV1\|size=([0-9]+)\|align=([0-9]+)\|owner_count=([0-9]+)\|(.+)$`)
	heapOffsetPatternV1 = regexp.MustCompile(
		`^KernelDeadlineHeapV1\|offset=([0-9]+)\|storage_entries=([0-9]+)\|` +
			`active_capacity=([0-9]+)\|entry=u32_owner_ordinal$`)
	heapBytesPatternV1 = regexp.MustCompile(`^KernelDeadlineHeapV1\|bytes=([0-9]+)\|`)
	tailPatternV1      = regexp.MustCompile(
		`^KernelDeadlineServiceTailV1\|offset=([0-9]+)\|bytes=([0-9]+)\|required_zero$`)
	candidatePatternV1 = regexp.MustCompile(
		`^KernelDeadlineCandidateV1\|per_owner_scope([0-9]+)_plus_wait([0-9]+)\|max([0-9]+)\|`)
)

const deadlineServiceShapeV1 = "one_timerfd_one_private_control_eventfd_" +
	"two_internal_READ_registrations"

func matchUniqueV1(rows []string, pattern *regexp.Regexp, label string) ([]string, error) {
	var found []string
	count := 0
	for _, row := range rows {
		if match := pattern.FindStringSubmatch(row); match != nil {
			found = match
			count++
		}
	}
	if count != 1 {
		return nil, rejectV1("R5_DEADLINE_SERVICE", "%s row count %d", label, count)
	}
	return found, nil
}

func deriveDeadlineServiceV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	service, err := matchUniqueV1(d.KernelRows, deadlineHeaderPatternV1, "KernelDeadlineServiceV1")
	if err != nil {
		return err
	}
	if service[4] != deadlineServiceShapeV1 {
		return rejectV1("R2_TIMER_DEADLINE", "deadline service shape %q", service[4])
	}
	ledger := DeadlineServiceV1{Bytes: parseUintV1(service[1]), OwnerCount: parseUintV1(service[3])}
	if parseUintV1(service[2]) != pageBytesV1 || ledger.OwnerCount != d.Owners {
		return rejectV1("R5_DEADLINE_SERVICE", "service align %s owner_count %d", service[2],
			ledger.OwnerCount)
	}
	records := map[string]RecordV1{}
	for _, name := range []string{"KernelDeadlineServiceHeaderV1", "KernelDeadlineOwnerNodeV1"} {
		row, err := uniqueRowV1(d.KernelRows, name+"|size=")
		if err != nil {
			return err
		}
		header, ok := parseHeaderV1(row)
		if !ok {
			return rejectV1("R5_DEADLINE_SERVICE", "header %q", row)
		}
		record, err := deriveRecordV1(d.KernelRows, header, name, d.ScopeRefBytes)
		if err != nil {
			return err
		}
		if name == "KernelDeadlineOwnerNodeV1" && header.extra["offset"] == 0 {
			return rejectV1("R5_DEADLINE_SERVICE", "owner node row %q has no offset", row)
		}
		records[name] = record
		if name == "KernelDeadlineOwnerNodeV1" {
			ledger.NodeOffset = header.extra["offset"]
		}
	}
	nodes := records["KernelDeadlineOwnerNodeV1"]
	ledger.HeaderBytes = records["KernelDeadlineServiceHeaderV1"].Size
	ledger.NodeBytes = nodes.Size * nodes.Count
	heap, err := matchUniqueV1(d.KernelRows, heapOffsetPatternV1, "KernelDeadlineHeapV1 offset")
	if err != nil {
		return err
	}
	heapBytes, err := matchUniqueV1(d.KernelRows, heapBytesPatternV1, "KernelDeadlineHeapV1 bytes")
	if err != nil {
		return err
	}
	tail, err := matchUniqueV1(d.KernelRows, tailPatternV1, "KernelDeadlineServiceTailV1")
	if err != nil {
		return err
	}
	ledger.HeapOffset, ledger.HeapBytes = parseUintV1(heap[1]), parseUintV1(heapBytes[1])
	ledger.TailOffset, ledger.TailBytes = parseUintV1(tail[1]), parseUintV1(tail[2])
	storage, active := parseUintV1(heap[2]), parseUintV1(heap[3])
	if nodes.Count != d.Owners || active != d.Owners || storage < active ||
		ledger.HeapBytes != storage*4 || ledger.NodeOffset != ledger.HeaderBytes ||
		ledger.HeapOffset != ledger.NodeOffset+ledger.NodeBytes ||
		ledger.TailOffset != ledger.HeapOffset+ledger.HeapBytes ||
		ledger.TailOffset+ledger.TailBytes != ledger.Bytes ||
		ledger.Bytes%pageBytesV1 != 0 || ledger.Bytes != SelectedDeadlineBytesV1 {
		return rejectV1("R5_DEADLINE_SERVICE", "deadline service extents do not close: %+v",
			ledger)
	}
	if pinned, _ := registryValueV1(d.Records[0], "deadline_service_bytes"); pinned !=
		ledger.Bytes {
		return rejectV1("R5_DEADLINE_SERVICE", "registry deadline_service_bytes %d, Kernel %d",
			pinned, ledger.Bytes)
	}
	candidate, err := matchUniqueV1(d.KernelRows, candidatePatternV1, "KernelDeadlineCandidateV1")
	if err != nil {
		return err
	}
	scopeLimit, err := uniqueRowV1(d.StructuredRows, "limit|scope_io=")
	if err != nil {
		return err
	}
	ledger.Candidates = keyValuesV1(scopeLimit)["deadline_candidates"]
	if parseUintV1(candidate[1]) != d.ScopesPerOwner || parseUintV1(candidate[2]) != 1 ||
		parseUintV1(candidate[3]) != d.ScopesPerOwner+1 ||
		ledger.Candidates != d.ScopesPerOwner+1 {
		return rejectV1("R2_TIMER_DEADLINE", "deadline candidates %d are not scope32 plus wait1",
			ledger.Candidates)
	}
	d.Deadline = ledger
	return nil
}

func deriveAxesV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	var states []string
	for _, row := range d.StructuredRows {
		if !strings.HasPrefix(row, "membership_state|") {
			continue
		}
		for _, part := range strings.Split(row, "|")[1:] {
			if match := codePatternV1.FindStringSubmatch(part); match != nil {
				states = append(states, match[1])
			}
		}
	}
	live, unlinking := -1, -1
	for index, state := range states {
		switch state {
		case "LIVE":
			live = index
		case "UNLINKING":
			unlinking = index
		}
	}
	if live < 0 || unlinking < live+2 {
		return rejectV1("R2_SINGLE_AXIS", "membership states %v have no event axis", states)
	}
	d.EventAxis = append([]string(nil), states[live:unlinking+1]...)
	d.ResultAxis = append([]string(nil), selectedResultAxisV1...)
	axes := []struct {
		name  string
		axis  []string
		split int
	}{
		{"event_axis", d.EventAxis, 4},
		{"result_axis", d.ResultAxis, 5},
	}
	for _, axis := range axes {
		if len(axis.axis) <= axis.split {
			return rejectV1("R2_SINGLE_AXIS", "%s %v is too short", axis.name, axis.axis)
		}
		rows := []string{
			"task_terminal|" + axis.name + "0=" + strings.Join(axis.axis[:axis.split], "_"),
			"task_terminal|" + axis.name + "1=" + strings.Join(axis.axis[axis.split:], "_"),
		}
		for _, row := range rows {
			if err := requireExactV1(d.StructuredRows, "R2_SINGLE_AXIS", row); err != nil {
				return err
			}
		}
	}
	return nil
}

func deriveObjectAndTransferV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	codeOf := func(prefix, name string) (uint64, error) {
		row, err := uniqueRowV1(d.ObjectRows, prefix)
		if err != nil {
			return 0, err
		}
		_, body, _ := strings.Cut(row, "|")
		for _, part := range strings.Split(body, "|") {
			code, value, ok := strings.Cut(part, "=")
			if ok && value == name {
				return parseUintV1(code), nil
			}
		}
		return 0, rejectV1("R3_ROW", "%s has no %s", prefix, name)
	}
	var err error
	if d.ObjectKind, err = codeOf("kind|26=", "ACTOR_STRUCTURED_SCOPE"); err != nil {
		return err
	}
	if d.RequirementBit, err = codeOf("requirement_bit|14=", "STRUCTURED_SCOPE"); err != nil {
		return err
	}
	source := "structured_scope_digest_source|ACTOR_STRUCTURED_SCOPE=TD_005_SS_CANONICAL_PHYSICAL"
	if err := requireExactV1(d.ObjectRows, "R3_ROW", source); err != nil {
		return err
	}
	d.TransferFields = map[string]string{}
	for _, row := range d.TransferRows {
		key, value, ok := strings.Cut(row, "=")
		if !ok || key == "" || value == "" {
			return rejectV1("R3_ROW", "transfer row %q is not key=value", row)
		}
		if _, duplicate := d.TransferFields[key]; duplicate {
			return rejectV1("R3_ROW", "duplicate transfer key %q", key)
		}
		d.TransferFields[key] = value
	}
	return nil
}

func deriveEquationsV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	format := strconv.FormatUint
	scopes := d.Regions[2]
	tail := d.Regions[5]
	d.EquationsV1 = []EquationV1{
		{"owner_major_scope_rows", format(d.Owners, 10) + "*" + format(d.ScopesPerOwner, 10) +
			"=" + format(d.ScopeRows, 10), d.Owners*d.ScopesPerOwner == d.ScopeRows},
		{"scope_region_bytes", format(scopes.Count, 10) + "*" + format(scopes.Stride, 10) +
			"=" + format(scopes.Bytes, 10), scopes.Count*scopes.Stride == scopes.Bytes},
		{"structured_mapping_extent", format(tail.Offset, 10) + "+" + format(tail.Bytes, 10) +
			"=" + format(d.MappingBytes, 10), tail.Offset+tail.Bytes == d.MappingBytes},
		{"kernel_binding_extent", format(d.Binding.Count, 10) + "*" +
			format(d.Binding.Size, 10) + "=" + format(d.BindingMappingBytes, 10),
			d.Binding.Count*d.Binding.Size == d.BindingMappingBytes},
		{"descriptor_index_closure", format(d.ReactorRows, 10) + "+" +
			format(d.BlockingRows, 10) + "=" + format(d.Binding.Count, 10),
			d.ReactorRows+d.BlockingRows == d.Binding.Count},
		{"deadline_service_extent", format(d.Deadline.TailOffset, 10) + "+" +
			format(d.Deadline.TailBytes, 10) + "=" + format(d.Deadline.Bytes, 10),
			d.Deadline.TailOffset+d.Deadline.TailBytes == d.Deadline.Bytes},
		{"complete_state_accounting", format(taskLedgerPrefixBytesV1, 10) + "+" +
			format(d.MappingBytes, 10) + "=" + format(d.CompleteFixedBytes, 10),
			taskLedgerPrefixBytesV1+d.MappingBytes == d.CompleteFixedBytes},
		{"dynamic_state_accounting", format(stateTaskBytesV1, 10) + "-" +
			format(d.CompleteFixedBytes, 10) + "=" + format(d.DynamicStateBytes, 10),
			stateTaskBytesV1-d.CompleteFixedBytes == d.DynamicStateBytes},
	}
	for _, equation := range d.EquationsV1 {
		if !equation.Pass {
			return rejectV1("R3_MAPPING", "equation %s fails", equation.Name)
		}
	}
	d.RejectedAlternatives = rejectedAlternativesV1()
	return nil
}
