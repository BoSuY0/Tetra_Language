package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildAsyncFrameNativeContractFromP1V3 is the only P1 adapter. It consumes
// the concrete PLIR certificate after replaying its self-digest and projects
// one suspension into the smaller runtime contract. It does not replace P1's
// checked-source and PLIR replay validation, and it selects no route.
func BuildAsyncFrameNativeContractFromP1V3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
	suspensionIndex int,
) (runtimeabi.AsyncFrameNativeContractV3, error) {
	if certificate.Schema != plir.AsyncNativeLifecycleSchemaV3 ||
		strings.TrimSpace(certificate.FunctionID) == "" ||
		strings.TrimSpace(certificate.SourceCertificateDigest) == "" ||
		strings.TrimSpace(certificate.PLIRFunctionDigest) == "" ||
		!asyncFrameNativeP1CallABICompleteV3(
			certificate.CallerCallABI,
			certificate.FunctionID,
		) {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 certificate identity is invalid",
		)
	}
	wantDigest, certificateSum, err := asyncFrameNativeP1DigestV3(certificate)
	if err != nil {
		return runtimeabi.AsyncFrameNativeContractV3{}, err
	}
	if certificate.Digest != wantDigest {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 certificate digest mismatch",
		)
	}
	if suspensionIndex < 0 || suspensionIndex >= len(certificate.Suspensions) {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 suspension index %d is invalid",
			suspensionIndex,
		)
	}
	suspension := certificate.Suspensions[suspensionIndex]
	if suspension.OperationID == "" || suspension.SourceAwaitNodeID == "" ||
		suspension.Source == "" || suspension.AwaitedFunctionID == "" ||
		!asyncFrameNativeP1CallABICompleteV3(
			suspension.AwaitedCallABI,
			suspension.AwaitedFunctionID,
		) || suspension.FrameLayoutDigest == "" ||
		suspension.ResumeEdgeID == "" || suspension.CancelEdgeID == "" ||
		suspension.DestroyEdgeID == "" ||
		certificate.CallerCallABI.LogicalDigest == "" ||
		!asyncFrameNativeP1FrameFactsCompleteV3(certificate, suspension) {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 suspension identity is incomplete",
		)
	}
	if len(suspension.TerminalClaimants) != 1 {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 terminal claimant is not unique",
		)
	}
	claimant := suspension.TerminalClaimants[0]
	if claimant.ClaimID == "" ||
		claimant.Protocol != "one_authenticated_native_claim_v3" ||
		claimant.WinnerCardinality != 1 || !claimant.ExcludesFrameReaders ||
		!claimant.ReleasesFrameLast || !asyncFrameNativeOutcomesCompleteV3(
		claimant.CoveredOutcomes,
	) {
		return runtimeabi.AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: P1 terminal claim facts are incomplete",
		)
	}
	continuation, err := json.Marshal(struct {
		Operation       string   `json:"operation"`
		AwaitedFunction string   `json:"awaited_function"`
		AwaitedLogical  string   `json:"awaited_logical"`
		AwaitedPhysical string   `json:"awaited_physical"`
		Claim           string   `json:"claim"`
		Resume          string   `json:"resume"`
		Cancel          string   `json:"cancel"`
		Destroy         string   `json:"destroy"`
		Outcomes        []string `json:"outcomes"`
	}{
		Operation:       suspension.OperationID,
		AwaitedFunction: suspension.AwaitedFunctionID,
		AwaitedLogical:  suspension.AwaitedCallABI.LogicalDigest,
		AwaitedPhysical: suspension.AwaitedCallABI.Physical.PhysicalDigest,
		Claim:           claimant.ClaimID,
		Resume:          suspension.ResumeEdgeID,
		Cancel:          suspension.CancelEdgeID,
		Destroy:         suspension.DestroyEdgeID,
		Outcomes:        claimant.CoveredOutcomes,
	})
	if err != nil {
		return runtimeabi.AsyncFrameNativeContractV3{}, err
	}
	cleanupDigest, err := asyncFrameNativeP1CleanupDigestV3(certificate, suspension)
	if err != nil {
		return runtimeabi.AsyncFrameNativeContractV3{}, err
	}
	return runtimeabi.BuildAsyncFrameNativeContractV3(
		runtimeabi.AsyncFrameNativeProofV3{
			Schema:                     runtimeabi.AsyncFrameNativeProofSchemaV3,
			FunctionID:                 certificate.FunctionID,
			LifecycleCertificateDigest: certificateSum,
			FrameLayoutDigest: asyncFrameNativeP1FactDigestV3(
				"frame-layout",
				suspension.FrameLayoutDigest,
			),
			CleanupDigest: cleanupDigest,
			LogicalCallABIDigest: asyncFrameNativeP1FactDigestV3(
				"logical-call-abi",
				certificate.CallerCallABI.LogicalDigest,
			),
			PhysicalCallABIDigest: asyncFrameNativeP1FactDigestV3(
				"physical-call-abi",
				certificate.CallerCallABI.Physical.PhysicalDigest,
			),
			ContinuationDigest:   sha256.Sum256(continuation),
			EntryCount:           uint32(len(suspension.LiveOwnedFrameFacts)),
			TerminalClaimants:    uint32(claimant.WinnerCardinality),
			ExcludesFrameReaders: claimant.ExcludesFrameReaders,
			ReleasesFrameLast:    claimant.ReleasesFrameLast,
		},
	)
}

