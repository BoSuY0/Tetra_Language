package lower

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func aggregateCleanupIRV1(t *testing.T, partial ...string) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	derived := pairReleaseDescriptors(t)
	binding := pairReleaseBinding(derived.Root.DescriptorID)
	binding.FunctionID, binding.ValueID = "dispose", "param:value"
	binding.BirthID = "entry:param:value"
	for i := range binding.Tokens {
		binding.Tokens[i].TokenOrdinal = uint32(i)
		binding.Tokens[i].Allocation.Kind = releasecontract.ReleaseAllocationInherited
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(binding, derived.Pool)
	if err != nil {
		t.Fatal(err)
	}
	types := pairReleaseTypes()
	checked := semantics.CheckedFunc{
		Name: "dispose", ParamSlots: 4, LocalSlots: 4,
		Decl: &frontend.FuncDecl{Name: "dispose", Params: []frontend.ParamDecl{
			{Name: "value", Ownership: "consume"},
		}},
		Locals: map[string]semantics.LocalInfo{
			"value": {Base: 0, SlotCount: 4, TypeName: "Pair"},
		},
	}
	release := allocplan.ReleasePlanV1{
		Schema: allocplan.ReleasePlanSchemaV1,
		ID:     "release:dispose:return", FunctionID: "dispose", ActionID: "cleanup:0",
		ActionSource: "return", Role: plir.ReleaseUseDrop, BindingID: binding.ID,
		BindingDigest: binding.Digest, DescriptorID: binding.DescriptorID,
		EarlyReleaseSafe: true, DropFlags: binding.DropFlags,
		SourceReleaseFacts: []string{"fixture:entry"}, ActionFactIDs: []string{"fixture:return"},
	}
	for _, descriptor := range derived.Pool.Descriptors {
		if descriptor.ID == binding.DescriptorID {
			release.DescriptorAction = descriptor.Action
		}
	}
	for _, token := range binding.Tokens {
		release.Tokens = append(release.Tokens, allocplan.ReleaseTokenPlanV1{
			LeafPath: token.LeafPath, TokenValueID: token.TokenValueID,
			TokenOrdinal: token.TokenOrdinal, AllocationKind: token.Allocation.Kind,
		})
	}
	release, err = allocplan.FinalizeReleasePlanV1(release)
	if err != nil {
		t.Fatal(err)
	}
	prog := plir.Function{
		Name: "dispose", ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
	}
	releases := []allocplan.ReleasePlanV1{release}
	for index, path := range partial {
		leaf := release
		leaf.ID, leaf.ActionID = "partial:"+path, "partial:"+path
		leaf.LeafPath = path
		leaf.ActionSource = releaseSource(frontend.Position{File: "partial", Line: index + 1, Col: 1})
		leaf, err = allocplan.FinalizeReleasePlanV1(leaf)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, leaf)
		prog.Ops = append(prog.Ops, plir.Operation{ID: leaf.ActionID, Kind: plir.OpRelease,
			Inputs: []string{"value." + path}})
	}
	f, err := buildCanonicalReleaseFunction(checked,
		prog,
		allocplan.FunctionPlan{Name: "dispose",
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
			Releases:        releases},
		&allocplan.Plan{ReleaseDescriptorPool: derived.Pool}, types)
	if err != nil {
		t.Fatal(err)
	}
	sig := semantics.FuncSig{
		ParamTypes: []string{"Pair"}, ParamOwnership: []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{derived.Root},
		ParamSlots:              4, ReturnType: "Int", ReturnSlots: 1,
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI("dispose", sig, types,
		derived.Pool.Descriptors, "linux-x64", true)
	if err != nil {
		t.Fatal(err)
	}
	l := &lowerer{canonicalRelease: f, localSlots: abi.contract.PhysicalParamSlots,
		islandSliceOwnerTokens: map[string]int{}, policyFailLabel: -1}
	if err := l.installLinuxX64ParamOwnerTokens(checked, abi, f); err != nil {
		t.Fatal(err)
	}
	if err := f.installTokenLocals(l); err != nil {
		t.Fatal(err)
	}
	for index, path := range partial {
		stmt := &frontend.DropStmt{At: frontend.Position{File: "partial", Line: index + 1, Col: 1},
			OwnerPath: "value." + path,
			Value:     &frontend.FieldAccessExpr{Base: &frontend.IdentExpr{Name: "value"}, Field: path}}
		if err := l.lowerStmt(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.emitCanonicalReleaseCleanup("return", frontend.Position{}); err != nil {
		t.Fatal(err)
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32})
	l.emit(ir.IRInstr{Kind: ir.IRReturn})
	fn := ir.IRFunc{Name: "dispose", ParamSlots: abi.contract.PhysicalParamSlots,
		LocalSlots: l.localSlots, ReturnSlots: 1, Instrs: l.instrs,
		OwnedParams: f.appendOwnedParams(nil)}
	if err := f.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	return f, fn
}

func TestAggregateCleanupNativeCodegenAcceptsCanonicalLeafPlans(t *testing.T) {
	_, fn := aggregateCleanupIRV1(t)
	if _, err := linux_x64.CodegenObjectLinuxX64([]ir.IRFunc{fn}); err != nil {
		t.Fatal(err)
	}
}

func TestPartialLeafDropNativePreservesSiblingCleanup(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("allocator-backed partial drop requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{{"first"}, {"second"}, {"first", "second"}} {
		t.Run(fmt.Sprint(paths), func(t *testing.T) {
			_, combine := aggregateClaimIRV1(t)
			f, dispose := aggregateCleanupIRV1(t, paths...)
			var cleanup []ir.IRInstr
			for id, plan := range f.expected {
				if plan.LeafPath == "" {
					cleanup = f.cleanupGroupsV1[id]
				}
			}
			state := uint64(3)
			for _, path := range paths {
				if path == "first" {
					state &^= 1
				} else {
					state &^= 2
				}
			}
			inserted := false
			for i := 0; len(cleanup) > 0 && i+len(cleanup) <= len(dispose.Instrs); i++ {
				if !reflect.DeepEqual(dispose.Instrs[i:i+len(cleanup)], cleanup) {
					continue
				}
				prefix := append([]ir.IRInstr(nil), dispose.Instrs[:i]...)
				prefix = append(prefix, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4},
					ir.IRInstr{Kind: ir.IRConstU64, ImmU64: state},
					ir.IRInstr{Kind: ir.IRCmpEqI32},
					ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 1000})
				dispose.Instrs = append(prefix, dispose.Instrs[i:]...)
				inserted = true
				break
			}
			if !inserted {
				t.Fatal("missing root cleanup for intermediate state oracle")
			}
			// The root cleanup must consume the remaining state, including
			// the sibling that was not explicitly dropped.
			dispose.Instrs[len(dispose.Instrs)-2] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4}
			dispose.Instrs = append(dispose.Instrs,
				ir.IRInstr{Kind: ir.IRLabel, Label: 1000},
				ir.IRInstr{Kind: ir.IRConstI32, Imm: 103}, ir.IRInstr{Kind: ir.IRReturn})
			if err := f.validateIR(dispose); err != nil {
				t.Fatal(err)
			}
			for _, optimized := range []bool{false, true} {
				assertNativeAggregateResultV1(t,
					[]ir.IRFunc{aggregateAllocatedMainV1(19, 37), combine, dispose, aggregateProcessBindingV1()},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			}
		})
	}
}

