package driver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/ir/memoryfacts"
)

type memoryReportTestProjection struct {
	claims            map[string]bool
	aliasStates       map[string]bool
	hasPLIRSourceFact bool
}

func decodeMemoryReportTestProjection(
	t *testing.T,
	raw []byte,
) memoryReportTestProjection {
	t.Helper()
	var report struct {
		Rows []struct {
			Claim        string `json:"claim"`
			AliasState   string `json:"alias_state"`
			SourceFactID string `json:"source_fact_id"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse memory report: %v", err)
	}
	projection := memoryReportTestProjection{
		claims:      make(map[string]bool),
		aliasStates: make(map[string]bool),
	}
	for _, row := range report.Rows {
		projection.claims[row.Claim] = true
		projection.aliasStates[row.AliasState] = true
		projection.hasPLIRSourceFact = projection.hasPLIRSourceFact ||
			strings.HasPrefix(row.SourceFactID, "plir:")
	}
	return projection
}

func TestBuildReportsShowBorrowedReturnNoAllocationAndCopyOwnership(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.window(1, 2).borrow()

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(4)
    xs[1] = 20
    xs[2] = 22
    let returned: []u8 = view(xs)
    let copied: []u8 = returned.copy()
    if copied.len != 2:
        return 1
    return copied[0] + copied[1]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		Explain:          true,
		EmitPLIR:         true,
		EmitProof:        true,
		EmitAllocReport:  true,
		EmitMemoryReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	proofRaw, err := os.ReadFile(outPath + ".proof.json")
	if err != nil {
		t.Fatalf("read proof report: %v", err)
	}
	proofText := string(proofRaw)
	for _, want := range []string{
		`"kind": "borrowed_imm"`,
		`"kind": "no_escape"`,
		`"kind": "derived_window"`,
		`"kind": "owned"`,
		`"kind": "provenance_known"`,
	} {
		if !strings.Contains(proofText, want) {
			t.Fatalf("proof report missing %s:\n%s", want, proofText)
		}
	}

	allocRaw, err := os.ReadFile(outPath + ".alloc.json")
	if err != nil {
		t.Fatalf("read alloc report: %v", err)
	}
	allocText := string(allocRaw)
	if strings.Contains(allocText, `"value_id": "alloc_intent:returned"`) {
		t.Fatalf("borrowed return was reported as allocation:\n%s", allocText)
	}
	if !strings.Contains(allocText, `"value_id": "alloc_intent:copied"`) {
		t.Fatalf("copy result allocation intent missing:\n%s", allocText)
	}

	memoryRaw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report: %v", err)
	}
	projection := decodeMemoryReportTestProjection(t, memoryRaw)
	for _, want := range []string{
		"borrowed_imm",
		"no_escape",
		"borrow_owner",
		"borrow_source_fact_id",
		"copy_owned",
		"copy_source_fact_id",
	} {
		if !projection.claims[want] {
			t.Fatalf("memory report missing %s:\n%s", want, memoryRaw)
		}
	}
}

func TestBuildReportsShowCopyIntoNoFreshAllocation(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func main() -> Int
uses alloc, mem:
    var src: []u8 = make_u8(2)
    var dst: []u8 = make_u8(2)
    let n: Int = src.copy_into(dst)
    return n
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitPLIR:         true,
		EmitProof:        true,
		EmitAllocReport:  true,
		EmitMemoryReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	allocRaw, err := os.ReadFile(outPath + ".alloc.json")
	if err != nil {
		t.Fatalf("read alloc report: %v", err)
	}
	allocText := string(allocRaw)
	var allocReport struct {
		Functions []struct {
			Allocations []struct {
				ValueID string `json:"value_id"`
				Builtin string `json:"builtin"`
			} `json:"allocations"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(allocRaw, &allocReport); err != nil {
		t.Fatalf("parse alloc report: %v", err)
	}
	for _, fn := range allocReport.Functions {
		for _, alloc := range fn.Allocations {
			if alloc.ValueID == "alloc_intent:n" ||
				strings.Contains(alloc.Builtin, "copy_into") {
				t.Fatalf(
					"copy_into should not appear as a fresh allocation:\n%s",
					allocText,
				)
			}
		}
	}
	for _, want := range []string{`"value_id": "alloc_intent:src"`, `"value_id": "alloc_intent:dst"`} {
		if !strings.Contains(allocText, want) {
			t.Fatalf("alloc report missing %s:\n%s", want, allocText)
		}
	}

	proofRaw, err := os.ReadFile(outPath + ".proof.json")
	if err != nil {
		t.Fatalf("read proof report: %v", err)
	}
	if !strings.Contains(
		string(proofRaw),
		"copies into caller-owned destination without allocation",
	) {
		t.Fatalf(
			"proof/PLIR report missing copy_into no-allocation note:\n%s",
			proofRaw,
		)
	}

	memoryRaw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report: %v", err)
	}
	projection := decodeMemoryReportTestProjection(t, memoryRaw)
	if !projection.claims["copy_into_destination_fact_id"] {
		t.Fatalf("memory report missing copy_into destination fact:\n%s", memoryRaw)
	}
}

func TestBuildReportsShowInoutNoAliasProofFact(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func mutate(xs: inout []u8) -> Int
uses mem:
    xs[0] = 1
    return xs[0]

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(1)
    return mutate(xs)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitProof:        true,
		EmitMemoryReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	proofRaw, err := os.ReadFile(outPath + ".proof.json")
	if err != nil {
		t.Fatalf("read proof report: %v", err)
	}
	proofText := string(proofRaw)
	for _, want := range []string{
		`"kind": "no_alias"`,
		`"value_id": "param:xs"`,
		`"kind": "borrowed_mut"`,
	} {
		if !strings.Contains(proofText, want) {
			t.Fatalf("proof report missing %s:\n%s", want, proofText)
		}
	}

	memoryRaw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report: %v", err)
	}
	projection := decodeMemoryReportTestProjection(t, memoryRaw)
	for _, want := range []string{
		"no_alias",
		"mutable_exclusive",
		"start_inout_exclusive",
		"end_inout_exclusive",
	} {
		if !projection.claims[want] {
			t.Fatalf("memory report missing %s:\n%s", want, memoryRaw)
		}
	}
	if !projection.aliasStates["mutable_exclusive"] {
		t.Fatalf("memory report missing mutable_exclusive alias state:\n%s", memoryRaw)
	}
}

