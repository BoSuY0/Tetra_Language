package lower

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

const asyncInoutPlanRootV4 = "lib.async_memory.relay_sum"

func asyncInoutPlanCertificateV4(t *testing.T) semantics.AsyncInoutSuspensionCertificateV4 {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	file := "compiler_async_memory_pack/lib/async_memory.tetra"
	raw, err := os.ReadFile(filepath.Join(root, "examples/microservices", file))
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw) + "\nfunc main() -> Int\nuses alloc, capability, mem:\n" +
		"    return fallback()\n"
	parsed, err := frontend.ParseFile([]byte(source), file)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: parsed.Module,
		Files:       []*frontend.FileAST{parsed},
		ByModule:    map[string]*frontend.FileAST{parsed.Module: parsed},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	certificate, refusal := semantics.BuildAsyncInoutSuspensionCertificateV4(checked,
		asyncInoutPlanRootV4)
	if refusal != nil {
		t.Fatalf("set 18 refused: %v", refusal)
	}
	return certificate
}

func asyncInoutPlanCloneV4(
	t *testing.T,
	plan AsyncInoutSuspensionPlanV4,
) AsyncInoutSuspensionPlanV4 {
	t.Helper()
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncInoutSuspensionPlanV4
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func asyncInoutPlanPathIndexV4(t *testing.T, plan AsyncInoutSuspensionPlanV4, name string) int {
	t.Helper()
	for index, path := range plan.Paths {
		if path.Name == name {
			return index
		}
	}
	t.Fatalf("plan has no path %s", name)
	return -1
}

func asyncInoutPlanStepIndexV4(t *testing.T, path AsyncInoutSuspensionPlanPathV4, kind string) int {
	t.Helper()
	for index, step := range path.Steps {
		if step.Kind == kind {
			return index
		}
	}
	t.Fatalf("path %s has no step %s", path.Name, kind)
	return -1
}

func asyncInoutPlanDigestBytesV4(t *testing.T, text string) [32]byte {
	t.Helper()
	digest, err := runtimeabi.AsyncInoutDigestBytesV4(text)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// asyncInoutPlanDriveV4 replays one path through the runtimeabi unit model of
// the lease transaction: the parent Int is 19, the child shadow becomes 19+23.
func asyncInoutPlanDriveV4(
	t *testing.T,
	certificate semantics.AsyncInoutSuspensionCertificateV4,
	registry *runtimeabi.AsyncInoutLeaseRegistryV4,
	generation uint64,
	path AsyncInoutSuspensionPlanPathV4,
) *runtimeabi.AsyncInoutLeaseTransactionV4 {
	t.Helper()
	lease := runtimeabi.AsyncInoutParentLeaseV4{
		State:                 runtimeabi.AsyncInoutLeaseStatePreparedV4,
		Flags:                 runtimeabi.AsyncInoutLeaseFlagScalarV4,
		LeaseHandle:           0x1001,
		LeaseGeneration:       generation,
		ParentFrameHandle:     0x2001,
		ParentFrameGeneration: 3,
		ChildFrameHandle:      0x2002,
		ChildFrameGeneration:  5,
		ParentSlotAddress:     0x7000_0040,
		ParentSlotBytes:       8,
		ParentSlotGeneration:  11,
		SourceSlotDigest:      asyncInoutPlanDigestBytesV4(t, certificate.Slot.SourceSlotDigest),
		ValueLayoutDigest: asyncInoutPlanDigestBytesV4(t,
			runtimeabi.AsyncInoutScalarValueLayoutDigestV4()),
		OwnerTokenLayoutDigest: asyncInoutPlanDigestBytesV4(t,
			runtimeabi.AsyncInoutNoOwnerTokensDigestV4()),
		TaskIdentityDigest: asyncInoutPlanDigestBytesV4(t,
			runtimeabi.AsyncInoutLeaseDigestTextV4("task", certificate.Call.FunctionID)),
	}
	cleanup := asyncInoutPlanDigestBytesV4(t, certificate.Terminal.CleanupPlanDigest)
	tx, err := registry.Prepare(lease, runtimeabi.AsyncInoutScalarShadowV4(19), cleanup)
	if err != nil {
		t.Fatalf("%s: prepare: %v", path.Name, err)
	}
	for _, step := range path.Steps {
		var err error
		switch step.Kind {
		case AsyncInoutPlanStepCommitShadowV4:
			err = tx.Commit()
		case AsyncInoutPlanStepShadowWriteV4:
			value, readErr := tx.ReadShadow()
			if readErr != nil || value != 19 {
				t.Fatalf("%s: shadow read %d, %v", path.Name, value, readErr)
			}
			err = tx.WriteShadow(value + 23)
		case AsyncInoutPlanStepClaimCommitV4:
			err = tx.Succeed()
		case AsyncInoutPlanStepClaimAbortV4:
			err = tx.Abort()
		case AsyncInoutPlanStepCloseBeginV4:
			err = tx.Close()
		case AsyncInoutPlanStepParentReleaseV4:
			err = tx.ReleaseParent()
		}
		if err != nil {
			t.Fatalf("%s: model step %s: %v", path.Name, step.Kind, err)
		}
		if step.To == runtimeabi.AsyncInoutLeaseStateClosedV4 &&
			tx.Lease.State != runtimeabi.AsyncInoutLeaseStateClosedV4 {
			t.Fatalf("%s: model state %d at %s, want CLOSED", path.Name, tx.Lease.State,
				step.Kind)
		}
	}
	return tx
}

func TestAsyncInoutSuspensionV4PlanTerminalPaths(t *testing.T) {
	certificate := asyncInoutPlanCertificateV4(t)
	plan, err := PlanAsyncInoutSuspensionV4(certificate)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncInoutSuspensionPlanV4(certificate, plan); err != nil {
		t.Fatal(err)
	}
	again, err := PlanAsyncInoutSuspensionV4(certificate)
	if err != nil || again.Digest != plan.Digest {
		t.Fatal("plan is not deterministic")
	}
	switch {
	case plan.Status != "UNSELECTED_CONTRACT" || plan.Selection != "NONE":
		t.Fatalf("status/selection = %s/%s", plan.Status, plan.Selection)
	case plan.Awaits != 2 || plan.PointerLeaves != 2 || plan.ValueBytes != 8 ||
		plan.FrameSlotBytes != 136:
		t.Fatalf("plan header = %+v", plan)
	}
	names := AsyncInoutPlanPathNamesV4(plan.Awaits)
	if len(plan.Paths) != len(names) || len(names) != 16 {
		t.Fatalf("plan has %d paths, want %d of 16", len(plan.Paths), len(names))
	}
	for _, want := range []string{"success", "failure_before_await_1", "failure_after_await_1",
		"failure_before_await_2", "failure_after_await_2", "cancel_before_write",
		"cancel_after_shadow_write", "race_commit_wins", "race_cancel_wins", "parent_unwind",
		"unobserved_outcome", "stale_lease", "stale_parent", "stale_child", "stale_slot",
		"stale_task"} {
		asyncInoutPlanPathIndexV4(t, plan, want)
	}
	committed := map[string]bool{"success": true, "race_commit_wins": true,
		"unobserved_outcome": true}
	registry := runtimeabi.NewAsyncInoutLeaseRegistryV4(40)
	commits, aborts := 0, 0
	for index, path := range plan.Paths {
		claims, writebacks, releases := 0, 0, 0
		for _, step := range path.Steps {
			switch step.Kind {
			case AsyncInoutPlanStepClaimCommitV4:
				claims++
				commits++
			case AsyncInoutPlanStepClaimAbortV4:
				claims++
				aborts++
			case AsyncInoutPlanStepWritebackV4:
				writebacks++
			case AsyncInoutPlanStepParentReleaseV4:
				releases++
			}
		}
		last := path.Steps[len(path.Steps)-1]
		wantWriteback, wantOutcome := 0, AsyncInoutPlanOutcomeAbortedV4
		if committed[path.Name] {
			wantWriteback, wantOutcome = 1, AsyncInoutPlanOutcomeCommittedV4
		}
		switch {
		case claims != 1:
			t.Fatalf("%s: %d terminal claims", path.Name, claims)
		case writebacks != wantWriteback || path.Outcome != wantOutcome:
			t.Fatalf("%s: writebacks %d outcome %s", path.Name, writebacks, path.Outcome)
		case releases != 1 || last.Kind != AsyncInoutPlanStepParentReleaseV4 ||
			last.From != runtimeabi.AsyncInoutLeaseStateClosedV4:
			t.Fatalf("%s: parent is not released last at CLOSED", path.Name)
		}
		tx := asyncInoutPlanDriveV4(t, certificate, registry, uint64(index+1), path)
		value, err := runtimeabi.AsyncInoutScalarValueV4(tx.Parent)
		wantValue := int32(19)
		if committed[path.Name] {
			wantValue = 42
		}
		switch {
		case err != nil || value != wantValue:
			t.Fatalf("%s: parent value %d (%v), want %d", path.Name, value, err, wantValue)
		case tx.Writebacks != wantWriteback || !tx.Released:
			t.Fatalf("%s: model writebacks %d released %v", path.Name, tx.Writebacks,
				tx.Released)
		case tx.Lease.CommitSequence != uint64(41+index):
			t.Fatalf("%s: commit sequence %d", path.Name, tx.Lease.CommitSequence)
		}
		if err := tx.ReleaseParent(); err == nil {
			t.Fatalf("%s: parent released twice", path.Name)
		}
	}
	if commits != 3 || aborts != 13 {
		t.Fatalf("commits/aborts = %d/%d, want 3/13", commits, aborts)
	}
	t.Logf("validated %d paths: %d commits, %d aborts, parent 19 -> 42 on commit",
		len(plan.Paths), commits, aborts)
}

type asyncInoutPlanForgeryV4 struct {
	name   string
	want   string
	mutate func(t *testing.T, plan *AsyncInoutSuspensionPlanV4)
}

// asyncInoutPlanCommitAfterV4 rebuilds an aborting path so that it commits its
// shadow after the given failure cause instead.
func asyncInoutPlanCommitAfterV4(cause string) func(*testing.T, *AsyncInoutSuspensionPlanV4) {
	return func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
		b := asyncInoutPlanBuilderV4{plan: *plan}
		b.prefix()
		b.awaits(plan.Awaits)
		step := b.stay(cause, AsyncInoutPlanActorChildV4)
		if cause == AsyncInoutPlanStepStaleV4 {
			step.Detail = "lease"
		}
		if cause != AsyncInoutPlanStepParentUnwindV4 {
			step.Await = plan.Awaits
		}
		b.shadowWrite()
		b.commitClaim()
		b.commitTail(true)
		index := asyncInoutPlanPathIndexV4(t, *plan, "failure_after_await_2")
		plan.Paths[index].Steps = b.steps
		plan.Paths[index].Outcome = AsyncInoutPlanOutcomeCommittedV4
	}
}

func asyncInoutPlanEditStepV4(
	pathName, kind string,
	edit func(step *AsyncInoutSuspensionPlanStepV4),
) func(*testing.T, *AsyncInoutSuspensionPlanV4) {
	return func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
		path := &plan.Paths[asyncInoutPlanPathIndexV4(t, *plan, pathName)]
		edit(&path.Steps[asyncInoutPlanStepIndexV4(t, *path, kind)])
	}
}