func TestAggregateCleanupRejectsChangedGuard(t *testing.T) {
	for _, change := range []string{"bit", "state", "branch", "omit", "duplicate"} {
		t.Run(change, func(t *testing.T) {
			f, fn := aggregateCleanupIRV1(t)
			for i := range fn.Instrs {
				if fn.Instrs[i].Kind != ir.IRTestBitI64 {
					continue
				}
				switch change {
				case "bit":
					fn.Instrs[i].Imm ^= 1
				case "state":
					fn.Instrs[i-1].Local++
				case "branch":
					fn.Instrs[i+1].Label++
				case "omit":
					fn.Instrs = append(fn.Instrs[:i-1], fn.Instrs[i+2:]...)
				case "duplicate":
					fn.Instrs = append(fn.Instrs, fn.Instrs...)
				}
				break
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("canonical verifier accepted changed cleanup guards")
			}
		})
	}
}

// aggregateProcessBindingV1 mirrors the generated binding accessor: the main
// fixture initializes the runtime, so the accessor lives in the same object.
func aggregateProcessBindingV1() ir.IRFunc {
	return ir.IRFunc{
		Name: runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, ReturnSlots: 2,
		Instrs: []ir.IRInstr{{Kind: ir.IRMemoryV2ProcessBinding}, {Kind: ir.IRReturn}},
	}
}

