package lower

import (
	"encoding/hex"
	"strings"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

// IR verifier invariants:
//   - program main metadata names an existing function and function names are unique;
//   - function slot metadata is non-negative and parameters fit inside locals;
//   - branch labels are non-negative and every branch target names a label in
//     the same function;
//   - all control-flow paths entering an instruction agree on stack height;
//   - each instruction has enough input stack slots and leaves a non-negative stack;
//   - local loads/stores reference slots inside IRFunc.LocalSlots;
//   - global loads/stores reference non-negative lowered data slots;
//   - returns see exactly IRFunc.ReturnSlots values on the stack;
//   - calls declare non-negative argument and return slot counts and match
//     known in-program function signatures and known runtime ABI signatures;
//   - policy-protected functions carry the expected budget/consent guard
//     shape before backend codegen.
//
// The verifier is intentionally target-neutral: semantic type safety has already
// been checked, and new IRInstrKind values must update stackEffect here before
// they can reach backend codegen.
func VerifyProgram(prog *ir.IRProgram) error {
	if prog == nil {
		return irVerifierError("ir verifier: missing program")
	}
	if len(prog.Funcs) > 0 {
		hasMainMetadata := prog.MainIndex >= 0 || prog.MainName != ""
		if hasMainMetadata {
			if prog.MainIndex < 0 || prog.MainIndex >= len(prog.Funcs) {
				return irVerifierError(
					"ir verifier: main index %d out of bounds (funcs=%d)",
					prog.MainIndex,
					len(prog.Funcs),
				)
			}
			if prog.MainName == "" {
				return irVerifierError("ir verifier: missing main name")
			}
			if got := prog.Funcs[prog.MainIndex].Name; got != prog.MainName {
				return irVerifierError(
					"ir verifier: main metadata mismatch: index %d names %q, want %q",
					prog.MainIndex,
					got,
					prog.MainName,
				)
			}
		}
	}
	funcSigs := make(map[string]ir.IRFunc, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		if fn.Name == "" {
			return irVerifierError("ir verifier: function with empty name")
		}
		if _, exists := funcSigs[fn.Name]; exists {
			return irVerifierError("ir verifier: duplicate function name %q", fn.Name)
		}
		funcSigs[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		if err := VerifyFunc(fn); err != nil {
			return err
		}
		if err := verifyKnownCallSignatures(fn, funcSigs); err != nil {
			return err
		}
	}
	return nil
}

func VerifyFunc(fn ir.IRFunc) error {
	if fn.ParamSlots < 0 || fn.LocalSlots < 0 || fn.ReturnSlots < 0 {
		return irVerifierError(
			"ir verifier: %s has negative slot metadata params=%d locals=%d returns=%d",
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
		)
	}
	if fn.RequiresCallABIDigest && fn.CallABIDigest == "" {
		return irVerifierError(
			"ir verifier: %s is missing required call ABI digest",
			fn.Name,
		)
	}
	if fn.CallABIDigest != "" {
		if !validCallABIDigestV3(fn.CallABIDigest) {
			return irVerifierError(
				"ir verifier: %s has malformed call ABI digest",
				fn.Name,
			)
		}
	}
	if fn.RequiresCallABIDigest && fn.LogicalCallABIDigest == "" {
		return irVerifierError(
			"ir verifier: %s is missing required logical call ABI digest",
			fn.Name,
		)
	}
	if fn.LogicalCallABIDigest != "" &&
		!validCallABIDigestV3(fn.LogicalCallABIDigest) {
		return irVerifierError(
			"ir verifier: %s has malformed logical call ABI digest",
			fn.Name,
		)
	}
	sourceValueBase, err := callabi.IRFunctionSourceValueBaseV3(fn)
	if err != nil {
		return irVerifierError(
			"ir verifier: %s has invalid CallABI v3 source prefix: %v",
			fn.Name,
			err,
		)
	}
	if fn.RequiresMemDomain || fn.RequiresPrivacyContext {
		if !fn.RequiresCallABIDigest || fn.CallABIDigest == "" ||
			fn.LogicalCallABIDigest == "" {
			return irVerifierError(
				"ir verifier: %s authority-bearing CallABI v3 identity is incomplete",
				fn.Name,
			)
		}
	}
	if fn.RequiresMemDomain {
		if fn.MemoryDomainLocal < 0 || fn.AllocatorAuthorityLocal < 0 ||
			fn.AllocatorAuthorityLocal != fn.MemoryDomainLocal+1 ||
			fn.AllocatorAuthorityLocal >= fn.ParamSlots {
			return irVerifierError(
				("ir verifier: %s memory CallABI v3 hidden locals are invalid " +
					"domain=%d authority=%d params=%d"),
				fn.Name,
				fn.MemoryDomainLocal,
				fn.AllocatorAuthorityLocal,
				fn.ParamSlots,
			)
		}
	}
	if fn.ParamSlots > fn.LocalSlots {
		return irVerifierError(
			"ir verifier: %s param slots %d exceed locals %d",
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
		)
	}
	for i, param := range fn.OwnedParams {
		if param.Local < 0 || param.Local >= fn.LocalSlots {
			return irVerifierError(
				"ir verifier: %s owned param local %d out of range (index=%d locals=%d)",
				fn.Name,
				param.Local,
				i,
				fn.LocalSlots,
			)
		}
		if param.LayoutID == "" || param.OwnershipDomain == "" ||
			param.ReleaseKind == "" {
			return irVerifierError(
				"ir verifier: %s owned param local %d missing typed release metadata",
				fn.Name,
				param.Local,
			)
		}
		if param.HasOwnerToken &&
			(param.OwnerTokenLocal < 0 || param.OwnerTokenLocal >= fn.LocalSlots) {
			return irVerifierError(
				"ir verifier: %s owned param token local %d out of range",
				fn.Name,
				param.OwnerTokenLocal,
			)
		}
	}
	labels := make(map[int]int)
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		if instr.Kind != ir.IRLabel {
			continue
		}
		if instr.Label < 0 {
			return verifyError(fn, i, "negative label %d", instr.Label)
		}
		if _, exists := labels[instr.Label]; exists {
			return verifyError(fn, i, "duplicate label %d", instr.Label)
		}
		labels[instr.Label] = i
	}
	type rawBorrowKeyV1 struct {
		base   int
		usable int
	}
	rawBorrowProducers := make(map[rawBorrowKeyV1]int)
	rawBorrowProtectedLocals := make(map[int]int)
	for local := callabi.LinuxX64MemoryBindingSlotCountV3; local < sourceValueBase; local += 2 {
		key := rawBorrowKeyV1{base: local, usable: local + 1}
		rawBorrowProducers[key] = -1
		rawBorrowProtectedLocals[key.base] = -1
		rawBorrowProtectedLocals[key.usable] = -1
	}
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		if instr.Kind != ir.IRMemoryRawBorrowV1 &&
			instr.Kind != ir.IRMemorySliceU8BorrowV1 {
			continue
		}
		if !instr.HasMemoryRawBounds {
			return verifyError(fn, i, "raw Memory borrow is missing bounds authority")
		}
		if instr.MemoryRawBaseLocal < 0 || instr.MemoryRawBaseLocal >= fn.LocalSlots ||
			instr.MemoryRawUsableLocal < 0 || instr.MemoryRawUsableLocal >= fn.LocalSlots ||
			instr.MemoryRawBaseLocal == instr.MemoryRawUsableLocal {
			return verifyError(
				fn,
				i,
				"raw Memory borrow locals are invalid base=%d usable=%d locals=%d",
				instr.MemoryRawBaseLocal,
				instr.MemoryRawUsableLocal,
				fn.LocalSlots,
			)
		}
		if instr.RequirementUses&ir.IRRequirementUsesMemoryV1 == 0 {
			return verifyError(fn, i, "raw Memory borrow lacks Memory requirement identity")
		}
		key := rawBorrowKeyV1{
			base:   instr.MemoryRawBaseLocal,
			usable: instr.MemoryRawUsableLocal,
		}
		if prior, exists := rawBorrowProducers[key]; exists {
			return verifyError(
				fn,
				i,
				"duplicate raw Memory borrow binding first produced at instr %d",
				prior,
			)
		}
		for _, local := range []int{key.base, key.usable} {
			if prior, exists := rawBorrowProtectedLocals[local]; exists {
				return verifyError(
					fn,
					i,
					"raw Memory borrow local %d aliases producer instr %d",
					local,
					prior,
				)
			}
			rawBorrowProtectedLocals[local] = i
		}
		rawBorrowProducers[key] = i
	}
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		if err := ir.ValidateSurfaceTextCallAtV1(instr); err != nil {
			return verifyError(fn, i, "%v", err)
		}
		if _, _, known := stackEffectAt(instr); !known {
			return verifyError(fn, i, "unknown instruction kind %d", instr.Kind)
		}
		if instr.BoundsProven && (instr.ProofID == "" ||
			instr.Kind != ir.IRIndexStoreI32 && instr.Kind != ir.IRIndexStoreU8 &&
				instr.Kind != ir.IRIndexStoreU16) {
			return verifyError(fn, i, "validated store bounds require an index store and proof id")
		}
		if instr.Kind == ir.IRColumnVectorPrefix {
			if fn.Policy.HasBudget || fn.Policy.HasConsent {
				return verifyError(fn, i, "column vector loops do not carry policy guards")
			}
			if err := instr.ColumnVector.Validate(); err != nil {
				return verifyError(fn, i, "%v", err)
			}
		} else if instr.ColumnVector != nil {
			return verifyError(fn, i, "column vector metadata is on the wrong instruction")
		}
		if instr.Kind == ir.IRVectorBinary && (fn.Policy.HasBudget || fn.Policy.HasConsent) {
			return verifyError(fn, i, "packed vector instructions require an unguarded function")
		}
		if err := verifyAsyncSuspendPointV1(fn, i, instr); err != nil {
			return err
		}
		if err := verifyCollectionInstructionV1(fn, i, instr); err != nil {
			return err
		}
		if err := verifyIslandResultSlotsV2(fn, i, instr); err != nil {
			return err
		}
		if instr.Kind != ir.IRStrLit &&
			instr.BlobStorage != ir.IRBlobStorageImmutableV1 {
			return verifyError(
				fn,
				i,
				"blob storage metadata is only valid on string/blob instructions",
			)
		}
		if instr.HasOwnerToken &&
			(instr.OwnerTokenLocal < 0 || instr.OwnerTokenLocal >= fn.LocalSlots) {
			return verifyError(
				fn,
				i,
				"owner-token local %d out of bounds (locals=%d)",
				instr.OwnerTokenLocal,
				fn.LocalSlots,
			)
		}
		if instr.HasConsumeOwnerToken &&
			(instr.ConsumeOwnerTokenLocal < 0 ||
				instr.ConsumeOwnerTokenLocal >= fn.LocalSlots) {
			return verifyError(
				fn,
				i,
				"consume owner-token local %d out of bounds (locals=%d)",
				instr.ConsumeOwnerTokenLocal,
				fn.LocalSlots,
			)
		}
		if instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
			!instr.HasOwnerToken {
			return verifyError(fn, i, "memory v2 instruction is missing owner token")
		}
		if instr.HasMemoryRawBounds {
			key := rawBorrowKeyV1{
				base:   instr.MemoryRawBaseLocal,
				usable: instr.MemoryRawUsableLocal,
			}
			producer, exists := rawBorrowProducers[key]
			if instr.Kind != ir.IRMemoryRawBorrowV1 &&
				instr.Kind != ir.IRMemorySliceU8BorrowV1 {
				if !memoryRawBoundsConsumerV1(instr.Kind) {
					return verifyError(
						fn,
						i,
						"raw Memory bounds metadata is invalid on kind %d",
						instr.Kind,
					)
				}
				if !exists || producer >= i {
					return verifyError(
						fn,
						i,
						"raw Memory access lacks a preceding exact borrow producer",
					)
				}
				if instr.RequirementUses&ir.IRRequirementUsesMemoryV1 == 0 {
					return verifyError(fn, i, "raw Memory access lacks Memory requirement identity")
				}
			}
		}
		switch instr.Kind {
		case ir.IRStrLit:
			if instr.BlobStorage != ir.IRBlobStorageImmutableV1 &&
				instr.BlobStorage != ir.IRBlobStorageMutableV1 {
				return verifyError(
					fn,
					i,
					"invalid blob storage class %d",
					instr.BlobStorage,
				)
			}
		case ir.IRJmp, ir.IRJmpIfZero:
			if instr.Label < 0 {
				return verifyError(fn, i, "negative label %d", instr.Label)
			}
			if _, ok := labels[instr.Label]; !ok {
				return verifyError(fn, i, "unknown label %d", instr.Label)
			}
		case ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLocalAddr:
			if instr.Local < 0 || instr.Local >= fn.LocalSlots {
				return verifyError(
					fn,
					i,
					"local slot %d out of bounds (locals=%d)",
					instr.Local,
					fn.LocalSlots,
				)
			}
			if instr.Kind != ir.IRLoadLocal {
				if producer, protected := rawBorrowProtectedLocals[instr.Local]; protected {
					return verifyError(
						fn,
						i,
						"raw Memory borrow local %d is compiler-owned by instr %d",
						instr.Local,
						producer,
					)
				}
			}
		case ir.IRTestBitI64:
			if instr.Imm < 0 || instr.Imm > 63 {
				return verifyError(
					fn,
					i,
					"u64 bit index %d out of range [0,63]",
					instr.Imm,
				)
			}
		case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
			if instr.Name == "" {
				return verifyError(fn, i, "stack slice is missing allocation name")
			}
			if instr.ArgSlots < 0 {
				return verifyError(
					fn,
					i,
					"stack slice %q has negative backing slots %d",
					instr.Name,
					instr.ArgSlots,
				)
			}
			if instr.Imm < 0 {
				return verifyError(
					fn,
					i,
					"stack slice %q has negative logical length %d",
					instr.Name,
					instr.Imm,
				)
			}
			if instr.ArgSlots == 0 {
				if instr.Local != -1 {
					return verifyError(
						fn,
						i,
						"empty stack slice %q must use local -1",
						instr.Name,
					)
				}
				break
			}
			if instr.Local < 0 || instr.Local+instr.ArgSlots > fn.LocalSlots {
				return verifyError(
					fn,
					i,
					"stack slice %q backing slots [%d,%d) out of bounds (locals=%d)",
					instr.Name,
					instr.Local,
					instr.Local+instr.ArgSlots,
					fn.LocalSlots,
				)
			}
		case ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32:
			if instr.Name == "" {
				return verifyError(fn, i, "region slice is missing allocation name")
			}
		case ir.IRRawSliceFromParts:
			if instr.ArgSlots != 0 && (instr.ArgSlots != 2 || instr.HasMemoryRawBounds) {
				return verifyError(fn, i, "invalid raw slice input slots or bounds authority")
			}
			if instr.Imm < 0 || instr.Imm > 2 {
				return verifyError(
					fn,
					i,
					"raw slice element-size shift %d out of supported range [0,2]",
					instr.Imm,
				)
			}
		case ir.IRLoadGlobal, ir.IRStoreGlobal:
			if instr.Local < 0 {
				return verifyError(fn, i, "global slot %d out of bounds", instr.Local)
			}
		case ir.IRCall:
			if instr.Name == runtimeabi.ActorThreadStartSymbol &&
				(!fn.ExplicitMemoryRuntimeV2 || !fn.RequiresMemDomain || i < 2 ||
					fn.Instrs[i-2].Kind != ir.IRLoadLocal ||
					fn.Instrs[i-2].Local != fn.MemoryDomainLocal ||
					fn.Instrs[i-1].Kind != ir.IRLoadLocal ||
					fn.Instrs[i-1].Local != fn.AllocatorAuthorityLocal) {
				return verifyError(fn, i, "thread start requires the caller's exact Memory binding")
			}
			if instr.CABI != nil {
				if err := instr.CABI.CheckSlots(instr.ArgSlots, instr.RetSlots); err != nil {
					return verifyError(fn, i, "%s", err)
				}
				if instr.RequiresMemDomain || instr.RequiresPrivacyContext ||
					instr.CallABIDigest != "" || instr.LogicalCallABIDigest != "" ||
					instr.SurfaceTextIntrinsicV1 != nil || instr.HasAsyncSuspendPoint {
					return verifyError(fn, i, "C call carries internal calling authority")
				}
				break
			}
			if instr.Name == "" {
				return verifyError(fn, i, "call is missing target name")
			}
			if instr.ArgSlots < 0 || instr.RetSlots < 0 {
				return verifyError(
					fn,
					i,
					"call %q has negative ABI slots args=%d rets=%d",
					instr.Name,
					instr.ArgSlots,
					instr.RetSlots,
				)
			}
			if instr.CallABIDigest != "" &&
				!validCallABIDigestV3(instr.CallABIDigest) {
				return verifyError(
					fn,
					i,
					"call %q has malformed physical CallABI digest",
					instr.Name,
				)
			}
			if instr.LogicalCallABIDigest != "" &&
				!validCallABIDigestV3(instr.LogicalCallABIDigest) {
				return verifyError(
					fn,
					i,
					"call %q has malformed logical CallABI digest",
					instr.Name,
				)
			}
			if (instr.RequiresMemDomain || instr.RequiresPrivacyContext) &&
				instr.SurfaceTextIntrinsicV1 == nil &&
				(instr.CallABIDigest == "" || instr.LogicalCallABIDigest == "") {
				return verifyError(
					fn,
					i,
					"call %q has incomplete authority-bearing CallABI v3 identity",
					instr.Name,
				)
			}
			if instr.ReacquiresProcessRootMemoryBinding {
				if !instr.RequiresMemDomain || fn.Name != "__tetra_actor_dispatch" ||
					fn.RequiresMemDomain || instr.MemoryDomainLocal != -1 ||
					instr.AllocatorAuthorityLocal != -1 || i < 2 ||
					fn.Instrs[i-2].Kind != ir.IRConstI64 ||
					fn.Instrs[i-2].Imm64 != runtimeabi.MemoryProcessRootDomainHandleV2 ||
					fn.Instrs[i-1].Kind != ir.IRConstI64 ||
					fn.Instrs[i-1].Imm64 !=
						runtimeabi.MemoryProcessRootAllocatorAuthorityV1 {
					return verifyError(
						fn,
						i,
						"call %q has an invalid process-root Memory reacquisition",
						instr.Name,
					)
				}
			}
			if instr.RequiresMemDomain &&
				!instr.ReacquiresProcessRootMemoryBinding &&
				(!fn.RequiresMemDomain ||
					instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
					instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal) {
				return verifyError(
					fn,
					i,
					("call %q does not use the caller's authenticated Memory " +
						"CallABI v3 binding"),
					instr.Name,
				)
			}
			if !instr.RequiresMemDomain && instr.ReacquiresProcessRootMemoryBinding {
				return verifyError(
					fn,
					i,
					"call %q has process-root reacquisition without Memory CallABI v3",
					instr.Name,
				)
			}
			if instr.RequiresPrivacyContext &&
				(!fn.RequiresPrivacyContext ||
					instr.PrivacyContextBaseLocal != fn.PrivacyContextBaseLocal ||
					instr.PrivacyContextDigest != callabi.PrivacyCallABIContractDigestV1) {
				return verifyError(
					fn,
					i,
					"call %q does not use the caller's authenticated privacy context",
					instr.Name,
				)
			}
			if !instr.RequiresPrivacyContext &&
				(instr.PrivacyContextBaseLocal != 0 || instr.PrivacyContextDigest != "") {
				return verifyError(
					fn,
					i,
					"call %q carries privacy metadata without privacy authority",
					instr.Name,
				)
			}
			if sig, ok := exactRuntimeCallSignatureV1(instr.Name); ok &&
				(instr.ArgSlots != sig.ParamSlots || instr.RetSlots != sig.ReturnSlots) {
				return verifyError(
					fn,
					i,
					"runtime call %q ABI mismatch args=%d rets=%d want args=%d rets=%d",
					instr.Name,
					instr.ArgSlots,
					instr.RetSlots,
					sig.ParamSlots,
					sig.ReturnSlots,
				)
			}
			hasOwnedReturnMetadata := instr.LayoutID != "" ||
				instr.OwnershipDomain != "" ||
				instr.ReleaseKind != ""
			if hasOwnedReturnMetadata {
				if instr.RetSlots <= 0 {
					return verifyError(
						fn,
						i,
						"call %q owned return metadata requires return slots",
						instr.Name,
					)
				}
				if instr.OwnedReturnSlot < 0 ||
					instr.OwnedReturnSlot >= instr.RetSlots {
					return verifyError(
						fn,
						i,
						"call %q owned return slot %d out of range for %d return slots",
						instr.Name,
						instr.OwnedReturnSlot,
						instr.RetSlots,
					)
				}
				if instr.LayoutID == "" || instr.OwnershipDomain == "" ||
					instr.ReleaseKind == "" {
					return verifyError(
						fn,
						i,
						"call %q owned return metadata is incomplete",
						instr.Name,
					)
				}
			}
		case ir.IRSymAddr:
			if instr.Name == "" {
				return verifyError(fn, i, "symbol address is missing name")
			}
		case ir.IRIndexLoadI32Unchecked,
			ir.IRIndexLoadU8Unchecked,
			ir.IRIndexLoadU16Unchecked:
			if instr.ProofID == "" {
				return verifyError(fn, i, "unchecked index load is missing proof id")
			}
		}
	}

	if err := verifyPolicyGuardMetadata(fn, labels); err != nil {
		return err
	}

	if len(fn.Instrs) == 0 {
		if fn.ReturnSlots != 0 {
			return irVerifierError(
				"ir verifier: %s empty body cannot produce %d return slots",
				fn.Name,
				fn.ReturnSlots,
			)
		}
		return nil
	}

	heights := make([]int, len(fn.Instrs))
	seen := make([]bool, len(fn.Instrs))
	work := []stackState{{idx: 0, height: 0}}
	for len(work) > 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			if cur.height != 0 {
				return irVerifierError(
					"ir verifier: %s falls off end with stack height %d",
					fn.Name,
					cur.height,
				)
			}
			continue
		}
		if seen[cur.idx] {
			if heights[cur.idx] != cur.height {
				return verifyError(
					fn,
					cur.idx,
					"inconsistent stack height: got %d, previously %d",
					cur.height,
					heights[cur.idx],
				)
			}
			continue
		}
		seen[cur.idx] = true
		heights[cur.idx] = cur.height

		instr := &fn.Instrs[cur.idx]
		pop, push, known := stackEffectAt(instr)
		if !known {
			return verifyError(fn, cur.idx, "unknown instruction kind %d", instr.Kind)
		}
		if cur.height < pop {
			return verifyError(
				fn,
				cur.idx,
				"stack underflow: need %d slots, have %d",
				pop,
				cur.height,
			)
		}
		nextHeight := cur.height - pop + push
		if nextHeight < 0 {
			return verifyError(fn, cur.idx, "negative stack height %d", nextHeight)
		}

		switch instr.Kind {
		case ir.IRTrap:
			// The process aborts without a successor or an ABI result.
		case ir.IRReturn:
			if cur.height != fn.ReturnSlots {
				return verifyError(
					fn,
					cur.idx,
					"return expects %d stack slots, have %d",
					fn.ReturnSlots,
					cur.height,
				)
			}
		case ir.IRJmp:
			work = append(
				work,
				stackState{idx: labels[instr.Label], height: nextHeight},
			)
		case ir.IRJmpIfZero:
			work = append(
				work,
				stackState{idx: labels[instr.Label], height: nextHeight},
			)
			work = append(work, stackState{idx: cur.idx + 1, height: nextHeight})
		default:
			work = append(work, stackState{idx: cur.idx + 1, height: nextHeight})
		}
	}

	if err := verifyPolicyGuardShape(fn, labels, heights, seen); err != nil {
		return err
	}

	if err := verifyLinearEmitterStack(fn); err != nil {
		return err
	}

	return nil
}

