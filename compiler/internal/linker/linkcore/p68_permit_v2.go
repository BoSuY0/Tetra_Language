package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"sync"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	p68PermitReadyV2 uint8 = 1
	p68PermitUsedV2  uint8 = 2
)

// p68PermitInputV2 is a same-image candidate, not caller-provided authority.
// The production creator must also prove compiler source origin, all six exact
// constructor bodies, startup and scheduler callers, leaves, and every edge.
// Those producers do not yet exist at this linker boundary.
type p68PermitInputV2 struct {
	image             *Result
	provider          *tobj.Object
	query             *tobj.Object
	fullMemory        *tobj.Object
	actorCaller       *tobj.Object
	taskCaller        *tobj.Object
	coordinatorCaller *tobj.Object
	leaves            []*tobj.Object
	finalImage        *RuntimeTrustLinkOutputV1
	taskSources       []*TaskSourceLeafFinalV3
}

// A retained input owns its leaf and source-binding pointer lists. Copying the
// candidate alone would let a caller replace an item through a shared array.
// This snapshot grants no authority and does not create a ready permit.
type p68RetainedPermitInputV2 struct {
	p68PermitInputV2
}

func retainP68PermitInputV2(input p68PermitInputV2) p68RetainedPermitInputV2 {
	input.leaves = append([]*tobj.Object(nil), input.leaves...)
	input.taskSources = append([]*TaskSourceLeafFinalV3(nil), input.taskSources...)
	return p68RetainedPermitInputV2{p68PermitInputV2: input}
}

// p68PermitV2 is deliberately unexported and has no serial form. Its ready
// state cannot be created from the current incomplete production closure.
// When a later closed creator is added, consumeV2 binds it to one unchanged
// image and erases its input references on the first attempt, including failure.
type p68PermitV2 struct {
	noCopy noCopyV1
	mu     sync.Mutex
	state  uint8
	input  p68RetainedPermitInputV2
	digest [32]byte
}

// prepareP68PermitV2 checks the available exact companions and both actual
// validator-query edges. It must remain fail-closed until the compiler and
// linker can provide a constructor-authenticated complete source/role/startup/
// scheduler/leaf closure. No private-root exception or P68 selection calls it.
func prepareP68PermitV2(input p68PermitInputV2) (*p68PermitV2, error) {
	if input.image == nil || input.provider == nil || input.actorCaller == nil ||
		input.taskCaller == nil || input.coordinatorCaller == nil {
		return nil, fmt.Errorf("P68 permit: complete same-image role/caller placement is absent")
	}
	if err := validateP68ExactCompanionsV2(input.query, input.fullMemory); err != nil {
		return nil, err
	}
	if err := validateP68ProviderRoleMetadataV2(input.provider); err != nil {
		return nil, err
	}
	for _, check := range []struct {
		name string
		kind actorprogram.EntryKindV1
	}{
		{"__tetra_actor_program_validate_v2", actorprogram.EntryKindActorV1},
		{"__tetra_task_program_validate_v2", actorprogram.EntryKindTaskV1},
	} {
		role, err := p68UniqueCodeSymbolV2(input.provider, check.name)
		if err != nil {
			return nil, err
		}
		constructed, err := actorprogramrt.BuildValidatorV2(check.kind)
		if err != nil {
			return nil, err
		}
		if err := validateP68ValidatorTemplateV2(input.provider, role, constructed.Code); err != nil {
			return nil, err
		}
		at := uint64(role.Offset) + uint64(constructed.QueryRel32)
		if at > uint64(^uint32(0)) {
			return nil, fmt.Errorf("P68 permit: validator query site overflows TOBJ")
		}
		edge := p68RetainedCallV2{
			source: input.provider, sourceSymbol: check.name, at: uint32(at),
			target:       input.query,
			targetSymbol: runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1,
		}
		if err := validateP68RetainedCallSetV2(
			input.image, input.provider, check.name, []p68RetainedCallV2{edge},
		); err != nil {
			return nil, err
		}
	}
	return prepareTaskAuthorityPermitV3(input)
}