func aggregateAllocatedMainV1(first, second int32) ir.IRFunc {
	fn := ir.IRFunc{Name: "main", LocalSlots: 9, ReturnSlots: 1}
	emit := func(instrs ...ir.IRInstr) { fn.Instrs = append(fn.Instrs, instrs...) }
	call := func(name string, args, rets int) {
		emit(ir.IRInstr{Kind: ir.IRCall, Name: name, ArgSlots: args, RetSlots: rets})
	}
	checkStatus := func(label int) {
		emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: label},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(100 + label)},
			ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: label})
	}
	// init(out16) publishes the process binding; attach reads its domain.
	emit(ir.IRInstr{Kind: ir.IRMemoryV2Init})
	checkStatus(0)
	emit(ir.IRInstr{Kind: ir.IRConstU64, ImmU64: 1},
		ir.IRInstr{Kind: ir.IRMemoryV2ProcessBinding},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: 8})
	for _, value := range []uint64{0, 0, 1} {
		emit(ir.IRInstr{Kind: ir.IRConstU64, ImmU64: value})
	}
	call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2)
	emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: 6})
	checkStatus(1)
	for index, size := range []int32{first, second} {
		// The machine emitter obtains each real token from Memory Runtime v2.
		// Main's plan references are fixture inputs, not source-compiler evidence.
		ref := ir.IRReleasePlanRefV1{
			PlanID: fmt.Sprintf("fixture:allocate:%d", index), PlanDigest: "fixture:plan",
			ActionID: "allocate", ActionSource: "fixture", Role: "produce",
			BindingID: "fixture:allocation", BindingDigest: "fixture:binding",
			DescriptorID: "fixture:allocation", DescriptorAction: "release_allocation",
			EarlyReleaseSafe: true,
		}
		emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: size},
			canonicalAllocationReleaseInstr(ir.IRMakeSliceU8, ref, 4+index, frontend.Position{}),
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: index*2 + 1},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: index * 2})
	}
	for local := 0; local < 6; local++ {
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local})
	}
	call("combine", 6, 1)
	checkStatus(2)
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 6}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1})
	call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1)
	checkStatus(3)
	// The exit coordinator is fatal70 unless every worker detached and no
	// allocation is live, so OK proves the aggregate cleanup released all.
	call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
	emit(ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRCmpEqI32},
		ir.IRInstr{Kind: ir.IRReturn})
	return fn
}

func TestAggregateCleanupNativeReleasesRealAllocations(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("allocator-backed aggregate cleanup requires linux/amd64")
	}
	for _, sizes := range [][2]int32{{0, 0}, {1, 4097}, {65536, 17}} {
		t.Run(fmt.Sprint(sizes), func(t *testing.T) {
			f, combine := aggregateClaimIRV1(t)
			if err := f.validateIR(combine); err != nil {
				t.Fatal(err)
			}
			_, dispose := aggregateCleanupIRV1(t)
			provider, err := memrt.BuildLinuxX64V2FullObject()
			if err != nil {
				t.Fatal(err)
			}
			for _, optimized := range []bool{false, true} {
				assertNativeAggregateResultV1(t,
					[]ir.IRFunc{
						aggregateAllocatedMainV1(sizes[0], sizes[1]), combine, dispose,
						aggregateProcessBindingV1(),
					},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			}
		})
	}
}