func verifyCollectionInstructionV1(fn ir.IRFunc, index int, instr *ir.IRInstr) error {
	if instr.Kind != ir.IRCollectionMakeV1 && instr.Kind != ir.IRCollectionLoadV1 &&
		instr.Kind != ir.IRCollectionTakeV1 && instr.Kind != ir.IRCollectionPutV1 &&
		instr.Kind != ir.IRCollectionSlotLive &&
		(instr.Kind != ir.IRDropOwned || instr.CollectionStride == 0) {
		return nil
	}
	if instr.CollectionStride < 8 || instr.CollectionStride%8 != 0 ||
		instr.CollectionStride > uint32(1<<31-1) {
		return verifyError(fn, index, "invalid collection element stride")
	}
	if instr.Kind == ir.IRCollectionMakeV1 {
		if !instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 ||
			instr.MemoryDomainLocal >= fn.LocalSlots ||
			instr.AllocatorAuthorityLocal < 0 ||
			instr.AllocatorAuthorityLocal >= fn.LocalSlots {
			return verifyError(fn, index, "collection allocation lacks Memory authority")
		}
		return nil
	}
	if instr.CollectionStride < 16 {
		return verifyError(fn, index, "owned collection element stride is too small")
	}
	if instr.ArgSlots <= 0 || len(instr.CollectionSlotOffsets) != instr.ArgSlots {
		return verifyError(fn, index, "invalid owned collection element layout")
	}
	for _, offset := range instr.CollectionSlotOffsets {
		if offset%8 != 0 || offset > instr.CollectionStride-8 {
			return verifyError(fn, index, "collection value-slot offset is out of range")
		}
	}
	for _, offset := range instr.CollectionLiveOffsets {
		if offset%8 != 0 || offset > instr.CollectionStride-8 {
			return verifyError(fn, index, "collection live-state offset is out of range")
		}
	}
	if instr.Kind == ir.IRCollectionLoadV1 {
		return nil
	}
	leaves := len(instr.CollectionLiveOffsets)
	if instr.Kind == ir.IRCollectionSlotLive && (leaves == 0 ||
		instr.CollectionOptionalV4 != nil || instr.CollectionEnumV7 != nil ||
		instr.CollectionNestedV7 != nil || len(instr.CollectionIslandLeavesV12) != 0) {
		return verifyError(fn, index, "slot live check requires a flat heap-owned record")
	}
	if leaves == 0 && !collectionLeaflessEnumInstrV15(*instr) {
		return verifyError(fn, index, "owned collection element has no live-state table")
	}
	if len(instr.CollectionIslandLeavesV12) != 0 {
		if len(instr.CollectionIslandLeavesV12) != leaves ||
			instr.CollectionOptionalV4 != nil || instr.CollectionEnumV7 != nil ||
			instr.CollectionNestedV7 != nil {
			return verifyError(fn, index, "invalid Island collection authority layout")
		}
		islands := 0
		for _, island := range instr.CollectionIslandLeavesV12 {
			if island {
				islands++
			}
		}
		if islands != 1 || instr.Kind == ir.IRCollectionLoadV1 ||
			instr.Kind == ir.IRCollectionPutV1 && !instr.CollectionPutEmptyOnly {
			return verifyError(fn, index, "invalid Island collection transport")
		}
	}
	if len(instr.CollectionValueOffsets) != leaves ||
		len(instr.CollectionTokenOffsets) != leaves {
		return verifyError(fn, index, "collection ownership table shape is invalid")
	}
	for leaf := 0; leaf < leaves; leaf++ {
		if instr.CollectionValueOffsets[leaf]%8 != 0 ||
			instr.CollectionValueOffsets[leaf] > instr.CollectionStride-16 ||
			instr.CollectionTokenOffsets[leaf]%8 != 0 ||
			instr.CollectionTokenOffsets[leaf] > instr.CollectionStride-8 {
			return verifyError(fn, index, "collection ownership offset is out of range")
		}
	}
	validLocal := func(local int) bool {
		return local >= 0 && local < fn.LocalSlots
	}
	if instr.Kind == ir.IRCollectionSlotLive {
		if !instr.RequiresMemDomain || !fn.RequiresMemDomain ||
			!validLocal(instr.MemoryDomainLocal) || !validLocal(instr.AllocatorAuthorityLocal) ||
			instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal {
			return verifyError(fn, index, "slot live check lacks Memory authority")
		}
		return nil
	}
	if instr.Kind == ir.IRCollectionTakeV1 {
		if len(instr.CollectionTokenLocals) != leaves {
			return verifyError(fn, index, "collection take token-local shape is invalid")
		}
		for _, local := range instr.CollectionTokenLocals {
			if !validLocal(local) {
				return verifyError(fn, index, "collection take token local is out of range")
			}
		}
		return nil
	}
	if instr.Kind == ir.IRCollectionPutV1 {
		if len(instr.CollectionValueLocals) != instr.ArgSlots ||
			len(instr.CollectionTokenLocals) != leaves ||
			!validLocal(instr.CollectionAddressLocal) {
			return verifyError(fn, index, "collection put local shape is invalid")
		}
		locals := append([]int(nil), instr.CollectionValueLocals...)
		locals = append(locals, instr.CollectionTokenLocals...)
		for _, local := range locals {
			if !validLocal(local) {
				return verifyError(fn, index, "collection put local is out of range")
			}
		}
		if !instr.CollectionPutEmptyOnly &&
			(!instr.RequiresMemDomain || !validLocal(instr.MemoryDomainLocal) ||
				!validLocal(instr.AllocatorAuthorityLocal)) {
			return verifyError(fn, index, "collection put lacks Memory authority")
		}
		return nil
	}
	for _, local := range []int{
		instr.CollectionLengthLocal,
		instr.CollectionBaseLocal,
		instr.CollectionIndexLocal,
		instr.CollectionAddressLocal,
	} {
		if !validLocal(local) {
			return verifyError(fn, index, "collection drop scratch local is out of range")
		}
	}
	if !instr.RequiresMemDomain || !validLocal(instr.MemoryDomainLocal) ||
		!validLocal(instr.AllocatorAuthorityLocal) {
		return verifyError(fn, index, "collection drop lacks Memory authority")
	}
	return nil
}