func asyncFrameNativeP1CleanupDigestV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
	suspension plir.AsyncNativeSuspensionProofV3,
) ([32]byte, error) {
	if strings.TrimSpace(suspension.CleanupDigest) != "" {
		return asyncFrameNativeP1FactDigestV3("cleanup", suspension.CleanupDigest), nil
	}
	// P1 can carry exact cleanup facts without a separate cleanup digest. Close
	// those facts here instead of projecting an empty identity.
	raw, err := json.Marshal(struct {
		Schema               string                                 `json:"schema"`
		FunctionID           string                                 `json:"function_id"`
		OperationID          string                                 `json:"operation_id"`
		ConditionalLifecycle []plir.AsyncConditionalLifecycleFactV3 `json:"conditional_lifecycle"`
		ReleaseDescriptors   []releasecontract.ReleaseDescriptorV1  `json:"release_descriptors"`
		BindingStates        []plir.AsyncSuspensionBindingStateV3   `json:"binding_states"`
		LiveFrameFacts       []plir.AsyncLiveOwnedFrameFactV3       `json:"live_frame_facts"`
	}{
		Schema:               "tetra.async-frame-native.p1-cleanup.v3",
		FunctionID:           certificate.FunctionID,
		OperationID:          suspension.OperationID,
		ConditionalLifecycle: certificate.ConditionalLifecycle,
		ReleaseDescriptors:   certificate.ReleaseDescriptors,
		BindingStates:        suspension.BindingStates,
		LiveFrameFacts:       suspension.LiveOwnedFrameFacts,
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf(
			"async frame native v3: encode P1 cleanup facts: %w",
			err,
		)
	}
	return sha256.Sum256(raw), nil
}

func asyncFrameNativeP1FrameFactsCompleteV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
	suspension plir.AsyncNativeSuspensionProofV3,
) bool {
	descriptors := make(map[string]bool, len(certificate.ReleaseDescriptors))
	for _, descriptor := range certificate.ReleaseDescriptors {
		if releasecontract.ValidateReleaseDescriptorV1(descriptor) != nil ||
			descriptors[descriptor.ID] {
			return false
		}
		descriptors[descriptor.ID] = true
	}
	states := make(map[string]plir.AsyncSuspensionBindingStateV3, len(suspension.BindingStates))
	for _, state := range suspension.BindingStates {
		if strings.TrimSpace(state.BindingID) == "" || states[state.BindingID].BindingID != "" ||
			strings.TrimSpace(state.BindingDigest) == "" ||
			strings.TrimSpace(state.DescriptorID) == "" ||
			!asyncFrameNativeP1StatesCompleteV3(state.PossibleBefore) ||
			!asyncFrameNativeP1StatesCompleteV3(state.PossibleAfterCommit) {
			return false
		}
		states[state.BindingID] = state
	}
	seen := make(map[string]bool, len(suspension.LiveOwnedFrameFacts))
	for _, fact := range suspension.LiveOwnedFrameFacts {
		state, ok := states[fact.BindingID]
		if !ok || seen[fact.BindingID] || strings.TrimSpace(fact.BindingID) == "" ||
			strings.TrimSpace(fact.BindingDigest) == "" || strings.TrimSpace(fact.ValueID) == "" ||
			strings.TrimSpace(fact.DescriptorID) == "" || !descriptors[fact.DescriptorID] ||
			!asyncFrameNativeP1FrameRoleV3(fact.Role) ||
			!asyncFrameNativeP1StatesCompleteV3(fact.PossibleBefore) ||
			!asyncFrameNativeP1StatesCompleteV3(fact.PossibleAfter) ||
			state.BindingDigest != fact.BindingDigest ||
			state.DescriptorID != fact.DescriptorID ||
			!asyncFrameNativeP1RolesMatchV3(state.SuspendRole, fact.Role) ||
			!asyncFrameNativeP1StringsEqualV3(state.PossibleBefore, fact.PossibleBefore) ||
			!asyncFrameNativeP1StringsEqualV3(state.PossibleAfterCommit, fact.PossibleAfter) ||
			!asyncFrameNativeP1StringsEqualV3(state.GuardIDs, fact.GuardIDs) {
			return false
		}
		seen[fact.BindingID] = true
	}
	return true
}

func asyncFrameNativeP1RolesMatchV3(stateRole, frameRole string) bool {
	return stateRole == frameRole ||
		(stateRole == "inactive" && frameRole == plir.AsyncFrameBindingCaptureV1)
}

func asyncFrameNativeP1FrameRoleV3(role string) bool {
	switch role {
	case plir.AsyncFrameBindingCaptureV1,
		plir.AsyncFrameBindingAdoptV1,
		plir.AsyncFrameBindingTransferV1:
		return true
	default:
		return false
	}
}

func asyncFrameNativeP1StatesCompleteV3(states []string) bool {
	if len(states) == 0 {
		return false
	}
	seen := make(map[string]bool, len(states))
	for _, state := range states {
		if seen[state] || (state != "unborn" && state != "live" && state != "released") {
			return false
		}
		seen[state] = true
	}
	return true
}

func asyncFrameNativeP1StringsEqualV3(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func asyncFrameNativeP1CallABICompleteV3(
	fact plir.AsyncNativeCallABIFactV3,
	functionID string,
) bool {
	physical := fact.Physical
	if callabi.ValidateLinuxX64CallABIV3(physical) != nil {
		return false
	}
	return fact.FunctionID == functionID &&
		strings.TrimSpace(fact.FunctionContract) != "" &&
		fact.MemoryCallABIContract == callabi.MemoryCallABIContractDigestV3 &&
		strings.TrimSpace(fact.LogicalDigest) != "" &&
		physical.Schema == callabi.LinuxX64CallABISchemaV3 &&
		physical.MemoryCallABIContract == fact.MemoryCallABIContract &&
		physical.LogicalFunctionContractDigest == fact.FunctionContract &&
		physical.LogicalDigest == fact.LogicalDigest &&
		physical.RequiresMemDomain == fact.RequiresMemoryDomain &&
		strings.TrimSpace(physical.PhysicalDigest) != "" &&
		strings.TrimSpace(physical.Digest) != ""
}

func asyncFrameNativeP1DigestV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
) (string, [32]byte, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", [32]byte{}, fmt.Errorf(
			"async frame native v3: encode P1 certificate: %w",
			err,
		)
	}
	sum := sha256.Sum256(raw)
	return "async-lifecycle:sha256:" + hex.EncodeToString(sum[:]), sum, nil
}

