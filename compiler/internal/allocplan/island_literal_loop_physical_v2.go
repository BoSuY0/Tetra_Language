package allocplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/internal/strictjson"
)

// LiteralIslandLoopPhysicalV2 carries only coordinates. Checked source,
// release actions and every actual instruction must independently match.
type LiteralIslandLoopPhysicalV2 struct {
	RootBase     int                              `json:"root_base"`
	InitialSize  int                              `json:"initial_size"`
	ScratchBases []int                            `json:"scratch_bases"`
	SizeLocals   []int                            `json:"size_locals"`
	HeaderLabel  int                              `json:"header_label"`
	AfterLabel   int                              `json:"after_label"`
	DropLabels   []int                            `json:"drop_labels"`
	ExitLabel    int                              `json:"exit_label"`
	EntryRef     ir.IRReleasePlanRefV1            `json:"entry_ref"`
	Sites        []LiteralIslandLoopReleaseSiteV2 `json:"sites"`
	ExitRef      ir.IRReleasePlanRefV1            `json:"exit_ref"`
}

type LiteralIslandLoopReleaseSiteV2 struct {
	Fresh    ir.IRReleasePlanRefV1 `json:"fresh"`
	Old      ir.IRReleasePlanRefV1 `json:"old"`
	Transfer ir.IRReleasePlanRefV1 `json:"transfer"`
	Target   ir.IRReleasePlanRefV1 `json:"target"`
}

func verifyLiteralIslandLoopPlanSourceV2(row plir.LoopCurrentOwnerPhiV1) error {
	f := row.LiteralV2
	bad := func() error {
		return fmt.Errorf("allocplan literal Island loop: incomplete exact checked source")
	}
	if f == nil || f.Limit <=
		0 || len(f.Transitions) < 1 || len(f.Transitions) > 2 || len(f.Sites) != len(f.Transitions) ||
		row.Transition != (plir.LoopCurrentOwnerPhiTransitionV1{}) ||
		row.LimitParam != "" || row.RootName == "" || row.IndexLocal == "" ||
		row.RootName == row.IndexLocal ||
		len(row.Incoming) != 2 || row.Incoming[0].Kind != "entry" || row.Incoming[1].Kind != "backedge" ||
		row.PreheaderBlock == "" || row.HeaderBlock ==
		"" || row.BodyBlock == "" || row.AfterBlock == "" || row.LatchBlock != row.BodyBlock ||
		row.Incoming[0].PredBlock != row.PreheaderBlock ||
		row.Incoming[1].PredBlock != row.LatchBlock || row.PreheaderBlock == row.LatchBlock ||
		row.CurrentBirthID != "loop_phi:"+
			row.WhileSource || row.CurrentBindingID != "binding:"+row.FunctionID+":"+row.CurrentBirthID ||
		row.CurrentBindingDigest == "" || row.DescriptorID == "" || row.InitialBytes <= 0 ||
		row.InitialSource !=
			frontend.FormatPos(f.Initial.Constructor) || row.InitialConstructorSource != row.InitialSource ||
		row.InitialProduceSource !=
			frontend.FormatPos(f.Initial.Producer) || row.RootValueID != "local:"+row.RootName ||
		row.ProducerContractDigest ==
			"" || row.ProducerLogicalCallABIDigest == "" || row.ExitReturnOpID == "" ||
		!strings.HasPrefix(row.ExitCleanupSource, "return@") {
		return bad()
	}
	leaf := row.RootName
	if row.RootType == "island" {
		if row.LeafPath != "" || row.EnumType != "" || row.HeldOrdinal != 0 || len(row.GuardIDs) != 0 {
			return bad()
		}
	} else {
		if row.EnumType == "" || row.RootType != row.
			EnumType+"?" || row.LeafPath != "value.held.0" || row.HeldOrdinal < 0 || row.HeldOrdinal > 1 {
			return bad()
		}
		leaf += "." + row.LeafPath
	}
	if row.LeafValueID != "local:"+leaf {
		return bad()
	}
	seen := map[string]bool{row.CurrentBindingID: true}
	for _, in := range row.Incoming {
		if in.BindingID == "" || seen[in.BindingID] || in.BirthID == "" || in.
			BindingDigest == "" || in.TransferOpID == "" || in.ProduceOpID == "" || in.ActionSource == "" {
			return bad()
		}
		seen[in.BindingID] = true
	}
	seen = map[string]bool{}
	for i, tr := range f.Transitions {
		site := f.Sites[i]
		if tr.AssignSource != frontend.
			FormatPos(site.Assignment) || tr.ConstructorSource != frontend.FormatPos(site.Constructor) ||
			tr.ProduceSource != frontend.FormatPos(
				site.Producer) || tr.FreshBytes <= 0 || tr.FreshProduceOpID == "" || tr.OldDropOpID == "" ||
			tr.TransferProduceOpID == "" ||
			tr.FreshBindingID == "" || tr.TargetBindingID == "" || tr.FreshBindingID == tr.TargetBindingID ||
			seen[tr.FreshBindingID] || seen[tr.TargetBindingID] ||
			tr.FreshBindingID == row.CurrentBindingID || tr.TargetBindingID == row.CurrentBindingID ||
			row.RootType ==
				"island" && tr.RootRebindOpID != "" || row.RootType != "island" && tr.RootRebindOpID == "" {
			return bad()
		}
		seen[tr.FreshBindingID], seen[tr.TargetBindingID] = true, true
	}
	last := f.Transitions[len(f.Transitions)-1]
	if row.Incoming[1].
		BindingID != last.TargetBindingID || row.Incoming[1].ProduceOpID != last.TransferProduceOpID {
		return bad()
	}
	return nil
}