func asyncInoutPlanDropStepV4(pathName, kind string) func(*testing.T, *AsyncInoutSuspensionPlanV4) {
	return func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
		path := &plan.Paths[asyncInoutPlanPathIndexV4(t, *plan, pathName)]
		index := asyncInoutPlanStepIndexV4(t, *path, kind)
		path.Steps = append(path.Steps[:index], path.Steps[index+1:]...)
	}
}

func asyncInoutPlanChildStoreV4(store string) func(*testing.T, *AsyncInoutSuspensionPlanV4) {
	return func(_ *testing.T, plan *AsyncInoutSuspensionPlanV4) {
		plan.ChildFrameStores = append(plan.ChildFrameStores, store)
	}
}

func asyncInoutPlanForgeriesV4() []asyncInoutPlanForgeryV4 {
	sibling := runtimeabi.AsyncInoutLeaseDigestTextV4("source_slot", "sibling")
	wrongCarrier := runtimeabi.AsyncInoutLeaseDigestTextV4("carrier", "wrong")
	return []asyncInoutPlanForgeryV4{
		{"failure_with_writeback", "failure never writes back",
			asyncInoutPlanCommitAfterV4(AsyncInoutPlanStepSegmentFailV4)},
		{"stale_with_writeback", "failure never writes back",
			asyncInoutPlanCommitAfterV4(AsyncInoutPlanStepStaleV4)},
		{"unwind_with_writeback", "failure never writes back",
			asyncInoutPlanCommitAfterV4(AsyncInoutPlanStepParentUnwindV4)},
		{"abort_with_writeback", "without a commit claim",
			func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
				path := &plan.Paths[asyncInoutPlanPathIndexV4(t, *plan, "failure_after_await_1")]
				index := asyncInoutPlanStepIndexV4(t, *path, AsyncInoutPlanStepCleanShadowV4)
				step := path.Steps[index]
				step.Kind, step.Bytes = AsyncInoutPlanStepWritebackV4, plan.ValueBytes
				step.SlotDigest = plan.SourceSlotDigest
				step.SlotFlags = path.Steps[index-1].SlotFlags
				path.Steps = append(path.Steps[:index],
					append([]AsyncInoutSuspensionPlanStepV4{step}, path.Steps[index:]...)...)
			}},
		{"success_without_writeback", "without the one writeback",
			asyncInoutPlanDropStepV4("success", AsyncInoutPlanStepWritebackV4)},
		{"partial_value", "stores 4 bytes", asyncInoutPlanEditStepV4("success",
			AsyncInoutPlanStepWritebackV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.Bytes = 4 })},
		{"parent_address_in_child", "forbidden parent_slot_address",
			asyncInoutPlanChildStoreV4("parent_slot_address")},
		{"cap_mem_in_child", "forbidden cap.mem", asyncInoutPlanChildStoreV4("cap.mem")},
		{"memory_pair_in_child", "forbidden memory_pair",
			asyncInoutPlanChildStoreV4("memory_pair")},
		{"extra_child_store", "child frame stores differ",
			asyncInoutPlanChildStoreV4("shadow_copy")},
		{"uninitialized_shadow", "slot flags 0, want 1", asyncInoutPlanEditStepV4("success",
			AsyncInoutPlanStepCommitShadowV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.SlotFlags = 0 })},
		{"dirty_mismatch", "slot flags 1, want 3", asyncInoutPlanEditStepV4("success",
			AsyncInoutPlanStepShadowWriteV4,
			func(step *AsyncInoutSuspensionPlanStepV4) {
				step.SlotFlags = runtimeabi.AsyncInoutSlotFlagInitializedV4
			})},
		{"commit_without_dirty", "slot flags 3, want 1",
			asyncInoutPlanDropStepV4("success", AsyncInoutPlanStepShadowWriteV4)},
		{"duplicate_terminal_claim", "2 terminal claims", asyncInoutPlanEditStepV4(
			"race_cancel_wins", AsyncInoutPlanStepClaimLostV4,
			func(step *AsyncInoutSuspensionPlanStepV4) {
				step.Kind = AsyncInoutPlanStepClaimCommitV4
			})},
		{"no_terminal_claim", "0 terminal claims",
			asyncInoutPlanDropStepV4("race_cancel_wins", AsyncInoutPlanStepClaimAbortV4)},
		{"early_parent_release", "parent release is not the one last step",
			func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
				path := &plan.Paths[asyncInoutPlanPathIndexV4(t, *plan, "success")]
				release := path.Steps[len(path.Steps)-1]
				index := asyncInoutPlanStepIndexV4(t, *path, AsyncInoutPlanStepCloseBeginV4)
				release.From, release.To = path.Steps[index].From, path.Steps[index].From
				steps := append([]AsyncInoutSuspensionPlanStepV4{}, path.Steps[:index]...)
				steps = append(steps, release)
				path.Steps = append(steps, path.Steps[index:len(path.Steps)-1]...)
			}},
		{"release_before_closed", "parent released before the lease is CLOSED",
			asyncInoutPlanEditStepV4("success", AsyncInoutPlanStepParentReleaseV4,
				func(step *AsyncInoutSuspensionPlanStepV4) {
					step.From = runtimeabi.AsyncInoutLeaseStateClosingV4
				})},
		{"sibling_slot_writeback", "from a sibling slot", asyncInoutPlanEditStepV4("success",
			AsyncInoutPlanStepWritebackV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.SlotDigest = sibling })},
		{"sibling_slot_copy", "does not copy into the bound", asyncInoutPlanEditStepV4(
			"success", AsyncInoutPlanStepCommitShadowV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.SlotDigest = sibling })},
		{"wrong_carrier_outcome", "through a wrong typed carrier", asyncInoutPlanEditStepV4(
			"success", AsyncInoutPlanStepOutcomeObservedV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.CarrierDigest = wrongCarrier })},
		{"wrong_carrier_abort", "through a wrong typed carrier", asyncInoutPlanEditStepV4(
			"cancel_before_write", AsyncInoutPlanStepResolveCarrierV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.CarrierDigest = wrongCarrier })},
		{"wrong_carrier_header", "typed carrier digest differs",
			func(_ *testing.T, plan *AsyncInoutSuspensionPlanV4) {
				plan.CarrierDigest = wrongCarrier
			}},
		{"stale_sequence", "sequence 0, want 1", asyncInoutPlanEditStepV4("stale_slot",
			AsyncInoutPlanStepPublishAbortV4,
			func(step *AsyncInoutSuspensionPlanStepV4) { step.Sequence = 0 })},
		{"illegal_edge", "state edge", asyncInoutPlanEditStepV4("success",
			AsyncInoutPlanStepPublishCommitV4,
			func(step *AsyncInoutSuspensionPlanStepV4) {
				step.To = runtimeabi.AsyncInoutLeaseStateClosedV4
			})},
		{"selected_plan", "not an unselected contract",
			func(_ *testing.T, plan *AsyncInoutSuspensionPlanV4) { plan.Selection = "LINUX_X64" }},
		{"unowned_cancel_commit", "neither won nor lost", asyncInoutPlanDropStepV4(
			"race_commit_wins", AsyncInoutPlanStepClaimLostV4)},
		{"claim_lost_without_race", "without a racing winner",
			func(t *testing.T, plan *AsyncInoutSuspensionPlanV4) {
				path := &plan.Paths[asyncInoutPlanPathIndexV4(t, *plan, "success")]
				index := asyncInoutPlanStepIndexV4(t, *path, AsyncInoutPlanStepValidateV4)
				lost := path.Steps[index]
				lost.Kind, lost.SlotDigest = AsyncInoutPlanStepClaimLostV4, ""
				path.Steps = append(path.Steps[:index],
					append([]AsyncInoutSuspensionPlanStepV4{lost}, path.Steps[index:]...)...)
			}},
		{"repeated_path", "repeats", func(_ *testing.T, plan *AsyncInoutSuspensionPlanV4) {
			plan.Paths = append(plan.Paths, plan.Paths[0])
		}},
	}
}