func validCallABIDigestV3(digest string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(digest, prefix) {
		return false
	}
	raw := strings.TrimPrefix(digest, prefix)
	if len(raw) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(raw)
	return err == nil && len(decoded) == 32
}

func verifyAsyncSuspendPointV1(fn ir.IRFunc, index int, instr *ir.IRInstr) error {
	if !instr.HasAsyncSuspendPoint {
		if !asyncSuspendPointIsZeroV1(&instr.AsyncSuspendPoint) {
			return verifyError(fn, index, "async suspend metadata lacks its presence bit")
		}
		return nil
	}
	point := instr.AsyncSuspendPoint
	if instr.Kind != ir.IRCall || point.Schema != ir.IRAsyncSuspendPointSchemaV1 ||
		point.ResumeOwnerSource != ir.IRAsyncResumeOwnerSourceV1 {
		return verifyError(fn, index, "async suspend point has a noncanonical call or schema")
	}
	if point.FrameStoresMemoryBinding {
		return verifyError(fn, index, "async suspend frame stores a forgeable Memory binding")
	}
	if err := verifyAsyncCleanupFrameV1(fn, index, point); err != nil {
		return err
	}
	if instr.RequirementUses&ir.IRRequirementTaskResultV1 == 0 {
		return verifyError(fn, index, "async suspend point lacks the Task-result object contract")
	}
	if point.ResumeReacquiresMemoryBinding {
		if !fn.RequiresMemDomain ||
			point.MemoryProviderDigest != runtimeabi.MemoryRuntimeV2FullProviderDigest() ||
			point.CallerLogicalCallABIDigest != fn.LogicalCallABIDigest ||
			point.CallerPhysicalCallABIDigest != fn.CallABIDigest {
			return verifyError(
				fn,
				index,
				"async suspend point has stale or substituted Memory identity",
			)
		}
		return nil
	}
	if point.MemoryProviderDigest != ([32]byte{}) ||
		point.CallerLogicalCallABIDigest != "" ||
		point.CallerPhysicalCallABIDigest != "" || fn.RequiresMemDomain {
		return verifyError(
			fn,
			index,
			"async suspend point omits required Memory binding reacquisition",
		)
	}
	return nil
}