func asyncFrameNativeP1FactDigestV3(kind, value string) [32]byte {
	return sha256.Sum256([]byte("tetra.async-frame-native.p1-fact.v3\x00" +
		kind + "\x00" + value))
}

func asyncFrameNativeOutcomesCompleteV3(outcomes []string) bool {
	if len(outcomes) != 5 {
		return false
	}
	want := map[string]bool{
		"resume": true, "completion": true, "failure": true,
		"cancellation": true, "destroy": true,
	}
	for _, outcome := range outcomes {
		if !want[outcome] {
			return false
		}
		delete(want, outcome)
	}
	return len(want) == 0
}

func BuildAsyncFrameNativeObjectV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
) (*tobj.Object, error) {
	if err := runtimeabi.ValidateAsyncFrameNativeContractV3(contract); err != nil {
		return nil, err
	}
	emitted, err := EmitAsyncFrameNativeV3(contract)
	if err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_async_frame_native_v3",
		CompilerVersion:    "tetra-async-frame-native-v3",
		RequirementProfile: &profile,
		Code:               emitted.Code,
		RData:              contract.CanonicalBytesV3(),
	}
	for _, symbol := range emitted.Symbols {
		object.Symbols = append(object.Symbols, asyncFrameNativeSymbolV3(contract, symbol))
	}
	for _, call := range emitted.Calls {
		object.Relocs = append(object.Relocs, tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   call.At,
			Name: call.Name,
		})
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("async frame native v3: %w", err)
	}
	return object, nil
}

func ValidateAsyncFrameNativeObjectV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
	candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("async frame native v3: object is absent")
	}
	want, err := BuildAsyncFrameNativeObjectV3(contract)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("async frame native v3: closed construction differs")
	}
	return nil
}

func asyncFrameNativeSymbolV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
	symbol AsyncFrameNativeSymbolV3,
) tobj.Symbol {
	digest := sha256.Sum256([]byte(fmt.Sprintf(
		"tetra.async-frame-native.symbol.v3\nname=%s\nparams=%d\nreturns=%d\ncontract=%x\n",
		symbol.Name,
		symbol.ParamSlots,
		symbol.ReturnSlots,
		contract.DigestV3(),
	)))
	return tobj.Symbol{
		Name:              symbol.Name,
		Section:           tobj.SymbolSectionCodeV1,
		Offset:            symbol.Offset,
		HasSignature:      true,
		ParamSlots:        symbol.ParamSlots,
		ReturnSlots:       symbol.ReturnSlots,
		HasContractDigest: true,
		ContractDigest:    digest,
	}
}

type AsyncFrameNativeSymbolV3 struct {
	Name        string
	Offset      uint32
	ParamSlots  int
	ReturnSlots int
}

type AsyncFrameNativeCallV3 struct {
	At   uint32
	Name string
}

type AsyncFrameNativeCodeV3 struct {
	Code    []byte
	Symbols []AsyncFrameNativeSymbolV3
	Calls   []AsyncFrameNativeCallV3
}

type asyncFrameNativeBranchV3 struct {
	at    int
	label string
}

type asyncFrameNativeEmitterV3 struct {
	e        *x64.Emitter
	contract runtimeabi.AsyncFrameNativeContractV3
	labels   map[string]int
	branches []asyncFrameNativeBranchV3
	calls    []AsyncFrameNativeCallV3
}

const (
	afnAX = 0
	afnCX = 1
	afnDX = 2
	afnBX = 3
	afnSP = 4
	afnBP = 5
	afnSI = 6
	afnDI = 7
	afnR8 = 8
	afnR9 = 9
)

const (
	afnR10 = 10
	afnR11 = 11
	afnR12 = 12
	afnR13 = 13
	afnR14 = 14
	afnR15 = 15
)

func EmitAsyncFrameNativeV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
) (AsyncFrameNativeCodeV3, error) {
	if err := runtimeabi.ValidateAsyncFrameNativeContractV3(contract); err != nil {
		return AsyncFrameNativeCodeV3{}, err
	}
	a := &asyncFrameNativeEmitterV3{
		e:        &x64.Emitter{},
		contract: contract,
		labels:   make(map[string]int),
	}
	result := AsyncFrameNativeCodeV3{}
	emit := func(name string, params, returns int, body func()) {
		result.Symbols = append(result.Symbols, AsyncFrameNativeSymbolV3{
			Name: name, Offset: uint32(len(a.e.Buf)),
			ParamSlots: params, ReturnSlots: returns,
		})
		body()
	}
	emit(
		runtimeabi.AsyncFrameNativeSuspendV3Symbol,
		runtimeabi.AsyncFrameNativeSuspendParamsV3,
		runtimeabi.AsyncFrameNativeSuspendReturnsV3,
		a.suspendV3,
	)
	emit(
		runtimeabi.AsyncFrameNativeResumeV3Symbol,
		runtimeabi.AsyncFrameNativeResumeParamsV3,
		runtimeabi.AsyncFrameNativeResumeReturnsV3,
		a.resumeV3,
	)
	emit(
		runtimeabi.AsyncFrameNativeFailV3Symbol,
		runtimeabi.AsyncFrameNativeTerminalParamsV3,
		runtimeabi.AsyncFrameNativeTerminalReturnsV3,
		func() {
			a.terminalV3(
				"fail",
				runtimeabi.AsyncFrameNativeOperationFailV3,
				runtimeabi.AsyncFrameNativeFailClaimedV3,
				runtimeabi.AsyncFrameNativeRunningV3,
				1,
			)
		},
	)
	emit(
		runtimeabi.AsyncFrameNativeCancelV3Symbol,
		runtimeabi.AsyncFrameNativeTerminalParamsV3,
		runtimeabi.AsyncFrameNativeTerminalReturnsV3,
		func() {
			a.terminalV3(
				"cancel",
				runtimeabi.AsyncFrameNativeOperationCancelV3,
				runtimeabi.AsyncFrameNativeCancelClaimedV3,
				runtimeabi.AsyncFrameNativeSuspendedV3,
				0,
			)
		},
	)
	emit(
		runtimeabi.AsyncFrameNativeDestroyV3Symbol,
		runtimeabi.AsyncFrameNativeTerminalParamsV3,
		runtimeabi.AsyncFrameNativeTerminalReturnsV3,
		func() {
			a.terminalV3(
				"destroy",
				runtimeabi.AsyncFrameNativeOperationDestroyV3,
				runtimeabi.AsyncFrameNativeDestroyClaimedV3,
				runtimeabi.AsyncFrameNativeRunningV3,
				1,
			)
		},
	)
	if err := a.patchV3(); err != nil {
		return AsyncFrameNativeCodeV3{}, err
	}
	result.Code = append([]byte(nil), a.e.Buf...)
	result.Calls = append([]AsyncFrameNativeCallV3(nil), a.calls...)
	return result, nil
}