func cloneLiteralIslandLoopPhysicalV2(
	in *LiteralIslandLoopPhysicalV2) *LiteralIslandLoopPhysicalV2 {
	if in == nil {
		return nil
	}
	out := *in
	out.ScratchBases = slices.Clone(in.ScratchBases)
	out.SizeLocals = slices.Clone(in.SizeLocals)
	out.DropLabels = slices.Clone(in.DropLabels)
	out.Sites = slices.Clone(in.Sites)
	return &out
}

func literalIslandLoopLegacyFieldsEmptyV2(row LoopCurrentOwnerPhysicalV1) bool {
	return row.
		Root == (LoopCurrentOwnerSlotTripleV1{}) && row.Scratch == (LoopCurrentOwnerSlotTripleV1{}) &&
		row.
			Entry == (LoopCurrentOwnerEntryPhysicalV1{}) && row.Loop == (LoopCurrentOwnerLoopPhysicalV1{}) &&
		row.Exit == (LoopCurrentOwnerExitPhysicalV1{}) && row.LimitLocal == -1
}

func finalizeLiteralIslandLoopPhysicalV2(
	in LoopCurrentOwnerPhysicalV1) (LoopCurrentOwnerPhysicalV1, error) {
	out := CloneLoopCurrentOwnerPhysicalV1(in)
	p := out.LiteralV2
	if p == nil || out.Schema != LoopCurrentOwnerPhysicalSchemaV1 ||
		out.SourcePlanDigest == "" || out.ReleaseABI != releasecontract.ReleaseABIV1 ||
		out.Function == "" || out.WhileSource ==
		"" || out.PreOptIRFuncDigest == "" || len(out.PreOptIRFuncWire) == 0 || out.IndexLocal < 0 ||
		!literalIslandLoopLegacyFieldsEmptyV2(
			out) || p.RootBase < 2 || p.InitialSize < 2 || len(p.Sites) < 1 || len(p.Sites) > 2 ||
		len(p.ScratchBases) !=
			len(p.Sites) || len(p.SizeLocals) != len(p.Sites) || len(p.DropLabels) != len(p.Sites) {
		return LoopCurrentOwnerPhysicalV1{},
			fmt.Errorf("literal Island loop physical: incomplete exact row")
	}
	var fn ir.IRFunc
	if err := strictjson.Decode(
		out.PreOptIRFuncWire, &fn, strictjson.DefaultLimits(),
	); err != nil || fn.Name != out.Function {
		return LoopCurrentOwnerPhysicalV1{},
			fmt.Errorf("literal Island loop physical: invalid function wire")
	}
	wire, err := json.Marshal(fn)
	digest, digestErr := LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil ||
		digestErr != nil || !bytes.Equal(wire, out.PreOptIRFuncWire) || digest != out.PreOptIRFuncDigest {
		return LoopCurrentOwnerPhysicalV1{},
			fmt.Errorf("literal Island loop physical: noncanonical or changed function")
	}
	out.Digest = ""
	wire, err = json.Marshal(out)
	if err != nil {
		return LoopCurrentOwnerPhysicalV1{}, err
	}
	sum := sha256.Sum256(wire)
	out.Digest = "loop-current-owner-physical:sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

// LiteralIslandLoopInstructionsV2 reconstructs the closed physical grammar
// from the checked positions and authenticated release references. It does
// not inspect or copy fields from the actual instruction stream.
func LiteralIslandLoopInstructionsV2(
	source plir.LoopCurrentOwnerPhiV1, row LoopCurrentOwnerPhysicalV1) ([]ir.IRInstr, error) {
	p, f := row.LiteralV2, source.LiteralV2
	if p == nil || f ==
		nil || f.Limit <= 0 || len(p.Sites) != len(f.Transitions) || len(f.Sites) != len(f.Transitions) ||
		len(p.ScratchBases) !=
			len(p.Sites) || len(p.SizeLocals) != len(p.Sites) || len(p.DropLabels) != len(p.Sites) ||
		len(p.Sites) < 1 || len(p.Sites) > 2 {
		return nil, fmt.Errorf("literal Island loop physical: incomplete source grammar")
	}
	w := 1
	if source.RootType != "island" {
		w = 3
	}
	if p.RootBase !=
		2 || row.IndexLocal != 2+w || p.InitialSize != 3+w || !literalIslandLoopLegacyFieldsEmptyV2(row) {
		return nil, fmt.Errorf("literal Island loop physical: root or counter coordinate differs")
	}
	labels := map[int]bool{}
	controlLabels := []int{p.HeaderLabel, p.AfterLabel}
	if w == 3 {
		controlLabels = append(controlLabels, p.DropLabels...)
	}
	for _, label := range controlLabels {
		if label < 0 || labels[label] {
			return nil, fmt.Errorf("literal Island loop physical: missing or aliased control label")
		}
		labels[label] = true
	}
	if w == 3 {
		if p.ExitLabel < 0 || labels[p.ExitLabel] {
			return nil, fmt.Errorf("literal Island loop physical: exit guard label differs")
		}
	}
	if w == 1 && p.ExitLabel != -1 {
		return nil, fmt.Errorf("literal Island loop physical: bare root has a foreign exit guard")
	}
	var out []ir.IRInstr
	plain := func(kind ir.IRInstrKind, local int, imm int32, label int, pos frontend.Position) {
		out = append(out, ir.IRInstr{Kind: kind, Local: local, Imm: imm, Label: label, Pos: pos})
	}
	producer := func(ref ir.IRReleasePlanRefV1, pos frontend.Position) {
		out = append(out, ir.IRInstr{Kind: ir.IRIslandNew, ReleasePlan: ref,
			RequiresMemDomain: true, MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1, Pos: pos})
	}
	drop := func(ref ir.IRReleasePlanRefV1, pos frontend.Position) {
		for _, kind := range []ir.IRInstrKind{ir.IRDropOwned, ir.IRIslandFree} {
			out = append(out, ir.IRInstr{Kind: kind, LayoutID: "layout:island:v1", OwnershipDomain: ir.
				IROwnershipDomainIsland,
				ReleaseKind: ir.IRReleaseKindIslandMappingV1, ReleasePlan: ref, Pos: pos})
		}
	}
	birth := func(
		site plir.LiteralIslandLoopBirthSiteV2, size int32, temp, base int, ref ir.IRReleasePlanRefV1) {
		if w == 3 {
			plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, site.Constructor)
		}
		plain(ir.IRConstI32, 0, size, 0, site.Size)
		plain(ir.IRStoreLocal, temp, 0, 0, site.Size)
		plain(ir.IRLoadLocal, temp, 0, 0, site.Producer)
		producer(ref, site.Producer)
		if w == 3 {
			plain(ir.IRConstI32, 0, 1, 0, site.Constructor)
		}
		for slot := w - 1; slot >= 0; slot-- {
			plain(ir.IRStoreLocal, base+slot, 0, 0, site.Assignment)
		}
	}
	capOffset := 0
	if w == 3 {
		capOffset = 1
	}
	guard := func(label int, pos frontend.Position) {
		if w == 3 {
			plain(ir.IRLoadLocal, p.RootBase+2, 0, 0, pos)
			plain(ir.IRJmpIfZero, 0, 0, label, pos)
			plain(ir.IRLoadLocal, p.RootBase, 0, 0, pos)
			plain(ir.IRConstI32, 0, source.HeldOrdinal, 0, pos)
			plain(ir.IRCmpEqI32, 0, 0, 0, pos)
			plain(ir.IRJmpIfZero, 0, 0, label, pos)
		}
	}
	birth(f.Initial, source.InitialBytes, p.InitialSize, p.RootBase, p.EntryRef)
	plain(ir.IRConstI32, 0, 0, 0, f.IndexZero)
	plain(ir.IRStoreLocal, row.IndexLocal, 0, 0, f.IndexInitial)
	whilePos, err := literalIslandLoopPositionV2(source.WhileSource)
	if err != nil {
		return nil, err
	}
	plain(ir.IRLabel, 0, 0, p.HeaderLabel, whilePos)
	plain(ir.IRLoadLocal, row.IndexLocal, 0, 0, f.ConditionIndex)
	plain(ir.IRConstI32, 0, f.Limit, 0, f.ConditionLimit)
	plain(ir.IRCmpLtI32, 0, 0, 0, f.Condition)
	plain(ir.IRJmpIfZero, 0, 0, p.AfterLabel, whilePos)
	for i, tr := range f.Transitions {
		base := p.InitialSize + 1 + i*(w+1)
		if p.ScratchBases[i] != base || p.SizeLocals[i] != base+w {
			return nil, fmt.Errorf("literal Island loop physical: staging or size coordinate differs")
		}
		if w == 1 && p.DropLabels[i] != -1 {
			return nil, fmt.Errorf("literal Island loop physical: bare root has a foreign release guard")
		}
		birth(f.Sites[i], tr.FreshBytes, p.SizeLocals[i], base, p.Sites[i].Fresh)
		pos := f.Sites[i].Assignment
		guard(p.DropLabels[i], pos)
		plain(ir.IRLoadLocal, p.RootBase+capOffset, 0, 0, pos)
		drop(p.Sites[i].Old, pos)
		if w == 3 {
			plain(ir.IRLabel, 0, 0, p.DropLabels[i], pos)
		}
		out = append(out, ir.IRInstr{Kind: ir.
			IRLoadLocal, Local: base + capOffset, ReleaseTransferPlan: p.Sites[i].Transfer, Pos: pos},
			ir.IRInstr{Kind: ir.
				IRStoreLocal, Local: p.RootBase + capOffset, ReleaseProducePlan: p.Sites[i].Target, Pos: pos})
		if w == 3 {
			for _, slot := range []int{0, 2} {
				plain(ir.IRLoadLocal, base+slot, 0, 0, pos)
				plain(ir.IRStoreLocal, p.RootBase+slot, 0, 0, pos)
			}
		}
		zeros := []int{0}
		if w == 3 {
			zeros = []int{1, 0, 2}
		}
		for _, slot := range zeros {
			plain(ir.IRConstI32, 0, 0, 0, pos)
			plain(ir.IRStoreLocal, base+slot, 0, 0, pos)
		}
	}
	plain(ir.IRLoadLocal, row.IndexLocal, 0, 0, f.IncrementIndex)
	plain(ir.IRConstI32, 0, 1, 0, f.IncrementOne)
	plain(ir.IRAddI32, 0, 0, 0, f.IncrementExpr)
	plain(ir.IRStoreLocal, row.IndexLocal, 0, 0, f.Increment)
	plain(ir.IRJmp, 0, 0, p.HeaderLabel, whilePos)
	plain(ir.IRLabel, 0, 0, p.AfterLabel, whilePos)
	exitPos,
		err := literalIslandLoopPositionV2(strings.TrimPrefix(source.ExitCleanupSource, "return@"))
	if err != nil {
		return nil, err
	}
	plain(ir.IRConstI32, 0, 0, 0, f.ExitValue)
	guard(p.ExitLabel, exitPos)
	plain(ir.IRLoadLocal, p.RootBase+capOffset, 0, 0, exitPos)
	drop(p.ExitRef, exitPos)
	if w == 3 {
		plain(ir.IRLabel, 0, 0, p.ExitLabel, exitPos)
	}
	plain(ir.IRReturn, 0, 0, 0, exitPos)
	return out, nil
}