func asyncSuspendPointIsZeroV1(point *ir.IRAsyncSuspendPointV1) bool {
	return point.Schema == "" && point.ResumeOwnerSource == "" &&
		!point.FrameStoresMemoryBinding && !point.ResumeReacquiresMemoryBinding &&
		point.MemoryProviderDigest == ([32]byte{}) &&
		point.CallerLogicalCallABIDigest == "" &&
		point.CallerPhysicalCallABIDigest == "" &&
		point.LogicalFrameLayoutDigest == "" &&
		point.PhysicalFrameLayoutDigest == "" && point.CleanupDigest == "" &&
		point.ResumeEdgeID == "" && point.CancelEdgeID == "" &&
		point.DestroyEdgeID == "" && point.TerminalPolicy == "" &&
		len(point.ReleaseBindings) == 0
}

func verifyAsyncCleanupFrameV1(
	fn ir.IRFunc,
	index int,
	point ir.IRAsyncSuspendPointV1,
) error {
	if point.LogicalFrameLayoutDigest == "" {
		if point.PhysicalFrameLayoutDigest != "" || point.CleanupDigest != "" ||
			point.ResumeEdgeID != "" || point.CancelEdgeID != "" ||
			point.DestroyEdgeID != "" || point.TerminalPolicy != "" ||
			len(point.ReleaseBindings) != 0 {
			return verifyError(fn, index, "async suspend point has a partial cleanup frame")
		}
		return nil
	}
	if !strings.HasPrefix(point.LogicalFrameLayoutDigest, "async-frame:sha256:") ||
		!strings.HasSuffix(point.ResumeEdgeID, ":resume") ||
		!strings.HasSuffix(point.CancelEdgeID, ":cancel") ||
		!strings.HasSuffix(point.DestroyEdgeID, ":destroy") ||
		point.ResumeEdgeID == point.CancelEdgeID ||
		point.ResumeEdgeID == point.DestroyEdgeID ||
		point.CancelEdgeID == point.DestroyEdgeID ||
		point.TerminalPolicy != ir.IRAsyncFrameTerminalPolicyV1 {
		return verifyError(fn, index, "async suspend point has incomplete cleanup frame edges")
	}
	digest, err := ir.AsyncPhysicalFrameLayoutDigestV1(point)
	if err != nil || digest != point.PhysicalFrameLayoutDigest {
		return verifyError(fn, index, "async suspend point has stale physical frame layout")
	}
	seenBindings := map[string]bool{}
	for _, binding := range point.ReleaseBindings {
		if binding.BindingID == "" || binding.ValueID == "" ||
			binding.DescriptorID == "" || seenBindings[binding.BindingID] {
			return verifyError(fn, index, "async suspend point has invalid frame binding")
		}
		seenBindings[binding.BindingID] = true
		switch binding.Role {
		case ir.IRAsyncFrameBindingCaptureV1,
			ir.IRAsyncFrameBindingAdoptV1,
			ir.IRAsyncFrameBindingTransferV1:
		default:
			return verifyError(fn, index, "async suspend point has invalid frame binding role")
		}
		if len(binding.TokenLocals) == 0 ||
			binding.TokenIsLiveState != (len(binding.LiveStateLocals) == 0) {
			return verifyError(fn, index, "async suspend point has incomplete frame authority")
		}
		seenLocals := map[int]bool{}
		for _, local := range append(
			append([]int(nil), binding.TokenLocals...),
			binding.LiveStateLocals...,
		) {
			if local < 0 || local >= fn.LocalSlots || seenLocals[local] {
				return verifyError(fn, index, "async suspend point has invalid frame local")
			}
			seenLocals[local] = true
		}
	}
	return nil
}