func TestAsyncInoutSuspensionV4RefusesForgedPlans(t *testing.T) {
	certificate := asyncInoutPlanCertificateV4(t)
	plan, err := PlanAsyncInoutSuspensionV4(certificate)
	if err != nil {
		t.Fatal(err)
	}
	forgeries := asyncInoutPlanForgeriesV4()
	for _, forgery := range forgeries {
		forged := asyncInoutPlanCloneV4(t, plan)
		forgery.mutate(t, &forged)
		digest, err := asyncInoutPlanDigestV4(forged)
		if err != nil {
			t.Fatal(err)
		}
		forged.Digest = digest
		err = ValidateAsyncInoutSuspensionPlanV4(certificate, forged)
		if err == nil || !strings.Contains(err.Error(), forgery.want) {
			t.Errorf("%s: error %v, want %q", forgery.name, err, forgery.want)
		}
	}
	stale := asyncInoutPlanCloneV4(t, plan)
	stale.Paths[0].Steps[0].Detail = "edited"
	if err := ValidateAsyncInoutSuspensionPlanV4(certificate, stale); err == nil ||
		!strings.Contains(err.Error(), "plan digest differs") {
		t.Errorf("unrestamped edit: %v", err)
	}
	forgedCertificate := certificate
	forgedCertificate.Digest = runtimeabi.AsyncInoutLeaseDigestTextV4("forged")
	if err := ValidateAsyncInoutSuspensionPlanV4(forgedCertificate, plan); err == nil {
		t.Error("forged certificate digest accepted")
	}
	if _, err := PlanAsyncInoutSuspensionV4(forgedCertificate); err == nil {
		t.Error("plan built from a forged certificate")
	}
	t.Logf("refused %d forged plans", len(forgeries))
}