func literalIslandLoopPositionV2(source string) (frontend.Position, error) {
	last := strings.LastIndexByte(source, ':')
	if last < 0 {
		return frontend.Position{}, fmt.Errorf("literal Island loop physical: invalid source position")
	}
	previous := strings.LastIndexByte(source[:last], ':')
	if previous < 0 {
		return frontend.Position{}, fmt.Errorf("literal Island loop physical: invalid source position")
	}
	var line, col int
	if _, err := fmt.Sscanf(
		source[previous+1:], "%d:%d", &line, &col); err != nil || line <= 0 || col <= 0 || previous == 0 {
		return frontend.Position{}, fmt.Errorf("literal Island loop physical: invalid source coordinates")
	}
	pos := frontend.Position{File: source[:previous], Line: line, Col: col}
	if frontend.FormatPos(pos) != source {
		return frontend.
			Position{}, fmt.Errorf("literal Island loop physical: noncanonical source position")
	}
	return pos, nil
}

func verifyLiteralIslandLoopPhysicalFunctionV2(plan *Plan,
	checked LoopCurrentOwnerPhiPlanV1, row LoopCurrentOwnerPhysicalV1, fn ir.IRFunc) error {
	bad := func(
		reason string) error {
		return fmt.Errorf("literal Island loop physical: %s: %s", fn.Name, reason)
	}
	source, p := checked.Source, row.LiteralV2
	if err := verifyLiteralIslandLoopPlanSourceV2(source); err != nil {
		return err
	}
	if p ==
		nil || source.LiteralV2 == nil || !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 ||
		fn.ExportName != "" || !fn.RequiresContractDigest ||
		fn.ContractDigest == "" || !fn.RequiresMemDomain || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest == "" || fn.LogicalCallABIDigest ==
		"" || fn.ParamSlots != 2 || fn.ReturnSlots != 1 || len(fn.OwnedParams) != 0 ||
		fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 || fn.SourceValueBaseLocal != 2 ||
		fn.Policy != (ir.IRPolicy{BudgetLocal: -1, ConsentLocal: -1, FailLabel: -1}) ||
		!slices.Equal(fn.ParamScalarKinds, []ir.IRScalarKindV1{ir.IRScalarI64V1, ir.IRScalarI64V1}) ||
		!slices.Equal(fn.ReturnScalarKinds, []ir.IRScalarKindV1{
			ir.IRScalarI32V1}) || len(fn.LocalScalarKinds) != fn.LocalSlots || fn.LocalSlots < 2 {
		return bad("unsupported explicit Memory-bound ABI")
	}
	w := 1
	if source.RootType != "island" {
		w = 3
	}
	if len(p.Sites) < 1 || len(p.Sites) > 2 || fn.LocalSlots != 4+w+len(p.Sites)*(w+1) {
		return bad("local slot census differs")
	}
	wantKinds := make([]ir.IRScalarKindV1, fn.LocalSlots)
	for i := range wantKinds {
		wantKinds[i] = ir.IRScalarI32V1
	}
	wantKinds[0], wantKinds[1] = ir.IRScalarI64V1, ir.IRScalarI64V1
	if !slices.Equal(fn.LocalScalarKinds, wantKinds) {
		return bad("physical scalar kinds differ")
	}
	var planned *FunctionPlan
	for i := range plan.Functions {
		if plan.Functions[i].Name == row.Function {
			if planned != nil {
				return bad("duplicate function plan")
			}
			planned = &plan.Functions[i]
		}
	}
	if planned == nil || len(planned.Releases) != 4+
		4*len(p.Sites) || len(planned.ReleaseBindings) != 2+2*len(p.Sites) || len(source.Incoming) != 2 {
		return bad("release action or binding census differs")
	}
	refs, err := LiteralIslandLoopReleaseReferencesV2(*planned, source)
	if err != nil {
		return err
	}
	if p.EntryRef !=
		refs.EntryRef || p.ExitRef != refs.ExitRef || !reflect.DeepEqual(p.Sites, refs.Sites) {
		return bad("release reference differs from exact source plan")
	}
	want, err := LiteralIslandLoopInstructionsV2(source, row)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(fn.Instrs, want) {
		for i := 0; i < len(fn.Instrs) && i < len(want); i++ {
			if !reflect.DeepEqual(fn.Instrs[i], want[i]) {
				return bad(fmt.Sprintf("instruction %d differs from checked grammar", i))
			}
		}
		return bad("complete instruction census differs")
	}
	return nil
}