func memoryRawBoundsConsumerV1(kind ir.IRInstrKind) bool {
	if kind >= ir.IRAtomicLoadPtr && kind <= ir.IRAtomicCompareExchangePtr ||
		kind >= ir.IRAtomicLoadI32 && kind <= ir.IRAtomicFetchXorI16 {
		return true
	}
	switch kind {
	case ir.IRMemReadI32Offset,
		ir.IRMemWriteI32Offset,
		ir.IRMemReadU8Offset,
		ir.IRMemWriteU8Offset,
		ir.IRMemReadPtrOffset,
		ir.IRMemWritePtrOffset,
		ir.IRMemWriteArchPtrOffset,
		ir.IRPtrAdd,
		ir.IRRawSliceFromParts:
		return true
	default:
		return false
	}
}

type stackState struct {
	idx    int
	height int
}

func verifyError(fn ir.IRFunc, idx int, format string, args ...interface{}) error {
	pos := fn.Instrs[idx].Pos
	fullArgs := append([]interface{}{fn.Name, idx}, args...)
	return irVerifierErrorAt(pos, "ir verifier: %s instr %d: "+format, fullArgs...)
}

func verifyKnownCallSignatures(fn ir.IRFunc, funcSigs map[string]ir.IRFunc) error {
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		if instr.Kind != ir.IRCall {
			continue
		}
		target, ok := funcSigs[instr.Name]
		if !ok {
			continue
		}
		if instr.ArgSlots != target.ParamSlots || instr.RetSlots != target.ReturnSlots {
			return verifyError(
				fn,
				i,
				"call %q ABI mismatch args=%d rets=%d want args=%d rets=%d",
				instr.Name,
				instr.ArgSlots,
				instr.RetSlots,
				target.ParamSlots,
				target.ReturnSlots,
			)
		}
		if instr.RequiresMemDomain != target.RequiresMemDomain {
			return verifyError(
				fn,
				i,
				"call %q Memory CallABI requirement mismatch",
				instr.Name,
			)
		}
		if instr.RequiresPrivacyContext != target.RequiresPrivacyContext ||
			instr.RequiresPrivacyContext &&
				instr.PrivacyContextDigest != target.PrivacyContextDigest {
			return verifyError(
				fn,
				i,
				"call %q privacy CallABI requirement mismatch",
				instr.Name,
			)
		}
		if target.RequiresCallABIDigest &&
			(instr.CallABIDigest != target.CallABIDigest ||
				instr.LogicalCallABIDigest != target.LogicalCallABIDigest) {
			return verifyError(
				fn,
				i,
				"call %q CallABI identity mismatch",
				instr.Name,
			)
		}
	}
	return nil
}

