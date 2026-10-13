package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

const GuardedConsumeViewPhysicalSchemaV3 = "tetra.guarded-consume-view-physical.v3"

// GuardedConsumeViewPhysicalV3 is minted only by canonical lowering after its
// complete physical proof. It binds the checked source row to the whole
// pre-optimization function. A later IR summary cannot mint or rebase it.
type GuardedConsumeViewPhysicalV3 struct {
	Schema                  string                               `json:"schema"`
	SourceDigest            string                               `json:"source_digest"`
	Module                  string                               `json:"module"`
	Function                string                               `json:"function"`
	PreOptFunctionDigest    string                               `json:"pre_opt_function_digest"`
	RootDescriptor          string                               `json:"root_descriptor"`
	RootBase                int                                  `json:"root_base"`
	RootSlots               int                                  `json:"root_slots"`
	RootScalarKinds         []ir.IRScalarKindV1                  `json:"root_scalar_kinds"`
	ParamScalarKinds        []ir.IRScalarKindV1                  `json:"param_scalar_kinds"`
	SourceValueBaseLocal    int                                  `json:"source_value_base_local"`
	OwnedParams             []ir.IROwnedParam                    `json:"owned_params"`
	IslandCapabilityLocal   int                                  `json:"island_capability_local"`
	PatternOwnerLocal       int                                  `json:"pattern_owner_local"`
	HasHeapLeaf             bool                                 `json:"has_heap_leaf"`
	HeapPointerLocal        int                                  `json:"heap_pointer_local,omitempty"`
	HeapLengthLocal         int                                  `json:"heap_length_local,omitempty"`
	HeapTokenLocal          int                                  `json:"heap_token_local,omitempty"`
	RequiresMemDomain       bool                                 `json:"requires_mem_domain"`
	MemoryDomainLocal       int                                  `json:"memory_domain_local"`
	AllocatorAuthorityLocal int                                  `json:"allocator_authority_local"`
	ContractDigest          string                               `json:"contract_digest"`
	CallABIDigest           string                               `json:"call_abi_digest"`
	LogicalCallABIDigest    string                               `json:"logical_call_abi_digest"`
	HiddenScalarKinds       [2]ir.IRScalarKindV1                 `json:"hidden_scalar_kinds"`
	Entry                   GuardedConsumeViewPhysicalEntryV3    `json:"entry"`
	Views                   []GuardedConsumeViewPhysicalOriginV3 `json:"views"`

	Terminals []GuardedConsumeViewPhysicalTerminalV3 `json:"terminals"`
	Digest    string                                 `json:"digest"`
}

// Branch sites name the exact lower-produced root tests. The final verifier
// must also recompute every reachable IR edge and reaching definition.
type GuardedConsumeViewPhysicalEntryV3 struct {
	OptionalGuardOperation string `json:"optional_guard_operation"`
	CaseTestOperation      string `json:"case_test_operation,omitempty"`
	PresentLoadIndex       int    `json:"present_load_index"`
	PresentBranchIndex     int    `json:"present_branch_index"`
	NoneLabel              int    `json:"none_label"`
	TagLoadIndex           int    `json:"tag_load_index"`
	HeldBranchIndex        int    `json:"held_branch_index"`
	OtherLabel             int    `json:"other_label"`
	OwnerLoadIndex         int    `json:"owner_load_index"`
	OwnerStoreIndex        int    `json:"owner_store_index"`
}

type GuardedConsumeViewPhysicalOriginV3 struct {
	Name              string               `json:"name"`
	SourceOperation   string               `json:"source_operation"`
	Source            string               `json:"source"`
	AllocationID      string               `json:"allocation_id"`
	MakeIndex         int                  `json:"make_index"`
	ViewBase          int                  `json:"view_base"`
	TokenLocal        int                  `json:"token_local"`
	LengthStoreIndex  int                  `json:"length_store_index"`
	PointerStoreIndex int                  `json:"pointer_store_index"`
	TokenStoreIndex   int                  `json:"token_store_index"`
	ScalarKinds       [3]ir.IRScalarKindV1 `json:"scalar_kinds"`
}

type GuardedConsumeViewPhysicalTerminalV3 struct {
	SourceOperation  string             `json:"source_operation"`
	SourceBlock      string             `json:"source_block"`
	Source           string             `json:"source"`
	Kind             plir.OperationKind `json:"kind"`
	ReturnIndex      int                `json:"return_index"`
	IslandDropIndex  int                `json:"island_drop_index"`
	IslandFreeIndex  int                `json:"island_free_index"`
	HeapDropIndex    int                `json:"heap_drop_index,omitempty"`
	HeapReleaseIndex int                `json:"heap_release_index,omitempty"`
	ViewClearStores  [][3]int           `json:"view_clear_stores"`
	CleanupBindings  []string           `json:"cleanup_bindings"`
	LiveViewSets     [][]string         `json:"live_view_sets"`
}

func CloneGuardedConsumeViewPhysicalV3(
	row GuardedConsumeViewPhysicalV3,
) GuardedConsumeViewPhysicalV3 {
	row.RootScalarKinds = slices.Clone(row.RootScalarKinds)
	row.ParamScalarKinds = slices.Clone(row.ParamScalarKinds)
	row.OwnedParams = slices.Clone(row.OwnedParams)
	for index := range row.OwnedParams {
		row.OwnedParams[index].Guards = slices.Clone(row.OwnedParams[index].Guards)
	}
	row.Views = slices.Clone(row.Views)
	row.Terminals = slices.Clone(row.Terminals)
	for index := range row.Terminals {
		row.Terminals[index].ViewClearStores = slices.Clone(row.Terminals[index].ViewClearStores)
		row.Terminals[index].CleanupBindings = slices.Clone(row.Terminals[index].CleanupBindings)
		live := row.Terminals[index].LiveViewSets
		row.Terminals[index].LiveViewSets = make([][]string, len(live))
		for set, names := range live {
			row.Terminals[index].LiveViewSets[set] = slices.Clone(names)
		}
	}
	return row
}