func (a *asyncFrameNativeEmitterV3) u32V3(value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	a.e.Emit(raw[:]...)
}

func (a *asyncFrameNativeEmitterV3) immV3(reg int, value uint64) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, byte(0xb8|(reg&7)))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	a.e.Emit(raw[:]...)
}

func (a *asyncFrameNativeEmitterV3) memV3(
	op byte,
	reg int,
	base int,
	disp int32,
	wide bool,
) {
	rex := byte(0x40)
	if wide {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		a.e.Emit(rex)
	}
	a.e.Emit(op, byte(0x80|((reg&7)<<3)|(base&7)))
	if base&7 == 4 {
		a.e.Emit(0x24)
	}
	a.u32V3(uint32(disp))
}

func (a *asyncFrameNativeEmitterV3) loadV3(reg, base int, disp int32) {
	a.memV3(0x8b, reg, base, disp, true)
}

func (a *asyncFrameNativeEmitterV3) storeV3(base int, disp int32, reg int) {
	a.memV3(0x89, reg, base, disp, true)
}

func (a *asyncFrameNativeEmitterV3) rrV3(op byte, dst, src int) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 4
	}
	if dst >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, op, byte(0xc0|((src&7)<<3)|(dst&7)))
}

func (a *asyncFrameNativeEmitterV3) movV3(dst, src int) {
	a.rrV3(0x89, dst, src)
}

func (a *asyncFrameNativeEmitterV3) cmpV3(lhs, rhs int) {
	a.rrV3(0x39, lhs, rhs)
}

func (a *asyncFrameNativeEmitterV3) testV3(reg int) {
	a.rrV3(0x85, reg, reg)
}

func (a *asyncFrameNativeEmitterV3) addV3(dst, src int) {
	a.rrV3(0x01, dst, src)
}

func (a *asyncFrameNativeEmitterV3) testImmV3(reg int, value uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, 0xf7, byte(0xc0|(reg&7)))
	a.u32V3(value)
}

func (a *asyncFrameNativeEmitterV3) storeImmV3(base int, disp int32, value uint64) {
	a.immV3(afnAX, value)
	a.storeV3(base, disp, afnAX)
}

func (a *asyncFrameNativeEmitterV3) cmpMemImmV3(
	base int,
	disp int32,
	value uint64,
	refuse string,
) {
	a.loadV3(afnAX, base, disp)
	a.immV3(afnCX, value)
	a.cmpV3(afnAX, afnCX)
	a.branchV3("jne", refuse)
}

func (a *asyncFrameNativeEmitterV3) labelV3(name string) {
	if _, exists := a.labels[name]; exists {
		panic("duplicate async frame native label: " + name)
	}
	a.labels[name] = len(a.e.Buf)
}

func (a *asyncFrameNativeEmitterV3) branchV3(kind, label string) {
	var at int
	switch kind {
	case "jmp":
		at = a.e.JmpRel32()
	case "je":
		at = a.e.JzRel32()
	case "jne":
		at = a.e.JnzRel32()
	case "jb":
		at = a.e.JbRel32()
	case "jbe":
		a.e.Emit(0x0f, 0x86, 0, 0, 0, 0)
		at = len(a.e.Buf) - 4
	case "jae":
		at = a.e.JaeRel32()
	default:
		panic("unknown async frame native branch: " + kind)
	}
	a.branches = append(a.branches, asyncFrameNativeBranchV3{at: at, label: label})
}

func (a *asyncFrameNativeEmitterV3) patchV3() error {
	for _, branch := range a.branches {
		target, ok := a.labels[branch.label]
		if !ok {
			return fmt.Errorf("async frame native v3: label %q is absent", branch.label)
		}
		if err := x64.PatchRel32(a.e.Buf, branch.at, target); err != nil {
			return fmt.Errorf("async frame native v3: branch %q: %w", branch.label, err)
		}
	}
	return nil
}

func (a *asyncFrameNativeEmitterV3) callV3(name string) {
	at := a.e.CallRel32()
	a.calls = append(a.calls, AsyncFrameNativeCallV3{At: uint32(at), Name: name})
}

func (a *asyncFrameNativeEmitterV3) callAlignedV3(name string) {
	a.e.SubRspImm32(8)
	a.callV3(name)
	a.e.AddRspImm32(8)
}

func (a *asyncFrameNativeEmitterV3) prologueV3() {
	a.e.Emit(
		0x53,
		0x55,
		0x41, 0x54,
		0x41, 0x55,
		0x41, 0x56,
		0x41, 0x57,
	)
}