func exactRuntimeCallSignatureV1(name string) (runtimeabi.Signature, bool) {
	if signature, ok := runtimeabi.SignatureForSymbol(name); ok {
		return signature, true
	}
	if signature, ok := runtimeabi.PrivacyBrokerSignatureV1(name); ok {
		return signature, true
	}
	if name == runtimeabi.ScalarTrapSymbolV1 {
		contract := runtimeabi.ScalarTrapContractV1()
		return runtimeabi.Signature{
			ParamSlots:  contract.ParamSlots,
			ReturnSlots: contract.ReturnSlots,
		}, true
	}
	return runtimeabi.Signature{}, false
}

func verifyLinearEmitterStack(fn ir.IRFunc) error {
	height := 0
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		pop, push, known := stackEffectAt(instr)
		if !known {
			return verifyError(fn, i, "unknown instruction kind %d", instr.Kind)
		}
		if instr.Kind == ir.IRTrap {
			height = 0
			continue
		}
		if instr.Kind == ir.IRReturn {
			if height < fn.ReturnSlots {
				return verifyError(
					fn,
					i,
					"linear return underflow: need %d stack slots, have %d",
					fn.ReturnSlots,
					height,
				)
			}
			height = 0
			continue
		}
		if height < pop {
			return verifyError(
				fn,
				i,
				"linear stack underflow: need %d slots, have %d",
				pop,
				height,
			)
		}
		height = height - pop + push
		if height < 0 {
			return verifyError(fn, i, "linear negative stack height %d", height)
		}
	}
	return nil
}