func TestAsyncInoutSuspensionV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_inout_lease_v4.go":     true,
		"compiler/internal/semantics/async_inout_suspension_v4.go": true,
		"compiler/internal/lower/async_inout_suspension_v4.go":     true,
	}
	names := map[string]bool{}
	for path := range owned {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, path), nil,
			parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.IsExported() {
					names[decl.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Name.IsExported() {
							names[spec.Name.Name] = true
						}
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							if name.IsExported() {
								names[name.Name] = true
							}
						}
					}
				}
			}
		}
	}
	for name := range names {
		if !strings.Contains(name, "AsyncInout") {
			t.Fatalf("exported name %s does not contain the AsyncInout guard text", name)
		}
	}
	if len(names) < 100 {
		t.Fatalf("only %d exported names were collected", len(names))
	}
	scanned := 0
	for _, dir := range []string{"compiler", "cli", "tools", "internal", "runtime"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				name := entry.Name()
				if strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if owned[filepath.ToSlash(rel)] {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			if !strings.Contains(string(raw), "AsyncInout") {
				return nil
			}
			for name := range names {
				if strings.Contains(string(raw), name) {
					t.Errorf("%s references %s outside the owned contract files", rel, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 1000 {
		t.Fatalf("scanned only %d production files", scanned)
	}
	t.Logf("checked %d exported names against %d production files", len(names), scanned)
}