func (a *asyncFrameNativeEmitterV3) epilogueV3() {
	a.e.Emit(
		0x41, 0x5f,
		0x41, 0x5e,
		0x41, 0x5d,
		0x41, 0x5c,
		0x5d,
		0x5b,
		0xc3,
	)
}

func (a *asyncFrameNativeEmitterV3) statusV3(
	status runtimeabi.AsyncFrameNativeStatusV3,
) {
	a.e.MovEaxImm32(uint32(status))
}

func (a *asyncFrameNativeEmitterV3) casStateV3(expected, desired uint64) {
	a.immV3(afnAX, expected)
	a.immV3(afnCX, desired)
	a.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	a.u32V3(runtimeabi.AsyncFrameClaimStateReadersOffsetV3)
}

func (a *asyncFrameNativeEmitterV3) suspendV3() {
	const prefix = "suspend_"
	a.prologueV3()
	a.movV3(afnBX, afnDI)
	a.movV3(afnR12, afnSI)
	a.movV3(afnR13, afnDX)
	a.movV3(afnR14, afnCX)
	a.movV3(afnR15, afnR8)
	a.movV3(afnBP, afnR9)
	for _, reg := range []int{afnBX, afnR12, afnR13, afnR14, afnR15, afnBP} {
		a.testV3(reg)
		a.branchV3("je", prefix+"invalid")
	}
	a.testImmV3(afnBX, 7)
	a.branchV3("jne", prefix+"invalid")
	a.testImmV3(afnR12, 7)
	a.branchV3("jne", prefix+"invalid")
	a.immV3(afnAX, uint64(a.contract.AllocationBytesV3()))
	a.cmpV3(afnR14, afnAX)
	a.branchV3("jb", prefix+"invalid")
	for _, offset := range []int32{56, 64, 72, 80, 88} {
		a.loadV3(afnAX, afnSP, offset)
		a.testV3(afnAX)
		a.branchV3("je", prefix+"invalid")
	}
	a.loadV3(afnAX, afnSP, 64)
	a.testImmV3(afnAX, 7)
	a.branchV3("jne", prefix+"invalid")
	// Prove that both complete spans are representable and disjoint.
	a.movV3(afnAX, afnR12)
	a.addV3(afnAX, afnR14)
	a.branchV3("jb", prefix+"invalid")
	a.movV3(afnCX, afnBX)
	a.immV3(afnDX, runtimeabi.AsyncFrameNativeClaimBytesV3)
	a.addV3(afnCX, afnDX)
	a.branchV3("jb", prefix+"invalid")
	a.cmpV3(afnR12, afnCX)
	a.branchV3("jae", prefix+"disjoint")
	a.cmpV3(afnAX, afnBX)
	a.branchV3("jbe", prefix+"disjoint")
	a.branchV3("jmp", prefix+"invalid")
	a.labelV3(prefix + "disjoint")
	for offset := int32(0); offset < runtimeabi.AsyncFrameNativeHeaderBytesV3; offset += 8 {
		a.loadV3(afnAX, afnR12, offset)
		a.testV3(afnAX)
		a.branchV3("jne", prefix+"invalid")
	}
	for index := uint32(0); index < a.contract.ProofV3().EntryCount; index++ {
		offset, _ := runtimeabi.AsyncFrameNativeEntryOffsetV3(index)
		live := fmt.Sprintf("%sentry_%d_live", prefix, index)
		next := fmt.Sprintf("%sentry_%d", prefix, index)
		a.loadV3(afnAX, afnR12, int32(offset))
		a.testV3(afnAX)
		a.branchV3("jne", live)
		for _, field := range []uint32{
			runtimeabi.AsyncFrameEntryValueOffsetV3,
			runtimeabi.AsyncFrameEntryTokenOffsetV3,
			runtimeabi.AsyncFrameEntryDescriptorOffsetV3,
		} {
			a.loadV3(afnAX, afnR12, int32(offset+field))
			a.testV3(afnAX)
			a.branchV3("jne", prefix+"invalid")
		}
		a.branchV3("jmp", next)
		a.labelV3(live)
		a.loadV3(afnAX, afnR12, int32(offset))
		a.immV3(afnCX, 1)
		a.cmpV3(afnAX, afnCX)
		a.branchV3("jne", prefix+"invalid")
		for _, field := range []uint32{
			runtimeabi.AsyncFrameEntryValueOffsetV3,
			runtimeabi.AsyncFrameEntryTokenOffsetV3,
			runtimeabi.AsyncFrameEntryDescriptorOffsetV3,
		} {
			a.loadV3(afnAX, afnR12, int32(offset+field))
			a.testV3(afnAX)
			a.branchV3("je", prefix+"invalid")
		}
		a.labelV3(next)
	}
	a.resultCellZeroV3(afnR12, prefix+"invalid")
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeVirginV3,
		0,
	)
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendClaimedV3,
		0,
	)
	a.casStateV3(expected, claimed)
	a.branchV3("jne", prefix+"busy")
	for offset := int32(0); offset < runtimeabi.AsyncFrameNativeClaimBytesV3; offset += 8 {
		if offset == runtimeabi.AsyncFrameClaimStateReadersOffsetV3 {
			continue
		}
		a.loadV3(afnAX, afnBX, offset)
		a.testV3(afnAX)
		a.branchV3("jne", prefix+"corrupt")
	}
	a.querySuspendTaskPairV3()
	a.testV3(afnAX)
	a.branchV3("jne", prefix+"rollback")
	a.writeFrameHeaderV3()
	a.writeClaimV3()
	a.statusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "invalid")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidArgumentV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "busy")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "corrupt")
	a.poisonV3(runtimeabi.AsyncFrameNativeCorruptV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "rollback")
	a.movV3(afnR10, afnAX)
	a.casStateV3(claimed, expected)
	a.branchV3("jne", prefix+"rollback_failed")
	a.movV3(afnAX, afnR10)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "rollback_failed")
	a.poisonV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
	a.labelV3(prefix + "return")
	a.epilogueV3()
}