// GuardedConsumeViewIRFuncDigestV3 includes the complete ordered IRFunc wire.
// Its callers must not normalize or select only the fields they expect to use.
func GuardedConsumeViewIRFuncDigestV3(fn ir.IRFunc) (string, error) {
	raw, err := json.Marshal(fn)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "guarded-consume-view-ir-func:sha256:" + hex.EncodeToString(sum[:]), nil
}

func FinalizeGuardedConsumeViewPhysicalV3(
	row GuardedConsumeViewPhysicalV3,
) (GuardedConsumeViewPhysicalV3, error) {
	row = CloneGuardedConsumeViewPhysicalV3(row)
	row.Digest = ""
	if row.Schema != GuardedConsumeViewPhysicalSchemaV3 || row.SourceDigest == "" ||
		row.Function == "" || row.PreOptFunctionDigest == "" ||
		row.RootDescriptor == "" || row.RootBase < 0 || row.RootSlots <= 0 ||
		len(row.RootScalarKinds) != row.RootSlots || row.SourceValueBaseLocal < 0 ||
		len(row.ParamScalarKinds) == 0 || len(row.OwnedParams) == 0 ||
		row.IslandCapabilityLocal < 0 || row.PatternOwnerLocal < 0 ||
		row.Entry.OptionalGuardOperation == "" || row.Entry.PresentLoadIndex < 0 ||
		row.Entry.PresentBranchIndex < 0 || row.Entry.TagLoadIndex < 0 ||
		row.Entry.HeldBranchIndex < 0 || row.Entry.OwnerLoadIndex < 0 ||
		row.Entry.OwnerStoreIndex < 0 || len(row.Views) < 2 ||
		len(row.Terminals) == 0 || row.ContractDigest == "" ||
		row.CallABIDigest == "" || row.LogicalCallABIDigest == "" {
		return GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
			"guarded consume view physical: incomplete lowering row",
		)
	}
	seenViews := map[string]bool{}
	for _, view := range row.Views {
		if view.Name == "" || view.SourceOperation == "" || view.Source == "" ||
			view.AllocationID == "" || view.MakeIndex < 0 || view.ViewBase < 0 ||
			view.TokenLocal < 0 || view.LengthStoreIndex < 0 ||
			view.PointerStoreIndex < 0 || view.TokenStoreIndex < 0 ||
			seenViews[view.SourceOperation] {
			return GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"guarded consume view physical: invalid view origin",
			)
		}
		seenViews[view.SourceOperation] = true
	}
	seenTerminals := map[string]bool{}
	for _, terminal := range row.Terminals {
		if terminal.SourceOperation == "" || terminal.SourceBlock == "" ||
			terminal.Source == "" || terminal.ReturnIndex < 0 ||
			terminal.IslandDropIndex < 0 || terminal.IslandFreeIndex < 0 ||
			terminal.Kind != plir.OpReturn && terminal.Kind != plir.OpThrow ||
			len(terminal.ViewClearStores) != len(row.Views) ||
			seenTerminals[terminal.SourceOperation] {
			return GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"guarded consume view physical: invalid terminal origin",
			)
		}
		seenTerminals[terminal.SourceOperation] = true
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return GuardedConsumeViewPhysicalV3{}, err
	}
	sum := sha256.Sum256(raw)
	row.Digest = "guarded-consume-view-physical:sha256:" + hex.EncodeToString(sum[:])
	return row, nil
}

// VerifyGuardedConsumeViewPhysicalRowsV3 binds each lower-only row to one
// checked source row. It does not replace the physical CFG proof.
func VerifyGuardedConsumeViewPhysicalRowsV3(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("guarded consume view physical: missing plan")
	}
	if len(plan.GuardedConsumeViewPhysicalV3) != len(plan.GuardedConsumeViewCFGV3) {
		return fmt.Errorf("guarded consume view physical: source and physical row counts differ")
	}
	for index, source := range plan.GuardedConsumeViewCFGV3 {
		row := plan.GuardedConsumeViewPhysicalV3[index]
		want, err := FinalizeGuardedConsumeViewPhysicalV3(row)
		if err != nil || want.Digest != row.Digest ||
			row.SourceDigest != source.Digest || row.Module != source.Source.Module ||
			row.Function != source.Source.Function ||
			row.Entry.OptionalGuardOperation != source.Source.PatternAlias.OptionalGuardOperation ||
			row.Entry.CaseTestOperation != source.Source.PatternAlias.CaseTestOperation ||
			len(row.Views) != len(source.Source.Views) ||
			len(row.Terminals) != len(source.Source.Terminals) {
			return fmt.Errorf("guarded consume view physical: row %d does not match checked source", index)
		}
		for viewIndex, origin := range source.Source.Views {
			view := row.Views[viewIndex]
			if view.Name != origin.Name || view.SourceOperation != origin.Operation ||
				view.Source != origin.Source {
				return fmt.Errorf(
					"guarded consume view physical: row %d view %d changed source",
					index,
					viewIndex,
				)
			}
		}
		for terminalIndex, origin := range source.Source.Terminals {
			terminal := row.Terminals[terminalIndex]
			if terminal.SourceOperation != origin.Operation ||
				terminal.SourceBlock != origin.Block || terminal.Source != origin.Source ||
				terminal.Kind != origin.Kind ||
				!reflect.DeepEqual(terminal.CleanupBindings, origin.CleanupBindings) ||
				!reflect.DeepEqual(terminal.LiveViewSets, origin.LiveViewSets) {
				return fmt.Errorf(
					"guarded consume view physical: row %d terminal %d changed source",
					index,
					terminalIndex,
				)
			}
		}
	}
	return nil
}