func TestBuildReportsShowFunctionSummaryFacts(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
enum MoveMsg:
    case take(Int)

var g_counter: i32

func worker() -> Int:
    return 7

func borrowed(xs: borrow []u8) -> borrow []u8
uses mem:
    return xs.window(0, 1).borrow()

func mutate(dst: inout []u8) -> Int
uses mem:
    dst[0] = 1
    return dst[0]

func consume_peer(peer: consume actor) -> Int
uses actors:
    return 0

func main() -> Int
uses actors, alloc, capability, mem, runtime:
    var xs: []u8 = make_u8(2)
    xs[0] = 3
    let view: []u8 = borrowed(xs)
    var dst: []u8 = make_u8(2)
    let _mutated: Int = mutate(dst)
    g_counter = view[0]
    let task: task.i32 = core.task_spawn_i32("worker")
    let joined: Int = core.task_join_i32(task)
    let peer: actor = core.spawn("worker")
    let peer2: actor = core.spawn("worker")
    let _consumed: Int = consume_peer(peer2)
    unsafe:
        let _mem: cap.mem = core.cap_mem()
        let _sent_actor: Int = core.send_typed(peer, MoveMsg.take(42))
        let _raw: ptr = core.__alloc_bytes_internal(8)
    return g_counter + joined
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitPLIR:         true,
		EmitMemoryReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	memoryRaw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report: %v", err)
	}
	projections := []memoryReportTestProjection{
		decodeMemoryReportTestProjection(t, memoryRaw),
	}
	ownedSrcPath := filepath.Join(dir, "owned-report.tetra")
	ownedOutPath := filepath.Join(dir, "owned-report")
	ownedSrc := `
func owned(xs: borrow []u8) -> []u8
uses alloc, mem:
    return xs.copy()

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(2)
    let copied: []u8 = owned(xs)
    return copied[0]
`
	if err := os.WriteFile(ownedSrcPath, []byte(ownedSrc), 0o644); err != nil {
		t.Fatalf("write owned source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		ownedSrcPath,
		ownedOutPath,
		"linux-x64",
		compiler.BuildOptions{
			Jobs:             1,
			EmitPLIR:         true,
			EmitMemoryReport: true,
			MemoryRuntimeV2:  true,
		},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt owned report: %v", err)
	}
	ownedMemoryRaw, err := os.ReadFile(ownedOutPath + ".memory.json")
	if err != nil {
		t.Fatalf("read owned memory report: %v", err)
	}
	projections = append(projections, decodeMemoryReportTestProjection(t, ownedMemoryRaw))
	for _, want := range []string{
		"returns_borrow_from_param",
		"may_return_region",
		"returns_owned_new_allocation",
		"may_store_global",
		"may_escape_to_actor",
		"may_escape_to_task",
		"may_consume_param",
		"may_mutate_inout",
		"requires_effects",
	} {
		found := false
		for _, projection := range projections {
			found = found || projection.claims[want]
		}
		if !found {
			t.Fatalf(
				"memory reports missing %s:\n%s\n%s",
				want,
				memoryRaw,
				ownedMemoryRaw,
			)
		}
	}
	hasPLIRSourceFact := false
	for _, projection := range projections {
		hasPLIRSourceFact = hasPLIRSourceFact || projection.hasPLIRSourceFact
	}
	if !hasPLIRSourceFact {
		t.Fatalf("memory reports missing PLIR source fact:\n%s\n%s", memoryRaw, ownedMemoryRaw)
	}
}