func TestAggregateCleanupNativeClearsLiveState(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("allocator-backed aggregate cleanup requires linux/amd64")
	}
	_, combine := aggregateClaimIRV1(t)
	f, dispose := aggregateCleanupIRV1(t)
	// The first hidden parameter is the canonical drop-state word. Observe it
	// after cleanup; both released leaves must now be marked consumed.
	dispose.Instrs[len(dispose.Instrs)-2] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4}
	if err := f.validateIR(dispose); err != nil {
		t.Fatal(err)
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, optimized := range []bool{false, true} {
		assertNativeAggregateResultV1(t,
			[]ir.IRFunc{aggregateAllocatedMainV1(19, 37), combine, dispose, aggregateProcessBindingV1()},
			x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
	}
}

func TestAggregateCleanupNativeOracleDetectsMissingLeaf(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("allocator-backed aggregate cleanup requires linux/amd64")
	}
	for _, omitted := range []string{"first", "second"} {
		t.Run(omitted, func(t *testing.T) {
			_, combine := aggregateClaimIRV1(t)
			f, dispose := aggregateCleanupIRV1(t)
			var changed []ir.IRInstr
			for i := 0; i < len(dispose.Instrs); i++ {
				if i+2 < len(dispose.Instrs) && dispose.Instrs[i].Kind == ir.IRLoadLocal &&
					dispose.Instrs[i+1].Kind == ir.IRDropOwned &&
					dispose.Instrs[i+1].ReleaseLeafPath == omitted {
					i += 2 // Deliberately omit exactly one load/drop/finish group.
					continue
				}
				changed = append(changed, dispose.Instrs[i])
			}
			dispose.Instrs = changed
			if err := f.validateIR(dispose); err == nil {
				t.Fatal("canonical verifier accepted a missing leaf cleanup")
			}
			provider, err := memrt.BuildLinuxX64V2FullObject()
			if err != nil {
				t.Fatal(err)
			}
			for _, optimized := range []bool{false, true} {
				// Bypass the rejecting canonical verifier only in this negative
				// native probe: a leaked leaf leaves an allocation live, so the
				// exit coordinator's freeze transaction aborts fatally (MEMRT2011)
				// instead of returning a clean status.
				assertNativeAggregateFatalV1(t,
					[]ir.IRFunc{aggregateAllocatedMainV1(19, 37), combine, dispose, aggregateProcessBindingV1()},
					x64.CodegenOptions{ReleaseOptimize: optimized},
					runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage, provider)
			}
		})
	}
}

func TestAggregateCleanupNativeSkipsInactivePoisonedLeaf(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("allocator-backed aggregate cleanup requires linux/amd64")
	}
	for active := 0; active < 2; active++ {
		t.Run(fmt.Sprint(active), func(t *testing.T) {
			sizes := [2]int32{}
			sizes[active] = 23
			main := aggregateAllocatedMainV1(sizes[0], sizes[1])
			for i, instr := range main.Instrs {
				if instr.Kind != ir.IRCall || instr.Name != "combine" {
					continue
				}
				// Poison only an inactive, unallocated leaf. Correct live-state
				// guards must avoid both its invalid pointer and invalid token.
				inactive := 1 - active
				prefix := append([]ir.IRInstr(nil), main.Instrs[:i-6]...)
				prefix = append(prefix,
					ir.IRInstr{Kind: ir.IRConstU64, ImmU64: 1},
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: inactive * 2},
					ir.IRInstr{Kind: ir.IRConstU64, ImmU64: 99},
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: 4 + inactive})
				prefix = append(prefix, main.Instrs[i-6:i-2]...)
				prefix = append(prefix, ir.IRInstr{Kind: ir.IRConstU64, ImmU64: 1 << active})
				prefix = append(prefix, main.Instrs[i-2:i]...)
				prefix = append(prefix, ir.IRInstr{
					Kind: ir.IRCall, Name: "forward", ArgSlots: 7, RetSlots: 1})
				main.Instrs = append(prefix, main.Instrs[i+1:]...)
				break
			}
			f, forward := compositeForwardingIRV1(t)
			if err := f.validateIR(forward); err != nil {
				t.Fatal(err)
			}
			_, dispose := aggregateCleanupIRV1(t)
			provider, err := memrt.BuildLinuxX64V2FullObject()
			if err != nil {
				t.Fatal(err)
			}
			for _, optimized := range []bool{false, true} {
				assertNativeAggregateResultV1(t,
					[]ir.IRFunc{main, forward, dispose, aggregateProcessBindingV1()},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			}
		})
	}
}