// LiteralIslandLoopReleaseReferencesV2 joins every executable and logical
// predecessor action to its binding. An unlisted action or token refuses.
func LiteralIslandLoopReleaseReferencesV2(
	planned FunctionPlan, source plir.LoopCurrentOwnerPhiV1) (LiteralIslandLoopPhysicalV2, error) {
	out := LiteralIslandLoopPhysicalV2{}
	bad := func(reason string) (LiteralIslandLoopPhysicalV2, error) {
		return out, fmt.Errorf("literal Island loop physical: %s", reason)
	}
	if source.LiteralV2 == nil || len(source.Incoming) !=
		2 || len(source.LiteralV2.Transitions) < 1 || len(source.LiteralV2.Transitions) > 2 ||
		len(planned.Releases) != 4+4*len(source.LiteralV2.Transitions) {
		return bad("release source is incomplete")
	}
	request :=
		func(action, at, binding string, role plir.ReleaseUseRole) (ir.IRReleasePlanRefV1, error) {
			return loopCurrentOwnerPlannedRefV1(planned, action, at, binding, role)
		}
	var err error
	out.EntryRef, err = request(source.Incoming[0].
		ProduceOpID, source.InitialProduceSource, source.Incoming[0].BindingID, plir.ReleaseUseProduce)
	if err != nil {
		return out, err
	}
	if _, err = request(source.Incoming[0].TransferOpID, source.
		Incoming[0].ActionSource, source.Incoming[0].BindingID, plir.ReleaseUseTransfer); err != nil {
		return out, err
	}
	old := source.CurrentBindingID
	for _, tr := range source.LiteralV2.Transitions {
		var site LiteralIslandLoopReleaseSiteV2
		site.Fresh,
			err = request(tr.FreshProduceOpID, tr.ProduceSource, tr.FreshBindingID, plir.ReleaseUseProduce)
		if err != nil {
			return out, err
		}
		site.Old, err = request(tr.OldDropOpID, tr.AssignSource, old, plir.ReleaseUseDrop)
		if err != nil {
			return out, err
		}
		site.Transfer, err =
			request(tr.TransferProduceOpID, tr.AssignSource, tr.FreshBindingID, plir.ReleaseUseTransfer)
		if err != nil {
			return out, err
		}
		site.Target, err =
			request(tr.TransferProduceOpID, tr.AssignSource, tr.TargetBindingID, plir.ReleaseUseProduce)
		if err != nil {
			return out, err
		}
		out.Sites = append(out.Sites, site)
		old = tr.TargetBindingID
	}
	if old != source.Incoming[1].BindingID {
		return bad("backedge binding is not the last replacement")
	}
	if _, err = request(source.Incoming[1].
		TransferOpID, source.Incoming[1].ActionSource, old, plir.ReleaseUseTransfer); err != nil {
		return out, err
	}
	out.ExitRef,
		err = loopCurrentOwnerExitRefV1(planned, source.ExitCleanupSource, source.CurrentBindingID)
	if err != nil {
		return out, err
	}
	for _, release := range planned.Releases {
		if release.DescriptorID !=
			source.DescriptorID || release.DescriptorAction.Kind != releasecontract.ReleaseActionIsland ||
			!slices.Equal(release.GuardIDs, source.GuardIDs) ||
			len(release.Tokens) != 0 || len(release.DropFlags) != 0 || !release.EarlyReleaseSafe {
			return bad("release descriptor, guard or token differs")
		}
	}
	return out, nil
}