func verifyPolicyGuardMetadata(fn ir.IRFunc, labels map[int]int) error {
	policy := fn.Policy
	if !policy.HasBudget && !policy.HasConsent {
		return nil
	}
	if policy.FailLabel < 0 {
		return irVerifierError(
			"ir verifier: %s policy guard missing failure label",
			fn.Name,
		)
	}
	if _, ok := labels[policy.FailLabel]; !ok {
		return irVerifierError(
			"ir verifier: %s policy failure label %d is not defined",
			fn.Name,
			policy.FailLabel,
		)
	}
	if policy.HasBudget {
		if policy.BudgetLocal < 0 || policy.BudgetLocal >= fn.LocalSlots {
			return irVerifierError(
				"ir verifier: %s policy budget local %d out of bounds (locals=%d)",
				fn.Name,
				policy.BudgetLocal,
				fn.LocalSlots,
			)
		}
	}
	if policy.HasConsent {
		if policy.ConsentLocal < 0 ||
			policy.ConsentLocal+runtimeabi.PrivacyConsentTokenSlotsV1 > fn.LocalSlots {
			return irVerifierError(
				"ir verifier: %s policy consent token range [%d,%d) out of bounds (locals=%d)",
				fn.Name,
				policy.ConsentLocal,
				policy.ConsentLocal+runtimeabi.PrivacyConsentTokenSlotsV1,
				fn.LocalSlots,
			)
		}
		if policy.ConsentLocal+runtimeabi.PrivacyConsentTokenSlotsV1 > fn.ParamSlots {
			return irVerifierError(
				"ir verifier: %s policy consent token range [%d,%d) is not within parameters (params=%d)",
				fn.Name,
				policy.ConsentLocal,
				policy.ConsentLocal+runtimeabi.PrivacyConsentTokenSlotsV1,
				fn.ParamSlots,
			)
		}
	}
	return nil
}

func verifyPolicyGuardShape(
	fn ir.IRFunc,
	labels map[int]int,
	heights []int,
	seen []bool,
) error {
	policy := fn.Policy
	if !policy.HasBudget && !policy.HasConsent {
		return nil
	}

	next := 0
	if policy.HasBudget {
		if !matchesBudgetInitializerAt(fn, next, policy) {
			return policyShapeError(fn, next, "malformed budget initializer")
		}
		next += 2
	}
	if policy.HasConsent {
		consentShape, ok := consentGuardShapeAt(fn, next, policy)
		if !ok {
			return policyShapeError(fn, next, "malformed consent guard")
		}
		if consentShape.statusLocal < fn.ParamSlots || consentShape.statusLocal >= fn.LocalSlots {
			return policyShapeError(fn, next, "privacy status local is not a valid scratch local")
		}
		privacyFailIdx, ok := labels[consentShape.failLabel]
		if !ok {
			return policyShapeError(fn, next, "privacy failure label is not defined")
		}
		if policy.HasBudget && consentShape.failLabel == policy.FailLabel {
			return policyShapeError(fn, next, "budget and privacy failure labels are not distinct")
		}
		if !policy.HasBudget && consentShape.failLabel != policy.FailLabel {
			return policyShapeError(
				fn,
				next,
				"consent failure label does not match policy metadata",
			)
		}
		next += consentGuardInstrsV1
		if !matchesPrivacyFailureHandlerAt(fn, privacyFailIdx, consentShape) {
			return policyShapeError(
				fn,
				privacyFailIdx,
				"malformed privacy failure handler",
			)
		}
	}

	if !policy.HasBudget {
		return nil
	}
	failIdx := labels[policy.FailLabel]
	for i := next; i < len(fn.Instrs); i++ {
		instr := fn.Instrs[i]
		if i >= failIdx {
			break
		}
		cost, ok := budgetChargeForInstr(instr.Kind)
		if !ok {
			continue
		}
		if matchesBudgetGuardBefore(fn, i, 0, policy, cost) {
			continue
		}
		if seen[i] && heights[i] > 0 &&
			matchesBudgetGuardBefore(fn, i, heights[i], policy, cost) {
			continue
		}
		return verifyError(fn, i, "missing budget guard before charged instruction")
	}
	return nil
}

func policyShapeError(fn ir.IRFunc, idx int, message string) error {
	if idx >= 0 && idx < len(fn.Instrs) {
		return verifyError(fn, idx, message)
	}
	return irVerifierError("ir verifier: %s %s", fn.Name, message)
}