func (a *asyncFrameNativeEmitterV3) writeFrameHeaderV3() {
	proof := a.contract.ProofV3()
	a.storeImmV3(
		afnR12,
		runtimeabi.AsyncFrameHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(a.contract.FrameBytesV3()),
	)
	a.storeV3(afnR12, runtimeabi.AsyncFrameGenerationOffsetV3, afnR15)
	a.storeV3(afnR12, runtimeabi.AsyncFrameOwnerHandleOffsetV3, afnBP)
	a.loadV3(afnAX, afnSP, 56)
	a.storeV3(afnR12, runtimeabi.AsyncFrameOwnerGenerationOffsetV3, afnAX)
	a.loadV3(afnAX, afnSP, 64)
	a.storeV3(afnR12, runtimeabi.AsyncFrameTaskRowOffsetV3, afnAX)
	a.loadV3(afnAX, afnSP, 72)
	a.storeV3(afnR12, runtimeabi.AsyncFrameMappingGenerationOffsetV3, afnAX)
	for _, digest := range []struct {
		offset int32
		value  [32]byte
	}{
		{runtimeabi.AsyncFrameLifecycleDigestOffsetV3, proof.LifecycleCertificateDigest},
		{runtimeabi.AsyncFrameLayoutDigestOffsetV3, proof.FrameLayoutDigest},
		{runtimeabi.AsyncFrameCleanupDigestOffsetV3, proof.CleanupDigest},
		{runtimeabi.AsyncFrameLogicalABIDigestOffsetV3, proof.LogicalCallABIDigest},
		{runtimeabi.AsyncFramePhysicalABIDigestOffsetV3, proof.PhysicalCallABIDigest},
		{runtimeabi.AsyncFrameContinuationOffsetV3, proof.ContinuationDigest},
	} {
		for word := 0; word < 4; word++ {
			a.storeImmV3(
				afnR12,
				digest.offset+int32(word*8),
				binary.LittleEndian.Uint64(digest.value[word*8:(word+1)*8]),
			)
		}
	}
	a.storeImmV3(
		afnR12,
		runtimeabi.AsyncFrameEntryCountOffsetV3,
		uint64(proof.EntryCount),
	)
	a.storeImmV3(afnR12, runtimeabi.AsyncFrameReservedOffsetV3, 0)
}

func (a *asyncFrameNativeEmitterV3) writeClaimV3() {
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(runtimeabi.AsyncFrameNativeClaimBytesV3),
	)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimGenerationOffsetV3, afnR15)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimFramePointerOffsetV3, afnR12)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3, afnR13)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimUsableBytesOffsetV3, afnR14)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimOwnerHandleOffsetV3, afnBP)
	a.loadV3(afnAX, afnSP, 56)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimOwnerGenerationOffsetV3, afnAX)
	a.loadV3(afnAX, afnSP, 64)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimTaskRowOffsetV3, afnAX)
	a.loadV3(afnAX, afnSP, 72)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimMappingGenerationOffsetV3, afnAX)
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, 0)
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimReservedOffsetV3, 0)
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeSuspendedV3,
			0,
		),
	)
}

func (a *asyncFrameNativeEmitterV3) resumeV3() {
	const prefix = "resume_"
	a.prologueV3()
	// The fifth input is the child's committed Int. It is held in rbp until
	// this claimant owns the frame and the Task-owner query succeeded.
	a.movV3(afnBP, afnR8)
	a.captureClaimArgsV3(prefix + "invalid")
	a.validateClaimIdentityV3(prefix+"invalid", prefix+"stale")
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendedV3,
		0,
	)
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeResumeClaimedV3,
		1,
	)
	a.casStateV3(expected, claimed)
	a.branchV3("jne", prefix+"busy")
	a.loadV3(afnR15, afnBX, runtimeabi.AsyncFrameClaimFramePointerOffsetV3)
	a.validateFrameV3(prefix + "corrupt")
	a.queryTaskPairV3()
	a.testV3(afnAX)
	a.branchV3("jne", prefix+"rollback")
	// A refused resume never reads the result cell. Only the claimant whose
	// Task-owner query succeeded inspects and commits it.
	a.resultCellZeroV3(afnR15, prefix+"corrupt")
	cell := int32(a.contract.ResultCellOffsetV3())
	a.storeV3(afnR15, cell+runtimeabi.AsyncFrameResultValueOffsetV3, afnBP)
	a.storeImmV3(
		afnR15,
		cell+runtimeabi.AsyncFrameResultCommitOffsetV3,
		runtimeabi.AsyncFrameResultCommittedV3,
	)
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeRunningV3,
			1,
		),
	)
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, 0)
	a.movV3(afnDX, afnR13)
	a.movV3(afnR8, afnR14)
	a.loadV3(afnR9, afnR15, cell+runtimeabi.AsyncFrameResultValueOffsetV3)
	a.statusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "rollback")
	a.movV3(afnR12, afnAX)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, afnR12)
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimStateReadersOffsetV3, expected)
	a.movV3(afnAX, afnR12)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "corrupt")
	a.poisonV3(runtimeabi.AsyncFrameNativeCorruptV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "busy")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "stale")
	a.statusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "invalid")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidArgumentV3)
	a.labelV3(prefix + "return")
	a.testV3(afnAX)
	a.branchV3("je", prefix+"return_pair")
	a.e.Emit(0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	a.labelV3(prefix + "return_pair")
	a.epilogueV3()
}