// This exact constructor comparison supplies the instruction-boundary and
// unrelocated-call proof that relocation records cannot supply. It proves
// only the validator body; the complete six-role provider remains unproved.
func validateP68ValidatorTemplateV2(
	provider *tobj.Object,
	role tobj.Symbol,
	constructed []byte,
) error {
	if provider == nil || role.Section != tobj.SymbolSectionCodeV1 ||
		role.Name == "" || len(constructed) == 0 ||
		uint64(role.Offset)+uint64(len(constructed)) > uint64(len(provider.Code)) {
		return fmt.Errorf("P68 permit: validator constructor extent is invalid")
	}
	end := uint64(role.Offset) + uint64(len(constructed))
	ownedEnd := uint64(len(provider.Code))
	for _, other := range provider.Symbols {
		if other.Section != tobj.SymbolSectionCodeV1 || other.Name == role.Name {
			continue
		}
		if other.Offset == role.Offset ||
			(uint64(other.Offset) > uint64(role.Offset) && uint64(other.Offset) < end) {
			return fmt.Errorf("P68 permit: another role starts inside validator Code")
		}
		if uint64(other.Offset) >= end && uint64(other.Offset) < ownedEnd {
			ownedEnd = uint64(other.Offset)
		}
	}
	if !bytes.Equal(provider.Code[int(role.Offset):int(end)], constructed) {
		return fmt.Errorf("P68 permit: validator Code differs from closed constructor")
	}
	if ownedEnd-end > 15 {
		return fmt.Errorf("P68 permit: validator owns excess trailing Code")
	}
	for _, trailing := range provider.Code[int(end):int(ownedEnd)] {
		if trailing != 0x90 {
			return fmt.Errorf("P68 permit: validator has noncanonical trailing Code")
		}
	}
	return nil
}

func validateP68ExactCompanionsV2(query, fullMemory *tobj.Object) error {
	if !isExactMemoryRuntimeV2FullProviderV1(fullMemory) {
		return fmt.Errorf("P68 permit: exact full Memory provider is absent")
	}
	if !isExactP68QueryObjectV2(query) {
		return fmt.Errorf("P68 permit: exact query companion is absent")
	}
	return nil
}

// This pin names the complete canonical TOBJ wire from the deterministic
// private Memory-query constructor. It is object identity, not source origin,
// same-image placement, private-root authority or a ready permit.
const exactP68QueryObjectSHA256V2 = "96124fb0779d981449558e2d3645308" +
	"b0faabc107f50af648e72b902e4df0a99"

func isExactP68QueryObjectV2(query *tobj.Object) bool {
	if query == nil {
		return false
	}
	wire, err := tobj.MarshalObject(query)
	if err != nil {
		return false
	}
	return fmt.Sprintf("%x", sha256.Sum256(wire)) == exactP68QueryObjectSHA256V2
}

// This checks only the six required role declarations. Complete Code bytes,
// local helpers, terminal sentinel, owned edges and origin need the closed
// provider constructor. A matching name or ABI alone never prepares a permit.
func validateP68ProviderRoleMetadataV2(provider *tobj.Object) error {
	if provider == nil || provider.Target != "linux-x64" {
		return fmt.Errorf("P68 permit: native provider object is absent")
	}
	for _, rule := range []struct {
		role    actorprogram.DispatchRoleV3
		name    string
		returns int
	}{
		{actorprogram.DispatchRoleActorTrampolineV3,
			"__tetra_actor_program_entry_trampoline_v2", 1},
		{actorprogram.DispatchRoleTaskTrampolineV3,
			"__tetra_task_program_entry_trampoline_v2", 1},
		{actorprogram.DispatchRoleActorValidatorV3,
			"__tetra_actor_program_validate_v2", 1},
		{actorprogram.DispatchRoleTaskValidatorV3,
			"__tetra_task_program_validate_v2", 1},
		{actorprogram.DispatchRoleFatalV3,
			"__tetra_actor_task_program_dispatch_corrupt_v2", 0},
		{actorprogram.DispatchRoleStartupVerifierV3,
			"__tetra_actor_task_program_startup_verify_v2", 1},
	} {
		symbol, err := p68UniqueCodeSymbolV2(provider, rule.name)
		if err != nil {
			return err
		}
		wantABI, err := actorprogram.DispatchRoleCallABIDigestV3(rule.role)
		if err != nil {
			return err
		}
		if !symbol.HasSignature || symbol.ParamSlots != 0 ||
			symbol.ReturnSlots != rule.returns || !symbol.HasCallABIDigest ||
			symbol.CallABIDigest != wantABI {
			return fmt.Errorf("P68 permit: role %q has a substituted ABI", rule.name)
		}
	}
	return nil
}