// VerifyGuardedConsumeViewWholeFuncV3 enforces the interim optimizer policy:
// selected V3 functions keep their exact lower-produced wire through all
// passes. A future optimizer translation needs a separate checked contract.
func VerifyGuardedConsumeViewWholeFuncV3(plan *Plan, program *ir.IRProgram) error {
	if err := VerifyGuardedConsumeViewPhysicalRowsV3(plan); err != nil {
		return err
	}
	if program == nil {
		return fmt.Errorf("guarded consume view physical: missing IR program")
	}
	functions := make(map[string]ir.IRFunc, len(program.Funcs))
	for _, fn := range program.Funcs {
		if _, duplicate := functions[fn.Name]; duplicate {
			return fmt.Errorf("guarded consume view physical: duplicate IR function %q", fn.Name)
		}
		functions[fn.Name] = fn
	}
	for _, row := range plan.GuardedConsumeViewPhysicalV3 {
		fn, found := functions[row.Function]
		if !found {
			return fmt.Errorf("guarded consume view physical: missing IR function %q", row.Function)
		}
		digest, err := GuardedConsumeViewIRFuncDigestV3(fn)
		if err != nil || digest != row.PreOptFunctionDigest ||
			fn.SourceValueBaseLocal != row.SourceValueBaseLocal ||
			!slices.Equal(fn.ParamScalarKinds, row.ParamScalarKinds) ||
			!reflect.DeepEqual(fn.OwnedParams, row.OwnedParams) ||
			fn.RequiresMemDomain != row.RequiresMemDomain ||
			fn.MemoryDomainLocal != row.MemoryDomainLocal ||
			fn.AllocatorAuthorityLocal != row.AllocatorAuthorityLocal ||
			fn.ContractDigest != row.ContractDigest ||
			fn.CallABIDigest != row.CallABIDigest ||
			fn.LogicalCallABIDigest != row.LogicalCallABIDigest ||
			row.RootBase+row.RootSlots > len(fn.LocalScalarKinds) ||
			!slices.Equal(fn.LocalScalarKinds[row.RootBase:row.RootBase+row.RootSlots],
				row.RootScalarKinds) {
			return fmt.Errorf("guarded consume view physical: retained function %q changed", row.Function)
		}
		if row.RequiresMemDomain && (row.MemoryDomainLocal < 0 ||
			row.AllocatorAuthorityLocal < 0 ||
			row.MemoryDomainLocal >= len(fn.LocalScalarKinds) ||
			row.AllocatorAuthorityLocal >= len(fn.LocalScalarKinds) ||
			row.HiddenScalarKinds != [2]ir.IRScalarKindV1{
				fn.LocalScalarKinds[row.MemoryDomainLocal],
				fn.LocalScalarKinds[row.AllocatorAuthorityLocal]}) {
			return fmt.Errorf(
				"guarded consume view physical: hidden Memory lanes changed in %q",
				row.Function,
			)
		}
		for _, view := range row.Views {
			if view.MakeIndex >= len(fn.Instrs) ||
				fn.Instrs[view.MakeIndex].Kind != ir.IRIslandMakeSliceU8 ||
				fn.Instrs[view.MakeIndex].Name != view.AllocationID ||
				frontend.FormatPos(fn.Instrs[view.MakeIndex].Pos) != view.Source {
				return fmt.Errorf("guarded consume view physical: view origin changed in %q", row.Function)
			}
		}
	}
	return nil
}

// VerifyGuardedConsumeViewPhysicalIRV3 replays the lower-produced sites over
// the actual reachable IR CFG. The checked source row and the lower-only row
// are separate inputs; neither a matching name nor a function digest alone
// authorizes an inactive payload read or an omitted terminal cleanup.
func VerifyGuardedConsumeViewPhysicalIRV3(plan *Plan, program *ir.IRProgram) error {
	if err := VerifyGuardedConsumeViewWholeFuncV3(plan, program); err != nil {
		return err
	}
	functions := make(map[string]ir.IRFunc, len(program.Funcs))
	for _, fn := range program.Funcs {
		functions[fn.Name] = fn
	}
	for index, checked := range plan.GuardedConsumeViewCFGV3 {
		row := plan.GuardedConsumeViewPhysicalV3[index]
		fn, found := functions[row.Function]
		if !found {
			return fmt.Errorf("guarded consume view physical: missing %q", row.Function)
		}
		if err := verifyGuardedConsumeViewPhysicalFuncV3(checked, row, fn); err != nil {
			return fmt.Errorf("guarded consume view physical: %s: %w", row.Function, err)
		}
	}
	return nil
}

type guardedConsumeViewIRGraphV3 struct {
	edges     [][]int
	labels    map[int]int
	reachable []bool
}