func (a *asyncFrameNativeEmitterV3) terminalV3(
	prefix string,
	operation runtimeabi.AsyncFrameNativeOperationV3,
	claimedState runtimeabi.AsyncFrameNativeStateV3,
	expectedState runtimeabi.AsyncFrameNativeStateV3,
	expectedReaders uint32,
) {
	prefix += "_"
	a.prologueV3()
	a.captureClaimArgsV3(prefix + "invalid")
	a.validateClaimIdentityV3(prefix+"invalid", prefix+"stale")
	expected := runtimeabi.PackAsyncFrameNativeStateV3(expectedState, expectedReaders)
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(claimedState, 0)
	a.casStateV3(expected, claimed)
	a.branchV3("jne", prefix+"busy")
	a.loadV3(afnR15, afnBX, runtimeabi.AsyncFrameClaimFramePointerOffsetV3)
	a.validateFrameV3(prefix + "corrupt")
	a.queryTaskPairV3()
	a.testV3(afnAX)
	a.branchV3("jne", prefix+"rollback")
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeFinalizingV3,
			0,
		),
	)
	for index := int(a.contract.ProofV3().EntryCount) - 1; index >= 0; index-- {
		offset, _ := runtimeabi.AsyncFrameNativeEntryOffsetV3(uint32(index))
		next := fmt.Sprintf("%sentry_%d", prefix, index)
		a.loadV3(afnAX, afnR15, int32(offset))
		a.testV3(afnAX)
		a.branchV3("je", next)
		a.immV3(afnCX, 1)
		a.cmpV3(afnAX, afnCX)
		a.branchV3("jne", prefix+"corrupt")
		a.movV3(afnDI, afnR15)
		a.immV3(afnSI, uint64(index))
		a.immV3(afnDX, uint64(operation))
		a.movV3(afnCX, afnR13)
		a.movV3(afnR8, afnR14)
		a.callAlignedV3(runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol)
		a.testV3(afnAX)
		a.branchV3("jne", prefix+"cleanup_failed")
		a.loadV3(afnAX, afnR15, int32(offset))
		a.testV3(afnAX)
		a.branchV3("jne", prefix+"corrupt")
		a.labelV3(next)
	}
	a.loadV3(afnR12, afnBX, runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3)
	a.loadV3(afnBP, afnBX, runtimeabi.AsyncFrameClaimUsableBytesOffsetV3)
	a.movV3(afnDI, afnR15)
	a.movV3(afnSI, afnR12)
	a.movV3(afnDX, afnR13)
	a.movV3(afnCX, afnR14)
	a.callAlignedV3(runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	a.testV3(afnAX)
	a.branchV3("jne", prefix+"drop_begin_failed")
	a.movV3(afnDI, afnR15)
	a.movV3(afnCX, afnBP)
	a.e.Emit(0x31, 0xc0, 0xfc, 0xf3, 0xaa)
	a.movV3(afnDI, afnR15)
	a.movV3(afnSI, afnR12)
	a.movV3(afnDX, afnR13)
	a.movV3(afnCX, afnR14)
	a.callAlignedV3(runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	// The frame is inaccessible after drop_finish. The retained claim cell
	// records the result and never authorizes a second release.
	a.testV3(afnAX)
	a.branchV3("jne", prefix+"drop_finish_failed")
	for _, offset := range []int32{
		runtimeabi.AsyncFrameClaimFramePointerOffsetV3,
		runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3,
		runtimeabi.AsyncFrameClaimUsableBytesOffsetV3,
		runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
	} {
		a.storeImmV3(afnBX, offset, 0)
	}
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeReleasedV3,
			0,
		),
	)
	a.statusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "rollback")
	a.movV3(afnR12, afnAX)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, afnR12)
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimStateReadersOffsetV3, expected)
	a.movV3(afnAX, afnR12)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "cleanup_failed")
	a.movV3(afnR12, afnAX)
	a.storeV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, afnR12)
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativePoisonedV3,
			0,
		),
	)
	a.movV3(afnAX, afnR12)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "drop_begin_failed")
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
		uint64(runtimeabi.AsyncFrameNativeRollbackFailedV3),
	)
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativePoisonedV3,
			0,
		),
	)
	a.statusV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "drop_finish_failed")
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
		uint64(runtimeabi.AsyncFrameNativeRollbackFailedV3),
	)
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativePoisonedV3,
			0,
		),
	)
	// A successful drop_begin consumed the allocation owner. The Memory ABI
	// permits no recoverable return if drop_finish then fails.
	a.e.MovEdiImm32(70)
	a.e.MovEaxImm32(231)
	a.e.Syscall()
	a.e.Emit(0x0f, 0x0b)
	a.labelV3(prefix + "corrupt")
	a.poisonV3(runtimeabi.AsyncFrameNativeCorruptV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "busy")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "stale")
	a.statusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
	a.branchV3("jmp", prefix+"return")
	a.labelV3(prefix + "invalid")
	a.statusV3(runtimeabi.AsyncFrameNativeInvalidArgumentV3)
	a.labelV3(prefix + "return")
	a.epilogueV3()
}

func (a *asyncFrameNativeEmitterV3) captureClaimArgsV3(invalid string) {
	a.movV3(afnBX, afnDI)
	a.movV3(afnR12, afnSI)
	a.movV3(afnR13, afnDX)
	a.movV3(afnR14, afnCX)
	for _, reg := range []int{afnBX, afnR12, afnR13, afnR14} {
		a.testV3(reg)
		a.branchV3("je", invalid)
	}
	a.testImmV3(afnBX, 7)
	a.branchV3("jne", invalid)
}

func (a *asyncFrameNativeEmitterV3) validateClaimIdentityV3(invalid, stale string) {
	a.cmpMemImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(runtimeabi.AsyncFrameNativeClaimBytesV3),
		invalid,
	)
	a.loadV3(afnAX, afnBX, runtimeabi.AsyncFrameClaimGenerationOffsetV3)
	a.cmpV3(afnAX, afnR12)
	a.branchV3("jne", stale)
	a.loadV3(afnAX, afnBX, runtimeabi.AsyncFrameClaimReservedOffsetV3)
	a.testV3(afnAX)
	a.branchV3("jne", invalid)
}