func TestBuildReportsMemoryFactIDsAndSiteIDsStableAcrossRuns(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	src := `
func borrowed(xs: borrow []u8) -> borrow []u8
uses mem:
    return xs.window(0, 1).borrow()

func owned(xs: borrow []u8) -> []u8
uses alloc, mem:
    return xs.copy()

func main() -> Int
uses alloc, capability, mem:
    var xs: []u8 = make_u8(2)
    xs[0] = 3
    let view: []u8 = borrowed(xs)
    let copied: []u8 = owned(view)
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(8)
        let _: UInt8 = core.store_u8(core.ptr_add(p, 1, mem), 7, mem)
    return copied[0]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	first := buildMemoryReportFactKeys(t, srcPath, filepath.Join(dir, "app-one"))
	second := buildMemoryReportFactKeys(t, srcPath, filepath.Join(dir, "app-two"))
	if !reflect.DeepEqual(first, second) {
		t.Fatalf(
			"memory report source_fact_id/site_id sequence changed across runs:\nfirst:  %+v\nsecond: %+v",
			first,
			second,
		)
	}
}

func TestReportFlagsDoNotChangeBorrowedReturnFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "bad.tetra")
	src := `
func bad(xs: borrow []u8) -> []u8:
    return xs.borrow()

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(1)
    return bad(xs).len
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	options := []compiler.BuildOptions{
		{Jobs: 1},
		{Jobs: 1, EmitPLIR: true},
		{Jobs: 1, EmitProof: true},
		{Jobs: 1, EmitAllocReport: true},
		{Jobs: 1, EmitMemoryReport: true},
		{Jobs: 1, Explain: true},
	}
	for i, opt := range options {
		outPath := filepath.Join(dir, "bad-out-"+string(rune('a'+i)))
		_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", opt)
		if err == nil ||
			!strings.Contains(
				err.Error(),
				"borrowed slice return requires '-> borrow []u8' or '.copy()'",
			) {
			t.Fatalf("option %d error = %v", i, err)
		}
	}
}

type memoryReportFactKey struct {
	SourceFactID string
	SiteID       string
}

func buildMemoryReportFactKeys(
	t *testing.T,
	srcPath string,
	outPath string,
) []memoryReportFactKey {
	t.Helper()
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitMemoryReport: true,
		MemoryRuntimeV2:  true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt %s: %v", outPath, err)
	}
	raw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report %s: %v", outPath, err)
	}
	var report memoryfacts.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse memory report %s: %v", outPath, err)
	}
	keys := make([]memoryReportFactKey, 0, len(report.Rows))
	for _, row := range report.Rows {
		if row.SourceFactID == "" || row.SiteID == "" {
			t.Fatalf("memory report row missing stable ids: %+v", row)
		}
		keys = append(keys, memoryReportFactKey{
			SourceFactID: string(row.SourceFactID),
			SiteID:       row.SiteID,
		})
	}
	return keys
}