func guardedConsumeViewIRGraphForV3(fn ir.IRFunc) (guardedConsumeViewIRGraphV3, error) {
	n := len(fn.Instrs)
	if n == 0 {
		return guardedConsumeViewIRGraphV3{}, fmt.Errorf("empty function")
	}
	graph := guardedConsumeViewIRGraphV3{
		edges: make([][]int, n), labels: make(map[int]int), reachable: make([]bool, n),
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if _, duplicate := graph.labels[instr.Label]; duplicate {
			return guardedConsumeViewIRGraphV3{}, fmt.Errorf("duplicate IR label")
		}
		graph.labels[instr.Label] = index
	}
	for index, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRReturn:
			continue
		case ir.IRJmp, ir.IRJmpIfZero:
			target, found := graph.labels[instr.Label]
			if !found || target <= index {
				return guardedConsumeViewIRGraphV3{}, fmt.Errorf("missing or cyclic IR branch")
			}
			graph.edges[index] = append(graph.edges[index], target)
			if instr.Kind == ir.IRJmp {
				continue
			}
		}
		if index+1 >= n {
			return guardedConsumeViewIRGraphV3{}, fmt.Errorf("reachable IR falls off function")
		}
		graph.edges[index] = append(graph.edges[index], index+1)
	}
	var visit func(int)
	visit = func(index int) {
		if graph.reachable[index] {
			return
		}
		graph.reachable[index] = true
		for _, next := range graph.edges[index] {
			visit(next)
		}
	}
	visit(0)
	return graph, nil
}

func (g guardedConsumeViewIRGraphV3) path(from, target, excluded int) bool {
	if from < 0 || target < 0 || from >= len(g.edges) || target >= len(g.edges) ||
		from == excluded {
		return false
	}
	seen := make([]bool, len(g.edges))
	queue := []int{from}
	for len(queue) != 0 {
		index := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if index == target {
			return true
		}
		if seen[index] {
			continue
		}
		seen[index] = true
		for _, next := range g.edges[index] {
			if next != excluded && !seen[next] {
				queue = append(queue, next)
			}
		}
	}
	return false
}

func (g guardedConsumeViewIRGraphV3) dominates(site, target int) bool {
	return site >= 0 && target >= 0 && site < len(g.edges) &&
		target < len(g.edges) && g.reachable[site] && g.reachable[target] &&
		!g.path(0, target, site)
}

func guardedConsumeViewIRAtV3(fn ir.IRFunc, index int, kind ir.IRInstrKind, local int) bool {
	return index >= 0 && index < len(fn.Instrs) &&
		fn.Instrs[index].Kind == kind && fn.Instrs[index].Local == local
}

func guardedConsumeViewGuardAtV3(
	fn ir.IRFunc, graph guardedConsumeViewIRGraphV3, start, present, tag int,
	ordinal int32, skip int,
) bool {
	if start < 0 || start+5 >= len(fn.Instrs) || skip < 0 ||
		skip >= len(fn.Instrs) || fn.Instrs[skip].Kind != ir.IRLabel ||
		!guardedConsumeViewIRAtV3(fn, start, ir.IRLoadLocal, present) ||
		fn.Instrs[start+1].Kind != ir.IRJmpIfZero ||
		graph.labels[fn.Instrs[start+1].Label] != skip ||
		!guardedConsumeViewIRAtV3(fn, start+2, ir.IRLoadLocal, tag) ||
		fn.Instrs[start+3].Kind != ir.IRConstI32 ||
		fn.Instrs[start+3].Imm != ordinal ||
		fn.Instrs[start+4].Kind != ir.IRCmpEqI32 ||
		fn.Instrs[start+5].Kind != ir.IRJmpIfZero ||
		graph.labels[fn.Instrs[start+5].Label] != skip {
		return false
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRJmpIfZero {
			continue
		}
		target := graph.labels[instr.Label]
		if target > start && target < skip {
			return false
		}
		if target == skip && index != start+1 && index != start+5 {
			return false
		}
	}
	return true
}