func (a *asyncFrameNativeEmitterV3) validateFrameV3(corrupt string) {
	a.testV3(afnR15)
	a.branchV3("je", corrupt)
	a.testImmV3(afnR15, 7)
	a.branchV3("jne", corrupt)
	a.cmpMemImmV3(
		afnR15,
		runtimeabi.AsyncFrameHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(a.contract.FrameBytesV3()),
		corrupt,
	)
	for _, pair := range []struct {
		frame int32
		claim int32
	}{
		{runtimeabi.AsyncFrameGenerationOffsetV3, runtimeabi.AsyncFrameClaimGenerationOffsetV3},
		{runtimeabi.AsyncFrameOwnerHandleOffsetV3, runtimeabi.AsyncFrameClaimOwnerHandleOffsetV3},
		{
			runtimeabi.AsyncFrameOwnerGenerationOffsetV3,
			runtimeabi.AsyncFrameClaimOwnerGenerationOffsetV3,
		},
		{runtimeabi.AsyncFrameTaskRowOffsetV3, runtimeabi.AsyncFrameClaimTaskRowOffsetV3},
		{
			runtimeabi.AsyncFrameMappingGenerationOffsetV3,
			runtimeabi.AsyncFrameClaimMappingGenerationOffsetV3,
		},
	} {
		a.loadV3(afnAX, afnR15, pair.frame)
		a.loadV3(afnCX, afnBX, pair.claim)
		a.cmpV3(afnAX, afnCX)
		a.branchV3("jne", corrupt)
	}
	proof := a.contract.ProofV3()
	for _, digest := range []struct {
		offset int32
		value  [32]byte
	}{
		{runtimeabi.AsyncFrameLifecycleDigestOffsetV3, proof.LifecycleCertificateDigest},
		{runtimeabi.AsyncFrameLayoutDigestOffsetV3, proof.FrameLayoutDigest},
		{runtimeabi.AsyncFrameCleanupDigestOffsetV3, proof.CleanupDigest},
		{runtimeabi.AsyncFrameLogicalABIDigestOffsetV3, proof.LogicalCallABIDigest},
		{runtimeabi.AsyncFramePhysicalABIDigestOffsetV3, proof.PhysicalCallABIDigest},
		{runtimeabi.AsyncFrameContinuationOffsetV3, proof.ContinuationDigest},
	} {
		for word := 0; word < 4; word++ {
			a.cmpMemImmV3(
				afnR15,
				digest.offset+int32(word*8),
				binary.LittleEndian.Uint64(digest.value[word*8:(word+1)*8]),
				corrupt,
			)
		}
	}
	a.cmpMemImmV3(
		afnR15,
		runtimeabi.AsyncFrameEntryCountOffsetV3,
		uint64(proof.EntryCount),
		corrupt,
	)
	a.cmpMemImmV3(afnR15, runtimeabi.AsyncFrameReservedOffsetV3, 0, corrupt)
}

// resultCellZeroV3 refuses a result cell that already holds a value or a
// commit word. Only the resume claimant writes the cell.
func (a *asyncFrameNativeEmitterV3) resultCellZeroV3(frame int, refuse string) {
	cell := int32(a.contract.ResultCellOffsetV3())
	for _, offset := range []int32{
		runtimeabi.AsyncFrameResultValueOffsetV3,
		runtimeabi.AsyncFrameResultCommitOffsetV3,
	} {
		a.loadV3(afnAX, frame, cell+offset)
		a.testV3(afnAX)
		a.branchV3("jne", refuse)
	}
}

func (a *asyncFrameNativeEmitterV3) queryTaskPairV3() {
	a.movV3(afnDI, afnR13)
	a.movV3(afnSI, afnR14)
	a.immV3(afnDX, uint64(runtimeabi.MemoryDomainOwnerTaskV2))
	a.loadV3(afnCX, afnBX, runtimeabi.AsyncFrameClaimOwnerHandleOffsetV3)
	a.loadV3(afnR8, afnBX, runtimeabi.AsyncFrameClaimOwnerGenerationOffsetV3)
	a.loadV3(afnR9, afnBX, runtimeabi.AsyncFrameClaimTaskRowOffsetV3)
	a.e.SubRspImm32(24)
	a.loadV3(afnAX, afnBX, runtimeabi.AsyncFrameClaimMappingGenerationOffsetV3)
	a.storeV3(afnSP, 0, afnAX)
	a.callV3(runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol)
	a.e.AddRspImm32(24)
}

func (a *asyncFrameNativeEmitterV3) querySuspendTaskPairV3() {
	a.loadV3(afnDI, afnSP, 80)
	a.loadV3(afnSI, afnSP, 88)
	a.immV3(afnDX, uint64(runtimeabi.MemoryDomainOwnerTaskV2))
	a.movV3(afnCX, afnBP)
	a.loadV3(afnR8, afnSP, 56)
	a.loadV3(afnR9, afnSP, 64)
	a.loadV3(afnR10, afnSP, 72)
	a.e.SubRspImm32(24)
	a.storeV3(afnSP, 0, afnR10)
	a.callV3(runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol)
	a.e.AddRspImm32(24)
}

func (a *asyncFrameNativeEmitterV3) poisonV3(
	status runtimeabi.AsyncFrameNativeStatusV3,
) {
	a.storeImmV3(afnBX, runtimeabi.AsyncFrameClaimLastStatusOffsetV3, uint64(status))
	a.storeImmV3(
		afnBX,
		runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativePoisonedV3,
			0,
		),
	)
	a.statusV3(status)
}