func (permit *p68PermitV2) consumeV2(input p68PermitInputV2) error {
	if permit == nil {
		return fmt.Errorf("P68 permit: missing single-use permit")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != p68PermitReadyV2 {
		return fmt.Errorf("P68 permit: permit was already consumed")
	}
	bound, digest := permit.input.p68PermitInputV2, permit.digest
	permit.state = p68PermitUsedV2
	permit.input = p68RetainedPermitInputV2{}
	permit.digest = [32]byte{}
	if !p68SameInputPointersV2(bound, input) {
		return fmt.Errorf("P68 permit: image or object identity changed")
	}
	current, err := p68PermitInputDigestV2(input)
	if err != nil || current != digest {
		return fmt.Errorf("P68 permit: image or object content changed")
	}
	return nil
}

func p68SameInputPointersV2(left, right p68PermitInputV2) bool {
	if left.image != right.image || left.provider != right.provider ||
		left.query != right.query || left.fullMemory != right.fullMemory ||
		left.actorCaller != right.actorCaller || left.taskCaller != right.taskCaller ||
		left.coordinatorCaller != right.coordinatorCaller ||
		left.finalImage != right.finalImage || len(left.leaves) != len(right.leaves) ||
		len(left.taskSources) != len(right.taskSources) {
		return false
	}
	for index := range left.leaves {
		if left.leaves[index] != right.leaves[index] {
			return false
		}
	}
	for index := range left.taskSources {
		if left.taskSources[index] != right.taskSources[index] {
			return false
		}
	}
	return true
}

func p68PermitInputDigestV2(input p68PermitInputV2) ([32]byte, error) {
	if input.image == nil {
		return [32]byte{}, fmt.Errorf("P68 permit: final image is absent")
	}
	// The current Result also retains private trust and BSS maps. Those maps
	// do not have an authenticated canonical wire here, so no current linked
	// image with them can supply a ready permit through this helper.
	if input.image.hasPrivateMemrtRoot || input.image.privateMemrtRootDataOffset != 0 ||
		input.image.objectBSSBases != nil || input.image.runtimeTrustOrdinary != nil {
		return [32]byte{}, fmt.Errorf("P68 permit: private linked-image state is not bound")
	}
	imageWire, err := json.Marshal(input.image)
	if err != nil {
		return [32]byte{}, fmt.Errorf("P68 permit: final image metadata is invalid: %w", err)
	}
	h := sha256.New()
	_, _ = h.Write([]byte("tetra.p68.permit.same-image.linux-x64.v2\x00"))
	p68WriteSizedV2(h, imageWire)
	objects := []*tobj.Object{
		input.provider, input.query, input.fullMemory, input.actorCaller,
		input.taskCaller, input.coordinatorCaller,
	}
	objects = append(objects, input.leaves...)
	for _, object := range objects {
		if object == nil {
			return [32]byte{}, fmt.Errorf("P68 permit: image object is absent")
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return [32]byte{}, fmt.Errorf("P68 permit: image object is invalid: %w", err)
		}
		p68WriteSizedV2(h, wire)
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return digest, nil
}

func p68WriteSizedV2(h hash.Hash, raw []byte) {
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(raw)))
	_, _ = h.Write(size[:])
	_, _ = h.Write(raw)
}