func verifyGuardedConsumeViewPhysicalFuncV3(
	checked GuardedConsumeViewCFGV3, row GuardedConsumeViewPhysicalV3, fn ir.IRFunc,
) error {
	source := checked.Source
	if row.RootBase < 0 || row.RootSlots < 3 ||
		row.RootBase != fn.SourceValueBaseLocal ||
		row.RootBase+row.RootSlots > fn.ParamSlots ||
		len(fn.OwnedParams) != 1+boolIntGuardedViewV3(row.HasHeapLeaf) ||
		row.IslandCapabilityLocal < row.RootBase ||
		row.IslandCapabilityLocal >= row.RootBase+row.RootSlots ||
		row.PatternOwnerLocal < fn.ParamSlots || row.PatternOwnerLocal >= fn.LocalSlots ||
		len(row.Views) != len(source.Views) || len(row.Terminals) != len(source.Terminals) {
		return fmt.Errorf("checked root or owned-parameter inventory changed")
	}
	ordinal := source.PatternAlias.CaseOrdinal
	guards := []ir.IRIslandResultGuardV2{
		{Slot: row.RootSlots - 1, Kind: ir.IRIslandResultOptionalPresentV2},
		{Slot: 0, Kind: ir.IRIslandResultEnumTagEqV2, ExpectedOrdinal: ordinal},
	}
	islandCount, heapCount := 0, 0
	heapBindingID := ""
	for _, owned := range fn.OwnedParams {
		if owned.GuardedParamIndex != 0 || owned.GuardedRootLocal != row.RootBase ||
			owned.GuardedRootDescriptor != row.RootDescriptor ||
			!slices.Equal(owned.Guards, guards) {
			return fmt.Errorf("owned parameter lost exact checked guards")
		}
		switch owned.OwnershipDomain {
		case ir.IROwnershipDomainIsland:
			if owned.Local != row.IslandCapabilityLocal ||
				owned.ReleaseBinding.BindingID != source.IslandBindingID ||
				owned.ReleaseBinding.DescriptorID != source.PatternAlias.IslandDescriptorID ||
				owned.HasOwnerToken {
				return fmt.Errorf("Island parameter changed owner")
			}
			islandCount++
		case ir.IROwnershipDomainHeap:
			if !row.HasHeapLeaf || owned.Local != row.HeapPointerLocal ||
				owned.OwnerTokenLocal != row.HeapTokenLocal || !owned.HasOwnerToken ||
				owned.Local+1 != row.HeapLengthLocal ||
				owned.ReleaseBinding.BindingID == source.IslandBindingID {
				return fmt.Errorf("heap parameter changed owner token")
			}
			heapCount++
			heapBindingID = owned.ReleaseBinding.BindingID
		default:
			return fmt.Errorf("unknown owned parameter lane")
		}
	}
	if islandCount != 1 || heapCount != boolIntGuardedViewV3(row.HasHeapLeaf) {
		return fmt.Errorf("owned parameter lanes are missing or duplicated")
	}
	graph, err := guardedConsumeViewIRGraphForV3(fn)
	if err != nil {
		return err
	}
	entry := row.Entry
	if entry.PresentBranchIndex != entry.PresentLoadIndex+1 ||
		entry.TagLoadIndex != entry.PresentLoadIndex+2 ||
		entry.HeldBranchIndex != entry.PresentLoadIndex+5 ||
		entry.OwnerLoadIndex != entry.PresentLoadIndex+6 ||
		entry.OwnerStoreIndex != entry.PresentLoadIndex+7 ||
		entry.PresentLoadIndex < 0 || entry.OwnerStoreIndex >= len(fn.Instrs) ||
		!guardedConsumeViewIRAtV3(fn, entry.PresentLoadIndex, ir.IRLoadLocal,
			row.RootBase+row.RootSlots-1) ||
		fn.Instrs[entry.PresentBranchIndex].Kind != ir.IRJmpIfZero ||
		fn.Instrs[entry.PresentBranchIndex].Label != entry.NoneLabel ||
		!guardedConsumeViewIRAtV3(fn, entry.TagLoadIndex, ir.IRLoadLocal, row.RootBase) ||
		fn.Instrs[entry.PresentLoadIndex+3].Kind != ir.IRConstI32 ||
		fn.Instrs[entry.PresentLoadIndex+3].Imm != ordinal ||
		fn.Instrs[entry.PresentLoadIndex+4].Kind != ir.IRCmpEqI32 ||
		fn.Instrs[entry.HeldBranchIndex].Kind != ir.IRJmpIfZero ||
		fn.Instrs[entry.HeldBranchIndex].Label != entry.OtherLabel ||
		!guardedConsumeViewIRAtV3(fn, entry.OwnerLoadIndex, ir.IRLoadLocal,
			row.IslandCapabilityLocal) ||
		!guardedConsumeViewIRAtV3(fn, entry.OwnerStoreIndex, ir.IRStoreLocal,
			row.PatternOwnerLocal) ||
		frontend.FormatPos(fn.Instrs[entry.PresentLoadIndex].Pos) !=
			source.PatternAlias.OptionalSource {
		return fmt.Errorf("entry guard or checked owner copy changed")
	}
	other, otherOK := graph.labels[entry.OtherLabel]
	none, noneOK := graph.labels[entry.NoneLabel]
	if !otherOK || !noneOK || other <= entry.OwnerStoreIndex || none <= other ||
		!graph.reachable[entry.PresentLoadIndex] ||
		!graph.dominates(entry.PresentLoadIndex, entry.OwnerStoreIndex) ||
		!graph.dominates(entry.TagLoadIndex, entry.OwnerStoreIndex) ||
		!graph.dominates(entry.OwnerStoreIndex, other-1) {
		return fmt.Errorf("entry arm branches changed")
	}
	protected := map[int]bool{}
	allowedLoads, allowedStores := map[int]bool{}, map[int]bool{}
	for local := row.RootBase; local < row.RootBase+row.RootSlots; local++ {
		protected[local] = true
	}
	protected[row.PatternOwnerLocal] = true
	allowedLoads[entry.PresentLoadIndex], allowedLoads[entry.TagLoadIndex] = true, true
	allowedLoads[entry.OwnerLoadIndex], allowedStores[entry.OwnerStoreIndex] = true, true
	viewByPair := map[[2]int]int{}
	makeSites := make(map[int]bool)
	for index, view := range row.Views {
		if view.MakeIndex < entry.OwnerStoreIndex+1 || view.MakeIndex+4 >= other ||
			view.ViewBase < fn.ParamSlots || view.ViewBase+1 >= fn.LocalSlots ||
			view.TokenLocal < fn.ParamSlots || view.TokenLocal >= fn.LocalSlots ||
			view.TokenLocal == view.ViewBase || view.TokenLocal == view.ViewBase+1 ||
			protected[view.ViewBase] || protected[view.ViewBase+1] ||
			protected[view.TokenLocal] || makeSites[view.MakeIndex] ||
			view.LengthStoreIndex != view.MakeIndex+1 ||
			view.PointerStoreIndex != view.MakeIndex+2 ||
			view.TokenStoreIndex != view.MakeIndex+4 ||
			fn.Instrs[view.MakeIndex].Kind != ir.IRIslandMakeSliceU8 ||
			fn.Instrs[view.MakeIndex].Name != view.AllocationID ||
			frontend.FormatPos(fn.Instrs[view.MakeIndex].Pos) != view.Source ||
			!guardedConsumeViewIRAtV3(fn, view.MakeIndex-2, ir.IRLoadLocal,
				row.PatternOwnerLocal) ||
			fn.Instrs[view.MakeIndex-1].Kind != ir.IRConstI32 ||
			fn.Instrs[view.MakeIndex-1].Imm < 1 ||
			!guardedConsumeViewIRAtV3(fn, view.LengthStoreIndex, ir.IRStoreLocal,
				view.ViewBase+1) ||
			!guardedConsumeViewIRAtV3(fn, view.PointerStoreIndex, ir.IRStoreLocal,
				view.ViewBase) ||
			!guardedConsumeViewIRAtV3(fn, view.MakeIndex+3, ir.IRLoadLocal,
				row.IslandCapabilityLocal) ||
			!guardedConsumeViewIRAtV3(fn, view.TokenStoreIndex, ir.IRStoreLocal,
				view.TokenLocal) ||
			view.ScalarKinds != [3]ir.IRScalarKindV1{
				fn.LocalScalarKinds[view.ViewBase], fn.LocalScalarKinds[view.ViewBase+1],
				fn.LocalScalarKinds[view.TokenLocal]} ||
			!graph.dominates(entry.OwnerStoreIndex, view.MakeIndex) {
			return fmt.Errorf("view %d lost exact make/result definition", index)
		}
		makeSites[view.MakeIndex] = true
		viewByPair[[2]int{view.ViewBase, view.ViewBase + 1}] = index
		protected[view.ViewBase], protected[view.ViewBase+1] = true, true
		protected[view.TokenLocal] = true
		allowedLoads[view.MakeIndex-2], allowedLoads[view.MakeIndex+3] = true, true
		allowedStores[view.LengthStoreIndex], allowedStores[view.PointerStoreIndex] = true, true
		allowedStores[view.TokenStoreIndex] = true
		initial := -1
		for site := 1; site < entry.PresentLoadIndex; site++ {
			if fn.Instrs[site].Kind == ir.IRStoreLocal &&
				fn.Instrs[site].Local == view.TokenLocal &&
				fn.Instrs[site-1].Kind == ir.IRConstI32 &&
				fn.Instrs[site-1].Imm == 0 {
				if initial >= 0 {
					return fmt.Errorf("view token initialized twice")
				}
				initial = site
			}
		}
		if initial < 0 {
			return fmt.Errorf("view token lacks zero birth")
		}
		allowedStores[initial] = true
	}
	if row.HasHeapLeaf {
		protected[row.HeapTokenLocal] = true
		if row.HeapPointerLocal+1 != row.HeapLengthLocal ||
			row.HeapTokenLocal < 0 || row.HeapTokenLocal >= fn.LocalSlots {
			return fmt.Errorf("heap sibling slots changed")
		}
	}
	returnSites, dropSites, freeSites := map[int]bool{}, map[int]bool{}, map[int]bool{}
	activeReturns, inactiveReturns := 0, 0
	for index, terminal := range row.Terminals {
		if row.HasHeapLeaf && (len(terminal.CleanupBindings) != 2 ||
			terminal.CleanupBindings[0] != heapBindingID ||
			terminal.CleanupBindings[1] != source.IslandBindingID) ||
			!row.HasHeapLeaf && (len(terminal.CleanupBindings) != 1 ||
				terminal.CleanupBindings[0] != source.IslandBindingID) {
			return fmt.Errorf("terminal %d changed checked owner order", index)
		}
		if terminal.ReturnIndex < 0 || terminal.ReturnIndex >= len(fn.Instrs) ||
			returnSites[terminal.ReturnIndex] || !graph.reachable[terminal.ReturnIndex] ||
			fn.Instrs[terminal.ReturnIndex].Kind != ir.IRReturn ||
			frontend.FormatPos(fn.Instrs[terminal.ReturnIndex].Pos) != terminal.Source ||
			terminal.IslandDropIndex+3 != terminal.ReturnIndex ||
			terminal.IslandFreeIndex != terminal.IslandDropIndex+1 ||
			terminal.IslandDropIndex < 7+6*len(row.Views) ||
			len(terminal.ViewClearStores) != len(row.Views) ||
			len(terminal.LiveViewSets) != 1 {
			return fmt.Errorf("terminal %d lost exact return or cleanup", index)
		}
		returnSites[terminal.ReturnIndex] = true
		islandDrop := terminal.IslandDropIndex
		islandGuard := islandDrop - 7 - 6*len(row.Views)
		islandSkip := islandDrop + 2
		statusStart := islandGuard
		if row.HasHeapLeaf {
			statusStart = terminal.HeapDropIndex - 7
		}
		status := int32(0)
		if terminal.Kind == plir.OpThrow {
			status = 1
		}
		if fn.ReturnSlots != 3 || statusStart < 2 ||
			fn.Instrs[statusStart-1].Kind != ir.IRConstI32 ||
			fn.Instrs[statusStart-1].Imm != status ||
			fn.Instrs[statusStart-2].Kind != ir.IRConstI32 {
			return fmt.Errorf("terminal %d changed normal/error status", index)
		}
		throwCase := source.Terminals[index].ThrowCase
		if terminal.Kind == plir.OpThrow {
			if throwCase == nil || throwCase.Type == "" || throwCase.Case == "" ||
				throwCase.Ordinal < 0 || fn.Instrs[statusStart-2].Imm != throwCase.Ordinal {
				return fmt.Errorf("terminal %d changed checked throw case ordinal", index)
			}
		} else if throwCase != nil || fn.Instrs[statusStart-2].Imm != 0 {
			return fmt.Errorf("terminal %d changed empty error ordinal", index)
		}
		if dropSites[islandDrop] || freeSites[terminal.IslandFreeIndex] ||
			!guardedConsumeViewGuardAtV3(fn, graph, islandGuard,
				row.RootBase+row.RootSlots-1, row.RootBase, ordinal, islandSkip) ||
			!guardedConsumeViewIRAtV3(fn, islandDrop-1, ir.IRLoadLocal,
				row.IslandCapabilityLocal) ||
			fn.Instrs[islandDrop].Kind != ir.IRDropOwned ||
			fn.Instrs[islandDrop].ReleasePlan.BindingID != source.IslandBindingID ||
			fn.Instrs[islandDrop].ReleasePlan.DescriptorID !=
				source.PatternAlias.IslandDescriptorID ||
			fn.Instrs[islandDrop].OwnershipDomain != ir.IROwnershipDomainIsland ||
			fn.Instrs[islandDrop].ReleaseKind != ir.IRReleaseKindIslandMappingV1 ||
			fn.Instrs[islandDrop].HasOwnerToken ||
			fn.Instrs[islandDrop].ReleasePlan.ActionSource !=
				string(terminal.Kind)+"@"+terminal.Source ||
			fn.Instrs[terminal.IslandFreeIndex].Kind != ir.IRIslandFree ||
			fn.Instrs[terminal.IslandFreeIndex].OwnershipDomain != ir.IROwnershipDomainIsland ||
			fn.Instrs[terminal.IslandFreeIndex].ReleaseKind != ir.IRReleaseKindIslandMappingV1 ||
			fn.Instrs[terminal.IslandFreeIndex].ReleasePlan !=
				fn.Instrs[islandDrop].ReleasePlan ||
			!graph.dominates(islandGuard, terminal.ReturnIndex) {
			return fmt.Errorf("terminal %d lost guarded Island Drop/Free", index)
		}
		dropSites[islandDrop], freeSites[terminal.IslandFreeIndex] = true, true
		allowedLoads[islandGuard], allowedLoads[islandGuard+2] = true, true
		allowedLoads[islandDrop-1] = true
		for viewIndex, view := range row.Views {
			stores := terminal.ViewClearStores[viewIndex]
			start := islandGuard + 6 + 6*viewIndex
			if stores != [3]int{start + 1, start + 3, start + 5} {
				return fmt.Errorf("terminal %d changed view clear order", index)
			}
			locals := [3]int{view.TokenLocal, view.ViewBase, view.ViewBase + 1}
			for part, site := range stores {
				if site <= 0 || site >= len(fn.Instrs) ||
					fn.Instrs[site-1].Kind != ir.IRConstI32 ||
					fn.Instrs[site-1].Imm != 0 ||
					!guardedConsumeViewIRAtV3(fn, site, ir.IRStoreLocal,
						locals[part]) {
					return fmt.Errorf("terminal %d lost matching view invalidation", index)
				}
				allowedStores[site] = true
			}
		}
		if row.HasHeapLeaf {
			heapDrop := terminal.HeapDropIndex
			heapGuard := heapDrop - 7
			if heapDrop < 7 || terminal.HeapReleaseIndex != heapDrop+1 ||
				heapDrop+3 != islandGuard || dropSites[heapDrop] ||
				freeSites[terminal.HeapReleaseIndex] ||
				!guardedConsumeViewGuardAtV3(fn, graph, heapGuard,
					row.RootBase+row.RootSlots-1, row.RootBase, ordinal, heapDrop+2) ||
				!guardedConsumeViewIRAtV3(fn, heapDrop-1, ir.IRLoadLocal,
					row.HeapPointerLocal) ||
				fn.Instrs[heapDrop].Kind != ir.IRDropOwned ||
				fn.Instrs[heapDrop].ReleasePlan.BindingID != heapBindingID ||
				fn.Instrs[heapDrop].OwnershipDomain != ir.IROwnershipDomainHeap ||
				fn.Instrs[heapDrop].ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				!fn.Instrs[heapDrop].HasOwnerToken ||
				fn.Instrs[heapDrop].OwnerTokenLocal != row.HeapTokenLocal ||
				fn.Instrs[heapDrop].RequiresMemDomain != row.RequiresMemDomain ||
				fn.Instrs[heapDrop].MemoryDomainLocal != row.MemoryDomainLocal ||
				fn.Instrs[heapDrop].AllocatorAuthorityLocal != row.AllocatorAuthorityLocal ||
				fn.Instrs[heapDrop].ReleasePlan.ActionSource !=
					string(terminal.Kind)+"@"+terminal.Source ||
				fn.Instrs[terminal.HeapReleaseIndex].Kind != ir.IRReleaseAllocation ||
				!fn.Instrs[terminal.HeapReleaseIndex].HasOwnerToken ||
				fn.Instrs[terminal.HeapReleaseIndex].OwnerTokenLocal != row.HeapTokenLocal ||
				fn.Instrs[terminal.HeapReleaseIndex].RequiresMemDomain != row.RequiresMemDomain ||
				fn.Instrs[terminal.HeapReleaseIndex].MemoryDomainLocal != row.MemoryDomainLocal ||
				fn.Instrs[terminal.HeapReleaseIndex].AllocatorAuthorityLocal != row.AllocatorAuthorityLocal ||
				fn.Instrs[terminal.HeapReleaseIndex].ReleasePlan !=
					fn.Instrs[heapDrop].ReleasePlan ||
				!graph.dominates(heapGuard, terminal.ReturnIndex) {
				return fmt.Errorf("terminal %d lost guarded heap release", index)
			}
			dropSites[heapDrop], freeSites[terminal.HeapReleaseIndex] = true, true
			allowedLoads[heapGuard], allowedLoads[heapGuard+2] = true, true
			allowedLoads[heapDrop-1] = true
		}
		live := terminal.LiveViewSets[0]
		if len(live) == len(row.Views) {
			activeReturns++
			if terminal.ReturnIndex >= other ||
				!graph.dominates(entry.OwnerStoreIndex, terminal.ReturnIndex) {
				return fmt.Errorf("active exit reached inactive arm")
			}
			for _, view := range row.Views {
				if !slices.Contains(live, view.Name) ||
					!graph.dominates(view.MakeIndex, terminal.ReturnIndex) {
					return fmt.Errorf("active exit lacks checked view birth")
				}
			}
		} else if len(live) == 0 {
			inactiveReturns++
			if terminal.ReturnIndex < other {
				return fmt.Errorf("inactive exit entered held arm")
			}
			for _, view := range row.Views {
				if graph.path(view.MakeIndex, terminal.ReturnIndex, -1) {
					return fmt.Errorf("live view reaches inactive return")
				}
			}
		} else {
			return fmt.Errorf("branch-local view state needs a separate physical proof")
		}
	}
	if activeReturns == 0 || inactiveReturns != 2 {
		return fmt.Errorf("active or inactive terminal inventory changed")
	}
	for index, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRConstI32, ir.IRLoadLocal, ir.IRStoreLocal,
			ir.IRCmpEqI32, ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero,
			ir.IRReturn, ir.IRIslandMakeSliceU8, ir.IRIndexStoreU8,
			ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked,
			ir.IRDropOwned, ir.IRIslandFree, ir.IRReleaseAllocation:
		default:
			return fmt.Errorf("unproved operation in guarded view function")
		}
		if instr.Kind == ir.IRLocalAddr && protected[instr.Local] {
			return fmt.Errorf("protected local address escaped")
		}
		if instr.Kind == ir.IRCall {
			return fmt.Errorf("unproved call in guarded view body")
		}
		if instr.Kind == ir.IRStoreLocal && protected[instr.Local] && !allowedStores[index] {
			return fmt.Errorf("protected owner, guard, or view slot changed")
		}
		if instr.Kind == ir.IRIslandMakeSliceU8 && !makeSites[index] {
			return fmt.Errorf("unmatched view make")
		}
		if instr.Kind == ir.IRDropOwned && !dropSites[index] ||
			(instr.Kind == ir.IRIslandFree || instr.Kind == ir.IRReleaseAllocation) &&
				!freeSites[index] ||
			instr.Kind == ir.IRReturn && !returnSites[index] {
			return fmt.Errorf("unmatched release or terminal")
		}
		if instr.Kind != ir.IRIndexStoreU8 && instr.Kind != ir.IRIndexLoadU8 &&
			instr.Kind != ir.IRIndexLoadU8Unchecked {
			continue
		}
		span := 4
		if instr.Kind != ir.IRIndexStoreU8 {
			span = 3
		}
		if index < span || !graph.reachable[index] ||
			fn.Instrs[index-span].Kind != ir.IRLoadLocal ||
			fn.Instrs[index-span+1].Kind != ir.IRLoadLocal ||
			fn.Instrs[index-span+2].Kind != ir.IRConstI32 ||
			fn.Instrs[index-span+2].Imm != 0 {
			return fmt.Errorf("unproved view index access")
		}
		pair := [2]int{fn.Instrs[index-span].Local, fn.Instrs[index-span+1].Local}
		viewIndex, found := viewByPair[pair]
		if !found || !graph.dominates(row.Views[viewIndex].MakeIndex, index) {
			return fmt.Errorf("view index access lost matching birth")
		}
		if instr.Kind == ir.IRIndexStoreU8 &&
			(fn.Instrs[index-1].Kind != ir.IRConstI32 ||
				fn.Instrs[index-1].Imm < 0 || fn.Instrs[index-1].Imm > 255) {
			return fmt.Errorf("view write lost checked byte value")
		}
		if instr.Kind == ir.IRIndexLoadU8Unchecked && instr.ProofID == "" {
			return fmt.Errorf("unchecked view read lost bounds proof")
		}
		allowedLoads[index-span], allowedLoads[index-span+1] = true, true
		for _, terminal := range row.Terminals {
			for _, stores := range terminal.ViewClearStores {
				for _, clear := range stores {
					if graph.path(clear, index, -1) {
						return fmt.Errorf("view used after terminal invalidation")
					}
				}
			}
		}
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLoadLocal && protected[instr.Local] && !allowedLoads[index] {
			return fmt.Errorf("unmatched protected view load at %d from local %d", index, instr.Local)
		}
	}
	return nil
}

func boolIntGuardedViewV3(value bool) int {
	if value {
		return 1
	}
	return 0
}