func matchesBudgetInitializerAt(fn ir.IRFunc, idx int, policy ir.IRPolicy) bool {
	return idx+1 < len(fn.Instrs) &&
		fn.Instrs[idx].Kind == ir.IRConstI32 &&
		fn.Instrs[idx].Imm == policy.Budget &&
		fn.Instrs[idx+1].Kind == ir.IRStoreLocal &&
		fn.Instrs[idx+1].Local == policy.BudgetLocal
}

type consentGuardShapeV1 struct {
	statusLocal int
	failLabel   int
}

func consentGuardShapeAt(
	fn ir.IRFunc,
	idx int,
	policy ir.IRPolicy,
) (consentGuardShapeV1, bool) {
	if idx < 0 || idx+consentGuardInstrsV1 > len(fn.Instrs) {
		return consentGuardShapeV1{}, false
	}
	for slot := 0; slot < runtimeabi.PrivacyConsentTokenSlotsV1; slot++ {
		instr := fn.Instrs[idx+slot]
		if instr.Kind != ir.IRLoadLocal || instr.Local != policy.ConsentLocal+slot {
			return consentGuardShapeV1{}, false
		}
	}
	call := fn.Instrs[idx+4]
	statusStore := fn.Instrs[idx+5]
	statusLoad := fn.Instrs[idx+6]
	failureJump := fn.Instrs[idx+9]
	if call.Kind != ir.IRCall ||
		call.Name != runtimeabi.PrivacyTokenConsumeSymbolV1 ||
		call.ArgSlots != runtimeabi.PrivacyConsentTokenSlotsV1 ||
		call.RetSlots != 1 ||
		statusStore.Kind != ir.IRStoreLocal ||
		statusLoad.Kind != ir.IRLoadLocal ||
		statusLoad.Local != statusStore.Local ||
		fn.Instrs[idx+7].Kind != ir.IRConstI32 ||
		fn.Instrs[idx+7].Imm != 0 ||
		fn.Instrs[idx+8].Kind != ir.IRCmpEqI32 ||
		failureJump.Kind != ir.IRJmpIfZero || failureJump.Label < 0 {
		return consentGuardShapeV1{}, false
	}
	return consentGuardShapeV1{
		statusLocal: statusStore.Local,
		failLabel:   failureJump.Label,
	}, true
}

const consentGuardInstrsV1 = runtimeabi.PrivacyConsentTokenSlotsV1 + 6

func matchesPrivacyFailureHandlerAt(
	fn ir.IRFunc,
	idx int,
	shape consentGuardShapeV1,
) bool {
	return idx >= 0 && idx+3 < len(fn.Instrs) &&
		fn.Instrs[idx].Kind == ir.IRLabel &&
		fn.Instrs[idx].Label == shape.failLabel &&
		fn.Instrs[idx+1].Kind == ir.IRLoadLocal &&
		fn.Instrs[idx+1].Local == shape.statusLocal &&
		fn.Instrs[idx+2].Kind == ir.IRCall &&
		fn.Instrs[idx+2].Name == runtimeabi.ScalarTrapSymbolV1 &&
		fn.Instrs[idx+2].ArgSlots == 1 &&
		fn.Instrs[idx+2].RetSlots == 0 &&
		fn.Instrs[idx+3].Kind == ir.IRJmp &&
		fn.Instrs[idx+3].Label == shape.failLabel
}

func matchesBudgetGuardBefore(
	fn ir.IRFunc,
	chargedIdx int,
	preservedDepth int,
	policy ir.IRPolicy,
	cost int32,
) bool {
	loadStart := chargedIdx
	if preservedDepth > 0 {
		base := -1
		for i := preservedDepth - 1; i >= 0; i-- {
			loadStart--
			if loadStart < 0 {
				return false
			}
			// A restored scratch slot may be cleared immediately. Only a
			// zero store to that same slot is transparent to the budget guard.
			if fn.Instrs[loadStart].Kind == ir.IRStoreLocal {
				if loadStart < 2 || fn.Instrs[loadStart-1].Kind != ir.IRConstI32 ||
					fn.Instrs[loadStart-1].Imm != 0 ||
					fn.Instrs[loadStart-2].Local != fn.Instrs[loadStart].Local {
					return false
				}
				loadStart -= 2
			}
			instr := fn.Instrs[loadStart]
			if i == preservedDepth-1 {
				base = instr.Local - i
			}
			if instr.Kind != ir.IRLoadLocal || instr.Local != base+i ||
				instr.Local == policy.BudgetLocal {
				return false
			}
		}
		storeStart := loadStart - budgetGuardInstrs - preservedDepth
		if storeStart < 0 {
			return false
		}
		for i := 0; i < preservedDepth; i++ {
			instr := fn.Instrs[storeStart+i]
			if instr.Kind != ir.IRStoreLocal || instr.Local != base+preservedDepth-1-i {
				return false
			}
		}
	}
	guardStart := loadStart - budgetGuardInstrs
	return matchesBudgetGuardAt(fn, guardStart, policy, cost)
}

const budgetGuardInstrs = 8

func matchesBudgetGuardAt(fn ir.IRFunc, idx int, policy ir.IRPolicy, cost int32) bool {
	return idx >= 0 &&
		idx+budgetGuardInstrs-1 < len(fn.Instrs) &&
		fn.Instrs[idx].Kind == ir.IRLoadLocal &&
		fn.Instrs[idx].Local == policy.BudgetLocal &&
		fn.Instrs[idx+1].Kind == ir.IRConstI32 &&
		fn.Instrs[idx+1].Imm == cost &&
		fn.Instrs[idx+2].Kind == ir.IRSubI32 &&
		fn.Instrs[idx+3].Kind == ir.IRStoreLocal &&
		fn.Instrs[idx+3].Local == policy.BudgetLocal &&
		fn.Instrs[idx+4].Kind == ir.IRLoadLocal &&
		fn.Instrs[idx+4].Local == policy.BudgetLocal &&
		fn.Instrs[idx+5].Kind == ir.IRConstI32 &&
		fn.Instrs[idx+5].Imm == 0 &&
		fn.Instrs[idx+6].Kind == ir.IRCmpGeI32 &&
		fn.Instrs[idx+7].Kind == ir.IRJmpIfZero &&
		fn.Instrs[idx+7].Label == policy.FailLabel
}

func stackEffect(instr ir.IRInstr) (pop int, push int, known bool) {
	return ir.StackEffect(&instr)
}

func stackEffectAt(instr *ir.IRInstr) (pop int, push int, known bool) {
	return ir.StackEffect(instr)
}
