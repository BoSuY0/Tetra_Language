package actors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// TaskOwnerEdgeKindV3 distinguishes serialized object relocations from the two
// private locator sites that only a retained final-image transaction can bind.
type TaskOwnerEdgeKindV3 uint8

const (
	TaskOwnerEdgeRelocationV3 TaskOwnerEdgeKindV3 = iota + 1
	TaskOwnerEdgeLocatorV3
	TaskOwnerEdgeLocalDirectV3
)

// TaskOwnerEdgeV3 is immutable comparison data for one actual Code edge.
// It is not permission to patch or execute the edge.
type TaskOwnerEdgeV3 struct {
	Role         runtimeabi.TaskOwnerObjectRoleV3
	Kind         TaskOwnerEdgeKindV3
	RelocKind    tobj.RelocKind
	At           uint32
	Target       string
	TargetOffset uint32
	Addend       uint32
}

// TaskOwnerLocatorSiteV3 names an unrelocated Code LEA owned by package A.
type TaskOwnerLocatorSiteV3 struct {
	Role         runtimeabi.TaskOwnerObjectRoleV3
	At           uint32
	Module       string
	ObjectDigest [32]byte
}

type taskOwnerPrivateBSSSiteV3 struct {
	at     uint32
	target uint32
}

// TaskOwnerConstructorInputsV3 retains every deterministic constructor input
// except the scheduler object. Its fields stay private so callers cannot
// replace an object after validation.
type TaskOwnerConstructorInputsV3 struct {
	checked      *semantics.CheckedProgram
	name         string
	identity     *runtimeabi.ActorTaskMemoryIdentityCatalogV2
	bindings     *runtimeabi.MemoryActorChildBindingCatalogV2
	leaf         *TaskOwnedSourceLeafV4
	program      runtimeabi.TaskOwnerProgramBindingV3
	objects      [runtimeabi.TaskOwnerObjectRoleCountV3][]byte
	edges        []TaskOwnerEdgeV3
	locatorSites []TaskOwnerLocatorSiteV3
	privateSites []runtimeabi.TaskOwnerPrivateBindingSiteV3
	seal         [32]byte
}

// TaskOwnerConstructorV3 is a replayable, unselected object closure. It does
// not grant source admission, final-image authority, or terminal success.
type TaskOwnerConstructorV3 struct {
	inputs    *TaskOwnerConstructorInputsV3
	objects   [runtimeabi.TaskOwnerObjectRoleCountV3][]byte
	program   runtimeabi.TaskOwnerProgramBindingV3
	objectSet runtimeabi.TaskOwnerObjectDigestSetV3
	edges     []TaskOwnerEdgeV3
	locators  []TaskOwnerLocatorSiteV3
	private   []runtimeabi.TaskOwnerPrivateBindingSiteV3
	seal      [32]byte
}

type TaskOwnerSectionGeometryV3 struct {
	CodeBytes  uint32
	RDataBytes uint32
	RDataAlign uint32
	DataBytes  uint32
	BSSBytes   uint32
	BSSAlign   uint32
}

type TaskOwnerClosedObjectIdentityV3 struct {
	Role            runtimeabi.TaskOwnerObjectRoleV3
	Target          string
	Module          string
	CompilerVersion string
	Geometry        TaskOwnerSectionGeometryV3
	Digest          [32]byte
}

// TaskOwnerClosedObjectV3 owns one canonical TOBJ wire and its exact parsed
// symbol and relocation tables. Every getter returns a copy.
type TaskOwnerClosedObjectV3 struct {
	identity    TaskOwnerClosedObjectIdentityV3
	wire        []byte
	symbols     []tobj.Symbol
	relocations []tobj.Reloc
	seal        [32]byte
}

// TaskOwnerClosedInventoryV3 is package A's complete pre-link object and edge
// handoff. It is comparison data and does not authorize placement or patching.
type TaskOwnerClosedInventoryV3 struct {
	objects [runtimeabi.TaskOwnerObjectRoleCountV3]TaskOwnerClosedObjectV3
	edges   []TaskOwnerEdgeV3
	private []runtimeabi.TaskOwnerPrivateBindingSiteV3
	seal    [32]byte
}

var taskOwnerIntegratedDigestOffsetsV3 = [...]int{
	96_897, 96_923, 96_949, 96_975,
	100_484, 100_510, 100_536, 100_562,
	113_279, 113_305, 113_331, 113_357,
	117_767, 117_793, 117_819, 117_845,
}

var taskOwnerQueryDigestOffsetsV3 = [...]int{3_429, 3_455, 3_481, 3_507}

// BuildTaskOwnerMemoryProviderV3 makes the bounded provider transformation.
// The four complete integrated-identity literals change, and one named slot
// retains the provider's real page-aligned process-root pointer for successor
// owner and maintenance readers. Final placement remains package C's proof.
func BuildTaskOwnerMemoryProviderV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (*tobj.Object, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || leaf.SuccessorDigest == ([32]byte{}) {
		return nil, fmt.Errorf("Task owner constructor v3: successor Memory identity is absent")
	}
	parent, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(
		runtimeabi.TaskOwnerRuntimeHandleV3,
	)
	if !ok || parent == ([32]byte{}) || parent == leaf.SuccessorDigest {
		return nil, fmt.Errorf("Task owner constructor v3: predecessor Memory identity differs")
	}
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return nil, err
	}
	fragment, err := memrt.BuildLinuxX64ActorChildExternalUnselectedFragmentV1()
	if err != nil {
		return nil, err
	}
	// Reuse the pinned successor constructor as the canonical-source check. The
	// package-A provider keeps the full provider's lifecycle BSS, so its child
	// entries can share that exact authority instead of retaining privileged
	// sites for a later trusted-unit linker.
	if _, err := trustedunits.BuildRuntimeTrustedActorChildProviderCandidateV3(
		full,
		fragment,
	); err != nil {
		return nil, err
	}
	object, err := taskOwnerAppendChildProviderV3(full, fragment)
	if err != nil {
		return nil, err
	}
	if err := taskOwnerReplaceAllIntegratedDigestsV4(
		object.Code,
		parent,
		leaf.SuccessorDigest,
	); err != nil {
		return nil, err
	}
	rootCount := 0
	ledgerCount := 0
	for _, symbol := range object.Symbols {
		switch symbol.Name {
		case runtimeabi.MemoryActorChildRootSlotV1Symbol:
			rootCount++
			if symbol.Section != tobj.SymbolSectionDataV1 ||
				uint64(symbol.Offset)+8 > uint64(len(object.Data)) {
				return nil, fmt.Errorf("Task owner constructor v3: provider root slot differs")
			}
		case runtimeabi.TaskOwnerChildLedgerV3Symbol:
			ledgerCount++
			if symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset%64 != 0 ||
				uint64(symbol.Offset)+runtimeabi.MemoryActorChildLedgerBytesV1 >
					uint64(len(object.Data)) {
				return nil, fmt.Errorf("Task owner constructor v3: child ledger differs")
			}
		}
	}
	if rootCount != 1 || ledgerCount != 1 || object.BSSBytes != full.BSSBytes ||
		object.BSSAlign != full.BSSAlign {
		return nil, fmt.Errorf(
			"Task owner constructor v3: provider private storage cardinality differs",
		)
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Task owner constructor v3: transformed provider: %w", err)
	}
	return object, nil
}

func taskOwnerAppendChildProviderV3(
	full, fragment *tobj.Object,
) (*tobj.Object, error) {
	object, err := taskOwnerCloneObjectV3(full)
	if err != nil {
		return nil, err
	}
	if fragment == nil || fragment.Target != object.Target || len(fragment.Code) == 0 ||
		len(fragment.Data) != runtimeabi.MemoryActorChildLedgerBytesV1 ||
		fragment.BSSBytes != object.BSSBytes || fragment.BSSAlign != object.BSSAlign {
		return nil, fmt.Errorf("Task owner constructor v3: child provider source differs")
	}
	for _, name := range []string{
		runtimeabi.MemoryActorChildRootSlotV1Symbol,
		runtimeabi.TaskOwnerChildLedgerV3Symbol,
	} {
		for _, symbol := range object.Symbols {
			if symbol.Name == name {
				return nil, fmt.Errorf(
					"Task owner constructor v3: provider symbol %q is duplicated",
					name,
				)
			}
		}
	}
	for len(object.Data)%8 != 0 {
		object.Data = append(object.Data, 0)
	}
	rootSlot := uint32(len(object.Data))
	object.Data = append(object.Data, make([]byte, 8)...)
	for len(object.Data)%64 != 0 {
		object.Data = append(object.Data, 0)
	}
	ledgerBase := uint32(len(object.Data))
	object.Data = append(object.Data, fragment.Data...)
	for len(object.Code)%16 != 0 {
		object.Code = append(object.Code, 0x90)
	}
	codeBase := uint32(len(object.Code))
	if uint64(codeBase)+uint64(len(fragment.Code)) > math.MaxUint32 {
		return nil, fmt.Errorf("Task owner constructor v3: child Code exceeds uint32")
	}
	object.Code = append(object.Code, fragment.Code...)
	object.Symbols = append(object.Symbols,
		tobj.Symbol{
			Name:    runtimeabi.MemoryActorChildRootSlotV1Symbol,
			Section: tobj.SymbolSectionDataV1, Offset: rootSlot,
		},
		tobj.Symbol{
			Name:    runtimeabi.TaskOwnerChildLedgerV3Symbol,
			Section: tobj.SymbolSectionDataV1, Offset: ledgerBase,
		},
	)
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDataAbs64, At: rootSlot,
	})
	for _, source := range fragment.Symbols {
		for _, existing := range object.Symbols {
			if existing.Name == source.Name {
				return nil, fmt.Errorf(
					"Task owner constructor v3: child symbol %q is duplicated",
					source.Name,
				)
			}
		}
		source.Offset += codeBase
		source.HasCallABIDigest = true
		source.CallABIDigest = taskOwnerMemoryCallABIDigestV3(source)
		object.Symbols = append(object.Symbols, source)
	}
	var rootRelocs, ledgerRelocs, lifecycleRelocs, hashRelocs int
	for _, source := range fragment.Relocs {
		source.At += codeBase
		switch {
		case source.Kind == tobj.RelocDataDisp32 &&
			source.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol &&
			source.Addend == 0:
			rootRelocs++
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" &&
			source.Addend == 0:
			ledgerRelocs++
			source.Name = runtimeabi.TaskOwnerChildLedgerV3Symbol
		case source.Kind == tobj.RelocBSSDisp32 && source.Name == "" &&
			source.Addend == 0:
			lifecycleRelocs++
		case source.Kind == tobj.RelocCallRel32 &&
			source.Name == "__tetra_memrt_sha256_v1" && source.Addend == 0:
			hashRelocs++
		default:
			return nil, fmt.Errorf(
				"Task owner constructor v3: child relocation differs: kind=%d name=%q addend=%d",
				source.Kind,
				source.Name,
				source.Addend,
			)
		}
		object.Relocs = append(object.Relocs, source)
	}
	if rootRelocs != 7 || ledgerRelocs != 7 || lifecycleRelocs != 16 || hashRelocs != 2 {
		return nil, fmt.Errorf(
			"Task owner constructor v3: child relocation inventory differs: %d/%d/%d/%d",
			rootRelocs,
			ledgerRelocs,
			lifecycleRelocs,
			hashRelocs,
		)
	}
	object.CompilerVersion = "tetra-task-owner-memory-provider-v3"
	return object, nil
}

func taskOwnerMemoryCallABIDigestV3(symbol tobj.Symbol) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf(
		"schema=tetra.runtime-trusted.memrt-sysv-call-abi.v1\n"+
			"target=linux-x64\n"+
			"name=%s\n"+
			"param_slots=%d\n"+
			"return_slots=%d\n"+
			"calling_convention=sysv-amd64\n",
		symbol.Name,
		symbol.ParamSlots,
		symbol.ReturnSlots,
	)))
}

func taskOwnerReplaceAllIntegratedDigestsV4(
	code []byte,
	parent, successor [32]byte,
) error {
	counts := [4]int{}
	for word := 0; word < 4; word++ {
		pattern := append([]byte{0x48, 0xba}, parent[word*8:word*8+8]...)
		for start := 0; start < len(code); {
			found := bytes.Index(code[start:], pattern)
			if found < 0 {
				break
			}
			field := start + found + 2
			copy(code[field:field+8], successor[word*8:word*8+8])
			counts[word]++
			start = field + 8
		}
	}
	if counts[0] < 4 || counts[1] != counts[0] || counts[2] != counts[0] ||
		counts[3] != counts[0] {
		return fmt.Errorf(
			"Task owner constructor v3: successor integrated digest cardinality differs: %v",
			counts,
		)
	}
	return nil
}

// BuildTaskOwnerPrivateQueryV3 binds the same successor identity into the one
// exact private query and gives that entry the package-A endpoint contract.
func BuildTaskOwnerPrivateQueryV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (*tobj.Object, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || leaf.SuccessorDigest == ([32]byte{}) {
		return nil, fmt.Errorf("Task owner constructor v3: successor query identity is absent")
	}
	parent, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(
		runtimeabi.TaskOwnerRuntimeHandleV3,
	)
	if !ok || parent == ([32]byte{}) {
		return nil, fmt.Errorf("Task owner constructor v3: query predecessor identity is absent")
	}
	source, err := memrt.BuildLinuxX64ActorBindingQueryObject()
	if err != nil {
		return nil, err
	}
	object, err := taskOwnerCloneObjectV3(source)
	if err != nil {
		return nil, err
	}
	if err := taskOwnerReplaceIntegratedDigestV3(
		object.Code,
		parent,
		leaf.SuccessorDigest,
		taskOwnerQueryDigestOffsetsV3[:],
	); err != nil {
		return nil, err
	}
	if err := taskOwnerTransformRootLoadsV3(object, 1); err != nil {
		return nil, err
	}
	endpoint, ok := taskOwnerEndpointV3(runtimeabi.TaskOwnerPrivateQueryV3Symbol)
	if !ok || len(object.Symbols) != 1 {
		return nil, fmt.Errorf("Task owner constructor v3: exact query endpoint is absent")
	}
	symbol := &object.Symbols[0]
	if symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset != 0 ||
		!symbol.HasSignature || symbol.ParamSlots != int(endpoint.ParamSlots) ||
		symbol.ReturnSlots != int(endpoint.ReturnSlots) {
		return nil, fmt.Errorf("Task owner constructor v3: query physical ABI differs")
	}
	symbol.Name = endpoint.Name
	symbol.HasContractDigest = true
	symbol.ContractDigest = endpoint.ContractDigest
	symbol.HasCallABIDigest = true
	symbol.CallABIDigest = endpoint.PhysicalDigest
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Task owner constructor v3: transformed query: %w", err)
	}
	return object, nil
}

func taskOwnerReplaceIntegratedDigestV3(
	code []byte,
	parent, successor [32]byte,
	wordOffsets []int,
) error {
	if len(wordOffsets)%4 != 0 || len(wordOffsets) == 0 {
		return fmt.Errorf("Task owner constructor v3: closed digest-site inventory differs")
	}
	wantOccurrences := len(wordOffsets) / 4
	seen := [4]int{}
	approved := make(map[int]bool, len(wordOffsets))
	for index, offset := range wordOffsets {
		word := index % 4
		if offset < 2 || offset+8 > len(code) || code[offset-2] != 0x48 ||
			code[offset-1] != 0xba ||
			!bytes.Equal(code[offset:offset+8], parent[word*8:word*8+8]) {
			return fmt.Errorf("Task owner constructor v3: integrated digest site %d differs", offset)
		}
		approved[offset] = true
		seen[word]++
		copy(code[offset:offset+8], successor[word*8:word*8+8])
	}
	for word := 0; word < 4; word++ {
		pattern := append([]byte{0x48, 0xba}, parent[word*8:word*8+8]...)
		for start := 0; ; {
			found := bytes.Index(code[start:], pattern)
			if found < 0 {
				break
			}
			field := start + found + 2
			if !approved[field] {
				return fmt.Errorf(
					"Task owner constructor v3: unrecorded integrated digest site %d",
					field,
				)
			}
			start = field + 8
		}
		if seen[word] != wantOccurrences {
			return fmt.Errorf("Task owner constructor v3: integrated digest cardinality differs")
		}
	}
	return nil
}

// BuildTaskOwnerConstructorInputsV3 closes the source, Memory, Kernel, owner,
// ticket, protected-caller, locator, and maintenance objects before a scheduler
// can be accepted.
func BuildTaskOwnerConstructorInputsV3(
	checked *semantics.CheckedProgram,
	name string,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*TaskOwnerConstructorInputsV3, error) {
	if checked == nil || name == "" {
		return nil, fmt.Errorf("Task owner constructor v3: checked source is absent")
	}
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return nil, err
	}
	leaf, err := BuildTaskOwnedSourceLeafV4(checked, name)
	if err != nil {
		return nil, err
	}
	program, err := BuildTaskOwnerProgramBindingFromLeafV4(leaf)
	if err != nil {
		return nil, err
	}
	input := &TaskOwnerConstructorInputsV3{
		checked:  checked,
		name:     name,
		identity: identity,
		bindings: bindings,
		leaf:     leaf,
		program:  program,
	}
	provider, err := BuildTaskOwnerMemoryProviderV3(identity)
	if err != nil {
		return nil, err
	}
	query, err := BuildTaskOwnerPrivateQueryV3(identity)
	if err != nil {
		return nil, err
	}
	ownerExtension, err := memrt.BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	ownerExtension, ownerLifecycleSites, err := taskOwnerTransformOwnerLifecycleV3(
		ownerExtension,
		provider,
	)
	if err != nil {
		return nil, err
	}
	kernel, err := execkernel.BuildLinuxX64ObjectsV1(nil)
	if err != nil || len(kernel) != 2 {
		return nil, fmt.Errorf("Task owner constructor v3: exact Kernel pair is absent: %v", err)
	}
	owner, err := trustedunits.BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		return nil, err
	}
	ticket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		return nil, err
	}
	caller, callerLocator, callerEdges, err := buildTaskOwnerProtectedCallerV3(program)
	if err != nil {
		return nil, err
	}
	source, err := leaf.ObjectV4()
	if err != nil {
		return nil, err
	}
	locator, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		return nil, err
	}
	maintenance, err := memrt.BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		return nil, err
	}
	maintenance, err = taskOwnerTransformMaintenanceV3(maintenance)
	if err != nil {
		return nil, err
	}
	base := map[runtimeabi.TaskOwnerObjectRoleV3]*tobj.Object{
		runtimeabi.TaskOwnerObjectMemoryProviderV3:       provider,
		runtimeabi.TaskOwnerObjectPrivateQueryV3:         query,
		runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3: ownerExtension,
		runtimeabi.TaskOwnerObjectKernelCoreV3:           kernel[0],
		runtimeabi.TaskOwnerObjectKernelNativeIOV3:       kernel[1],
		runtimeabi.TaskOwnerObjectRuntimeOwnerV3:         owner,
		runtimeabi.TaskOwnerObjectTicketArenaV3:          ticket,
		runtimeabi.TaskOwnerObjectProtectedCallerV3:      caller,
		runtimeabi.TaskOwnerObjectSourceLeafV3:           source,
		runtimeabi.TaskOwnerObjectLocatorPageV3:          locator,
		runtimeabi.TaskOwnerObjectMaintenanceV3:          maintenance,
	}
	for role, object := range base {
		wire, marshalErr := tobj.MarshalObject(object)
		if marshalErr != nil {
			return nil, fmt.Errorf("Task owner constructor v3: role %d: %w", role, marshalErr)
		}
		input.objects[role-1] = wire
	}
	providerDigest := taskOwnerObjectDigestV3(provider)
	ownerExtensionDigest := taskOwnerObjectDigestV3(ownerExtension)
	for _, site := range ownerLifecycleSites {
		input.privateSites = append(input.privateSites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
			Kind:               runtimeabi.TaskOwnerPrivateProviderBSSV3,
			SourceRole:         runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3,
			SourceOffset:       site.at,
			TargetRole:         runtimeabi.TaskOwnerObjectMemoryProviderV3,
			TargetOffset:       site.target,
			TargetModule:       provider.Module,
			SourceObjectDigest: ownerExtensionDigest,
			TargetObjectDigest: providerDigest,
		})
	}
	input.edges = append(input.edges, callerEdges...)
	for role, object := range base {
		input.edges = append(input.edges, taskOwnerRelocationEdgesV3(role, object)...)
	}
	sourceLocator := leaf.LocatorSiteV4()
	input.locatorSites = []TaskOwnerLocatorSiteV3{
		{
			Role:         runtimeabi.TaskOwnerObjectProtectedCallerV3,
			At:           callerLocator,
			Module:       actorprogramrt.StartupLocatorPageModuleV2,
			ObjectDigest: taskOwnerObjectDigestV3(locator),
		},
		{
			Role:         runtimeabi.TaskOwnerObjectSourceLeafV3,
			At:           sourceLocator.At,
			Module:       sourceLocator.Module,
			ObjectDigest: sourceLocator.ObjectDigest,
		},
	}
	locatorDigest := taskOwnerObjectDigestV3(locator)
	for _, site := range input.locatorSites {
		sourceObject, sourceErr := tobj.ParseObject(input.objects[site.Role-1])
		if sourceErr != nil {
			return nil, sourceErr
		}
		input.privateSites = append(input.privateSites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
			Kind:               runtimeabi.TaskOwnerPrivateLocatorV3,
			SourceRole:         site.Role,
			SourceOffset:       site.At,
			TargetRole:         runtimeabi.TaskOwnerObjectLocatorPageV3,
			TargetModule:       site.Module,
			SourceObjectDigest: taskOwnerObjectDigestV3(sourceObject),
			TargetObjectDigest: locatorDigest,
		})
	}
	for _, site := range input.locatorSites {
		input.edges = append(input.edges, TaskOwnerEdgeV3{
			Role:   site.Role,
			Kind:   TaskOwnerEdgeLocatorV3,
			At:     site.At,
			Target: site.Module,
		})
	}
	taskOwnerSortEdgesV3(input.edges)
	input.seal, err = taskOwnerInputsSealV3(input)
	if err != nil {
		return nil, err
	}
	return input, nil
}

// BuildTaskOwnerProgramBindingFromLeafV3 extracts the complete one-row P61
// input set from the actual source object.
func BuildTaskOwnerProgramBindingFromLeafV3(
	leaf *TaskOwnedSourceLeafV3,
) (runtimeabi.TaskOwnerProgramBindingV3, error) {
	var absent runtimeabi.TaskOwnerProgramBindingV3
	if leaf == nil {
		return absent, fmt.Errorf("Task owner constructor v3: source leaf is absent")
	}
	object, err := leaf.ObjectV3()
	if err != nil {
		return absent, err
	}
	return buildTaskOwnerProgramBindingV3(
		object,
		leaf.RelocationManifestDigestV3(),
		leaf.LocatorSiteV3().ObjectDigest,
	)
}

// BuildTaskOwnerProgramBindingFromLeafV4 retains the same P61 row contract and
// binds the successor's changed Code, relocation inventory, and replay digest.
func BuildTaskOwnerProgramBindingFromLeafV4(
	leaf *TaskOwnedSourceLeafV4,
) (runtimeabi.TaskOwnerProgramBindingV3, error) {
	var absent runtimeabi.TaskOwnerProgramBindingV3
	if leaf == nil {
		return absent, fmt.Errorf("Task owner constructor v3: source leaf v4 is absent")
	}
	object, err := leaf.ObjectV4()
	if err != nil {
		return absent, err
	}
	return buildTaskOwnerProgramBindingV3(
		object,
		leaf.RelocationManifestDigestV4(),
		leaf.LocatorSiteV4().ObjectDigest,
	)
}

func buildTaskOwnerProgramBindingV3(
	object *tobj.Object,
	manifest [32]byte,
	locator [32]byte,
) (runtimeabi.TaskOwnerProgramBindingV3, error) {
	var absent runtimeabi.TaskOwnerProgramBindingV3
	if len(object.Symbols) != 1 || len(object.RData) < actorprogram.HeaderBytesV1 {
		return absent, fmt.Errorf("Task owner constructor v3: exact source object is absent")
	}
	rowCount := binary.LittleEndian.Uint32(object.RData[20:24])
	registryBytes64 := uint64(actorprogram.HeaderBytesV1) +
		uint64(rowCount)*uint64(actorprogram.RowBytesV1)
	if rowCount != 1 || registryBytes64 != 576 || registryBytes64 > uint64(len(object.RData)) {
		return absent, fmt.Errorf("Task owner constructor v3: complete single-row registry differs")
	}
	registryBytes := int(registryBytes64)
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(object.RData[:registryBytes])
	if err != nil || len(registry.Rows) != 1 {
		return absent, fmt.Errorf("Task owner constructor v3: source registry: %v", err)
	}
	row := registry.Rows[0]
	if row.Kind != actorprogram.EntryKindTaskV1 || row.EntryID != actorprogram.FirstEntryIDV1 ||
		object.Symbols[0].Name == "" {
		return absent, fmt.Errorf("Task owner constructor v3: Task row identity differs")
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return absent, err
	}
	input := runtimeabi.TaskOwnerProgramInputV3{
		EntrySymbol:             object.Symbols[0].Name,
		ProgramID:               row.EntryID,
		PayloadLogicalBytes:     0,
		PayloadDescriptorDigest: row.StateOrPayloadDescriptorDigest,
		ResultDescriptorDigest:  row.TaskResultDescriptorDigest,
		TransferPlanDigest:      row.TaskResultTransferPlanDigest,
		ProgramRowDigest:        row.RowDigest,
		RegistryDigest:          registry.Header.RegistryDigest,
		SourceObjectDigest:      sha256.Sum256(wire),
		SourceCodeDigest:        sha256.Sum256(object.Code),
		SourceManifestDigest:    manifest,
		LocatorObjectDigest:     locator,
	}
	return runtimeabi.BuildTaskOwnerProgramBindingV3(input)
}

func (input *TaskOwnerConstructorInputsV3) ProgramBindingV3() runtimeabi.TaskOwnerProgramBindingV3 {
	if input == nil {
		return runtimeabi.TaskOwnerProgramBindingV3{}
	}
	return input.program
}

func (input *TaskOwnerConstructorInputsV3) ObjectV3(
	role runtimeabi.TaskOwnerObjectRoleV3,
) (*tobj.Object, error) {
	if input == nil || role == 0 || role >= runtimeabi.TaskOwnerObjectRoleLimitV3 ||
		role == runtimeabi.TaskOwnerObjectSchedulerV3 || len(input.objects[role-1]) == 0 {
		return nil, fmt.Errorf("Task owner constructor v3: input role %d is absent", role)
	}
	return tobj.ParseObject(append([]byte(nil), input.objects[role-1]...))
}

func (input *TaskOwnerConstructorInputsV3) IdentityDigestV3() [32]byte {
	if input == nil || input.identity == nil {
		return [32]byte{}
	}
	return input.identity.DigestV2()
}

func (input *TaskOwnerConstructorInputsV3) ChildBindingDigestV3() [32]byte {
	if input == nil || input.bindings == nil {
		return [32]byte{}
	}
	return input.bindings.DigestV2()
}

func (input *TaskOwnerConstructorInputsV3) IntegratedRuntimeDigestV3() [32]byte {
	if input == nil || input.identity == nil {
		return [32]byte{}
	}
	leaf, ok := input.identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok {
		return [32]byte{}
	}
	return leaf.SuccessorDigest
}

// BuildTaskOwnerConstructorV3 completes the object set with one scheduler.
// The scheduler is checked independently by its complete endpoint inventory,
// private-state geometry, program digest, and relocation closure.
func BuildTaskOwnerConstructorV3(
	input *TaskOwnerConstructorInputsV3,
	scheduler *tobj.Object,
) (*TaskOwnerConstructorV3, error) {
	if err := validateTaskOwnerInputsV3(input); err != nil {
		return nil, err
	}
	if err := validateTaskOwnerSchedulerObjectV3(scheduler, input.program); err != nil {
		return nil, err
	}
	schedulerWire, err := tobj.MarshalObject(scheduler)
	if err != nil {
		return nil, err
	}
	result := &TaskOwnerConstructorV3{
		inputs:   input,
		objects:  input.objects,
		program:  input.program,
		edges:    append([]TaskOwnerEdgeV3(nil), input.edges...),
		locators: append([]TaskOwnerLocatorSiteV3(nil), input.locatorSites...),
		private:  append([]runtimeabi.TaskOwnerPrivateBindingSiteV3(nil), input.privateSites...),
	}
	result.objects[runtimeabi.TaskOwnerObjectSchedulerV3-1] = append(
		[]byte(nil), schedulerWire...,
	)
	result.edges = append(
		result.edges,
		taskOwnerRelocationEdgesV3(runtimeabi.TaskOwnerObjectSchedulerV3, scheduler)...,
	)
	private, locator, err := taskOwnerSchedulerPrivateSitesV3(scheduler)
	if err != nil {
		return nil, err
	}
	result.locators = append(result.locators, locator)
	result.edges = append(result.edges, TaskOwnerEdgeV3{
		Role:   runtimeabi.TaskOwnerObjectSchedulerV3,
		Kind:   TaskOwnerEdgeLocatorV3,
		At:     locator.At,
		Target: locator.Module,
	})
	schedulerDigest := sha256.Sum256(schedulerWire)
	locatorDigest := sha256.Sum256(result.objects[runtimeabi.TaskOwnerObjectLocatorPageV3-1])
	result.private = append(result.private,
		runtimeabi.TaskOwnerPrivateBindingSiteV3{
			Kind:               runtimeabi.TaskOwnerPrivateLocatorV3,
			SourceRole:         runtimeabi.TaskOwnerObjectSchedulerV3,
			SourceOffset:       private.locator,
			TargetRole:         runtimeabi.TaskOwnerObjectLocatorPageV3,
			TargetModule:       locator.Module,
			SourceObjectDigest: schedulerDigest,
			TargetObjectDigest: locatorDigest,
		},
	)
	source, err := result.ObjectV3(runtimeabi.TaskOwnerObjectSourceLeafV3)
	if err != nil {
		return nil, err
	}
	result.private = append(result.private, runtimeabi.TaskOwnerPrivateBindingSiteV3{
		Kind:               runtimeabi.TaskOwnerPrivateSourceRegistryV4,
		SourceRole:         runtimeabi.TaskOwnerObjectSchedulerV3,
		SourceOffset:       private.sourceRegistry,
		TargetRole:         runtimeabi.TaskOwnerObjectSourceLeafV3,
		TargetModule:       source.Module,
		SourceObjectDigest: schedulerDigest,
		TargetObjectDigest: taskOwnerObjectDigestV3(source),
	})
	owner, err := result.ObjectV3(runtimeabi.TaskOwnerObjectRuntimeOwnerV3)
	if err != nil {
		return nil, err
	}
	gate, err := trustedunits.ActorRuntimeOwnerNativeEntryGateV3(input.identity)
	if err != nil {
		return nil, err
	}
	result.private = append(result.private, runtimeabi.TaskOwnerPrivateBindingSiteV3{
		Kind:               runtimeabi.TaskOwnerPrivateReturnGateV3,
		SourceRole:         runtimeabi.TaskOwnerObjectRuntimeOwnerV3,
		SourceOffset:       gate.DisplacementOffset,
		TargetRole:         runtimeabi.TaskOwnerObjectSchedulerV3,
		TargetOffset:       private.ownerReturn,
		TargetModule:       scheduler.Module,
		SourceObjectDigest: taskOwnerObjectDigestV3(owner),
		TargetObjectDigest: schedulerDigest,
	})
	taskOwnerSortEdgesV3(result.edges)
	var digests [runtimeabi.TaskOwnerObjectRoleCountV3][32]byte
	for index, wire := range result.objects {
		if len(wire) == 0 {
			return nil, fmt.Errorf("Task owner constructor v3: role %d is absent", index+1)
		}
		digests[index] = sha256.Sum256(wire)
	}
	edgeDigest, err := taskOwnerEdgeDigestV3(result.edges, result.locators, result.private)
	if err != nil {
		return nil, err
	}
	result.objectSet, err = runtimeabi.BuildTaskOwnerObjectDigestSetV3(
		digests,
		result.program,
		input.identity.DigestV2(),
		input.bindings.DigestV2(),
		edgeDigest,
	)
	if err != nil {
		return nil, err
	}
	result.seal = taskOwnerConstructorSealV3(result)
	return result, nil
}

func (constructor *TaskOwnerConstructorV3) ObjectV3(
	role runtimeabi.TaskOwnerObjectRoleV3,
) (*tobj.Object, error) {
	if constructor == nil || role == 0 || role >= runtimeabi.TaskOwnerObjectRoleLimitV3 {
		return nil, fmt.Errorf("Task owner constructor v3: role %d is absent", role)
	}
	wire := constructor.objects[role-1]
	if len(wire) == 0 {
		return nil, fmt.Errorf("Task owner constructor v3: role %d is absent", role)
	}
	return tobj.ParseObject(append([]byte(nil), wire...))
}

func (constructor *TaskOwnerConstructorV3) ClosedInventoryV3() (
	TaskOwnerClosedInventoryV3,
	error,
) {
	var result TaskOwnerClosedInventoryV3
	if constructor == nil || constructor.seal != taskOwnerConstructorSealV3(constructor) {
		return result, fmt.Errorf("Task owner constructor v3: closed inventory is absent")
	}
	for index, wire := range constructor.objects {
		object, err := tobj.ParseObject(wire)
		if err != nil {
			return TaskOwnerClosedInventoryV3{}, err
		}
		if len(object.Code) > math.MaxUint32 || len(object.RData) > math.MaxUint32 ||
			len(object.Data) > math.MaxUint32 {
			return TaskOwnerClosedInventoryV3{}, fmt.Errorf(
				"Task owner constructor v3: role %d section exceeds uint32",
				index+1,
			)
		}
		closed := TaskOwnerClosedObjectV3{
			identity: TaskOwnerClosedObjectIdentityV3{
				Role:            runtimeabi.TaskOwnerObjectRoleV3(index + 1),
				Target:          object.Target,
				Module:          object.Module,
				CompilerVersion: object.CompilerVersion,
				Geometry: TaskOwnerSectionGeometryV3{
					CodeBytes: uint32(len(object.Code)), RDataBytes: uint32(len(object.RData)),
					RDataAlign: object.RDataAlign, DataBytes: uint32(len(object.Data)),
					BSSBytes: object.BSSBytes, BSSAlign: object.BSSAlign,
				},
				Digest: sha256.Sum256(wire),
			},
			wire:        append([]byte(nil), wire...),
			symbols:     append([]tobj.Symbol(nil), object.Symbols...),
			relocations: append([]tobj.Reloc(nil), object.Relocs...),
		}
		closed.seal = taskOwnerClosedObjectSealV3(closed)
		result.objects[index] = closed
	}
	result.edges = append([]TaskOwnerEdgeV3(nil), constructor.edges...)
	result.private = append(
		[]runtimeabi.TaskOwnerPrivateBindingSiteV3(nil),
		constructor.private...,
	)
	result.seal = taskOwnerClosedInventorySealV3(result)
	return result, nil
}

func (object TaskOwnerClosedObjectV3) IdentityV3() TaskOwnerClosedObjectIdentityV3 {
	if object.seal != taskOwnerClosedObjectSealV3(object) {
		return TaskOwnerClosedObjectIdentityV3{}
	}
	return object.identity
}

func (object TaskOwnerClosedObjectV3) CanonicalBytesV3() []byte {
	if object.seal != taskOwnerClosedObjectSealV3(object) {
		return nil
	}
	return append([]byte(nil), object.wire...)
}

func (object TaskOwnerClosedObjectV3) SymbolsV3() []tobj.Symbol {
	if object.seal != taskOwnerClosedObjectSealV3(object) {
		return nil
	}
	return append([]tobj.Symbol(nil), object.symbols...)
}

func (object TaskOwnerClosedObjectV3) RelocationsV3() []tobj.Reloc {
	if object.seal != taskOwnerClosedObjectSealV3(object) {
		return nil
	}
	return append([]tobj.Reloc(nil), object.relocations...)
}

func (inventory TaskOwnerClosedInventoryV3) ObjectV3(
	role runtimeabi.TaskOwnerObjectRoleV3,
) (TaskOwnerClosedObjectV3, bool) {
	if inventory.seal != taskOwnerClosedInventorySealV3(inventory) || role == 0 ||
		role >= runtimeabi.TaskOwnerObjectRoleLimitV3 {
		return TaskOwnerClosedObjectV3{}, false
	}
	return inventory.objects[role-1], true
}

func (inventory TaskOwnerClosedInventoryV3) EdgesV3() []TaskOwnerEdgeV3 {
	if inventory.seal != taskOwnerClosedInventorySealV3(inventory) {
		return nil
	}
	return append([]TaskOwnerEdgeV3(nil), inventory.edges...)
}

func (v TaskOwnerClosedInventoryV3) PrivateBindingsV3() []runtimeabi.TaskOwnerPrivateBindingSiteV3 {
	if v.seal != taskOwnerClosedInventorySealV3(v) {
		return nil
	}
	return append([]runtimeabi.TaskOwnerPrivateBindingSiteV3(nil), v.private...)
}

func (inventory TaskOwnerClosedInventoryV3) DigestV3() [32]byte {
	if inventory.seal != taskOwnerClosedInventorySealV3(inventory) {
		return [32]byte{}
	}
	return inventory.seal
}

func taskOwnerClosedObjectSealV3(object TaskOwnerClosedObjectV3) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.closed-object.v3\x00"))
	metadata, err := json.Marshal(struct {
		Identity    TaskOwnerClosedObjectIdentityV3
		Symbols     []tobj.Symbol
		Relocations []tobj.Reloc
	}{object.identity, object.symbols, object.relocations})
	if err != nil {
		return [32]byte{}
	}
	h.Write(metadata)
	h.Write(object.wire)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerClosedInventorySealV3(inventory TaskOwnerClosedInventoryV3) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.closed-inventory.v3\x00"))
	for _, object := range inventory.objects {
		h.Write(object.seal[:])
	}
	edges, err := taskOwnerEdgeDigestV3(inventory.edges, nil, inventory.private)
	if err != nil {
		return [32]byte{}
	}
	h.Write(edges[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func (constructor *TaskOwnerConstructorV3) ObjectSetV3() runtimeabi.TaskOwnerObjectDigestSetV3 {
	if constructor == nil {
		return runtimeabi.TaskOwnerObjectDigestSetV3{}
	}
	return constructor.objectSet
}

func (constructor *TaskOwnerConstructorV3) ProgramBindingV3() runtimeabi.TaskOwnerProgramBindingV3 {
	if constructor == nil {
		return runtimeabi.TaskOwnerProgramBindingV3{}
	}
	return constructor.program
}

func (constructor *TaskOwnerConstructorV3) EdgesV3() []TaskOwnerEdgeV3 {
	if constructor == nil {
		return nil
	}
	return append([]TaskOwnerEdgeV3(nil), constructor.edges...)
}

func (constructor *TaskOwnerConstructorV3) LocatorSitesV3() []TaskOwnerLocatorSiteV3 {
	if constructor == nil {
		return nil
	}
	return append([]TaskOwnerLocatorSiteV3(nil), constructor.locators...)
}

func (
	constructor *TaskOwnerConstructorV3,
) PrivateBindingSitesV3() []runtimeabi.TaskOwnerPrivateBindingSiteV3 {
	if constructor == nil {
		return nil
	}
	return append([]runtimeabi.TaskOwnerPrivateBindingSiteV3(nil), constructor.private...)
}

// VerifyReplayV3 reconstructs every package-A input and compares the scheduler
// bytes too. Replay remains comparison evidence, not compiler-origin authority.
func (constructor *TaskOwnerConstructorV3) VerifyReplayV3(
	checked *semantics.CheckedProgram,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if constructor == nil {
		return fmt.Errorf("Task owner constructor v3: artifact is absent")
	}
	scheduler, err := constructor.ObjectV3(runtimeabi.TaskOwnerObjectSchedulerV3)
	if err != nil {
		return err
	}
	inputs, err := BuildTaskOwnerConstructorInputsV3(
		checked,
		constructor.inputs.name,
		identity,
		bindings,
	)
	if err != nil {
		return err
	}
	want, err := BuildTaskOwnerConstructorV3(inputs, scheduler)
	if err != nil {
		return err
	}
	if constructor.seal != taskOwnerConstructorSealV3(constructor) ||
		want.seal != constructor.seal ||
		!reflect.DeepEqual(want.objects, constructor.objects) ||
		!reflect.DeepEqual(want.edges, constructor.edges) ||
		!reflect.DeepEqual(want.private, constructor.private) ||
		want.objectSet != constructor.objectSet {
		return fmt.Errorf("Task owner constructor v3: complete replay differs")
	}
	return nil
}

func validateTaskOwnerInputsV3(input *TaskOwnerConstructorInputsV3) error {
	if input == nil || input.checked == nil || input.name == "" || input.leaf == nil ||
		input.identity == nil || input.bindings == nil {
		return fmt.Errorf("Task owner constructor v3: retained inputs are absent")
	}
	if err := input.identity.VerifyV2(); err != nil {
		return err
	}
	if err := input.bindings.VerifyV2(); err != nil {
		return err
	}
	if err := input.leaf.VerifyReplayV4(input.checked); err != nil {
		return err
	}
	if err := input.program.ValidateV3(); err != nil {
		return err
	}
	want, err := taskOwnerInputsSealV3(input)
	if err != nil || want != input.seal {
		return fmt.Errorf("Task owner constructor v3: retained input seal differs")
	}
	return nil
}

func taskOwnerInputsSealV3(input *TaskOwnerConstructorInputsV3) ([32]byte, error) {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.constructor-inputs.v3\x00"))
	identity := input.identity.DigestV2()
	children := input.bindings.DigestV2()
	h.Write(identity[:])
	h.Write(children[:])
	program := input.program.DigestV3()
	h.Write(program[:])
	for index, wire := range input.objects {
		if index == int(runtimeabi.TaskOwnerObjectSchedulerV3-1) {
			continue
		}
		if len(wire) == 0 {
			return [32]byte{}, fmt.Errorf("Task owner constructor v3: base role %d is absent", index+1)
		}
		digest := sha256.Sum256(wire)
		h.Write(digest[:])
	}
	edges, err := taskOwnerEdgeDigestV3(input.edges, input.locatorSites, input.privateSites)
	if err != nil {
		return [32]byte{}, err
	}
	h.Write(edges[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result, nil
}

func taskOwnerConstructorSealV3(constructor *TaskOwnerConstructorV3) [32]byte {
	if constructor == nil {
		return [32]byte{}
	}
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.constructor.v3\x00"))
	inputSeal := constructor.inputs.seal
	h.Write(inputSeal[:])
	set := constructor.objectSet.DigestV3()
	h.Write(set[:])
	for _, wire := range constructor.objects {
		digest := sha256.Sum256(wire)
		h.Write(digest[:])
	}
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerEdgeDigestV3(
	edges []TaskOwnerEdgeV3,
	locators []TaskOwnerLocatorSiteV3,
	private []runtimeabi.TaskOwnerPrivateBindingSiteV3,
) ([32]byte, error) {
	wire, err := json.Marshal(struct {
		Edges    []TaskOwnerEdgeV3
		Locators []TaskOwnerLocatorSiteV3
		Private  []runtimeabi.TaskOwnerPrivateBindingSiteV3
	}{edges, locators, private})
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append([]byte("tetra.task-owner.edges.v3\x00"), wire...)), nil
}

func taskOwnerSortEdgesV3(edges []TaskOwnerEdgeV3) {
	sort.Slice(edges, func(left, right int) bool {
		a, b := edges[left], edges[right]
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.At != b.At {
			return a.At < b.At
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.RelocKind != b.RelocKind {
			return a.RelocKind < b.RelocKind
		}
		return a.Target < b.Target
	})
}

func taskOwnerRelocationEdgesV3(
	role runtimeabi.TaskOwnerObjectRoleV3,
	object *tobj.Object,
) []TaskOwnerEdgeV3 {
	result := make([]TaskOwnerEdgeV3, 0, len(object.Relocs))
	for _, relocation := range object.Relocs {
		result = append(result, TaskOwnerEdgeV3{
			Role:      role,
			Kind:      TaskOwnerEdgeRelocationV3,
			RelocKind: relocation.Kind,
			At:        relocation.At,
			Target:    relocation.Name,
			Addend:    relocation.Addend,
		})
	}
	return result
}

func taskOwnerObjectDigestV3(object *tobj.Object) [32]byte {
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(wire)
}

func taskOwnerCloneObjectV3(object *tobj.Object) (*tobj.Object, error) {
	if object == nil {
		return nil, fmt.Errorf("Task owner constructor v3: object is absent")
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return tobj.ParseObject(wire)
}

func taskOwnerTransformMaintenanceV3(source *tobj.Object) (*tobj.Object, error) {
	if err := memrt.ValidateMaintenanceObject(source); err != nil {
		return nil, err
	}
	object, err := taskOwnerCloneObjectV3(source)
	if err != nil {
		return nil, err
	}
	if err := taskOwnerTransformRootLoadsV3(
		object,
		len(runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()),
	); err != nil {
		return nil, err
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

func taskOwnerTransformOwnerLifecycleV3(
	source, provider *tobj.Object,
) (*tobj.Object, []taskOwnerPrivateBSSSiteV3, error) {
	if source == nil || provider == nil || source.BSSBytes == 0 ||
		source.BSSBytes > provider.BSSBytes || source.BSSAlign != provider.BSSAlign {
		return nil, nil, fmt.Errorf(
			"Task owner constructor v3: owner/provider lifecycle geometry differs: "+
				"owner=%d/%d provider=%d/%d",
			taskOwnerBSSBytesV3(source), taskOwnerBSSAlignV3(source),
			taskOwnerBSSBytesV3(provider), taskOwnerBSSAlignV3(provider),
		)
	}
	object, err := taskOwnerCloneObjectV3(source)
	if err != nil {
		return nil, nil, err
	}
	kept := make([]tobj.Reloc, 0, len(object.Relocs))
	sites := make([]taskOwnerPrivateBSSSiteV3, 0)
	for _, relocation := range object.Relocs {
		if relocation.Kind != tobj.RelocBSSDisp32 {
			kept = append(kept, relocation)
			continue
		}
		if relocation.Name != "" || uint64(relocation.Addend) >= uint64(source.BSSBytes) ||
			relocation.At < 3 || uint64(relocation.At)+4 > uint64(len(object.Code)) ||
			!bytes.Equal(object.Code[relocation.At:relocation.At+4], []byte{0, 0, 0, 0}) ||
			object.Code[relocation.At-2] != 0x8d ||
			object.Code[relocation.At-3]&0xf8 != 0x48 ||
			object.Code[relocation.At-1]&0xc7 != 0x05 {
			return nil, nil, fmt.Errorf(
				"Task owner constructor v3: owner lifecycle site differs",
			)
		}
		sites = append(sites, taskOwnerPrivateBSSSiteV3{
			at: relocation.At, target: relocation.Addend,
		})
	}
	if len(sites) == 0 {
		return nil, nil, fmt.Errorf(
			"Task owner constructor v3: owner lifecycle inventory is absent",
		)
	}
	object.Relocs = kept
	object.BSSBytes = 0
	object.BSSAlign = 0
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, nil, err
	}
	return object, sites, nil
}

func taskOwnerBSSBytesV3(object *tobj.Object) uint32 {
	if object == nil {
		return 0
	}
	return object.BSSBytes
}

func taskOwnerBSSAlignV3(object *tobj.Object) uint32 {
	if object == nil {
		return 0
	}
	return object.BSSAlign
}

func taskOwnerTransformRootLoadsV3(object *tobj.Object, wantCount int) error {
	if object == nil || wantCount <= 0 {
		return fmt.Errorf("Task owner constructor v3: root-load input differs")
	}
	want := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
	if len(want) != runtimeabi.MemoryRuntimePrivateProcessRootLoadBytesV1 {
		return fmt.Errorf("Task owner constructor v3: root-load shape changed")
	}
	count := 0
	for index, relocation := range object.Relocs {
		if relocation.Kind != tobj.RelocDataDisp32 ||
			relocation.Name != runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
			continue
		}
		if relocation.Addend != 0 || relocation.At < 3 ||
			uint64(relocation.At-3)+uint64(len(want)) > uint64(len(object.Code)) {
			return fmt.Errorf("Task owner constructor v3: root-load site differs")
		}
		start := relocation.At - 3
		if !bytes.Equal(object.Code[start:start+uint32(len(want))], want) {
			return fmt.Errorf("Task owner constructor v3: root-load instruction differs")
		}
		replacement := make([]byte, len(want))
		copy(replacement, []byte{0x48, 0x8d, 0x3d, 0, 0, 0, 0, 0x48, 0x8b, 0x3f})
		for offset := 10; offset < len(replacement); offset++ {
			replacement[offset] = 0x90
		}
		copy(object.Code[start:start+uint32(len(replacement))], replacement)
		object.Relocs[index].Name = runtimeabi.MemoryActorChildRootSlotV1Symbol
		count++
	}
	if count != wantCount {
		return fmt.Errorf(
			"Task owner constructor v3: root-load cardinality is %d, want %d",
			count,
			wantCount,
		)
	}
	return nil
}

func taskOwnerEndpointV3(name string) (runtimeabi.TaskOwnerEndpointContractV3, bool) {
	contract := runtimeabi.BuildTaskOwnerConstructionContractV3()
	for _, endpoint := range contract.Endpoints {
		if endpoint.Name == name {
			return endpoint, true
		}
	}
	return runtimeabi.TaskOwnerEndpointContractV3{}, false
}

const taskOwnerSchedulerProgramDigestOffsetV3 = 0

type taskOwnerSchedulerPrivateV3 struct {
	locator        uint32
	sourceRegistry uint32
	ownerCall      uint32
	ownerReturn    uint32
}

func taskOwnerSchedulerPrivateSitesV3(
	object *tobj.Object,
) (taskOwnerSchedulerPrivateV3, TaskOwnerLocatorSiteV3, error) {
	var absent taskOwnerSchedulerPrivateV3
	var absentLocator TaskOwnerLocatorSiteV3
	manifestEnd := runtimeabi.TaskOwnerSchedulerManifestOffsetV3 +
		runtimeabi.TaskOwnerSchedulerManifestBytesV3
	if object == nil || len(object.RData) < manifestEnd ||
		!bytes.Equal(
			object.RData[runtimeabi.TaskOwnerSchedulerManifestOffsetV3:][:8],
			[]byte(runtimeabi.TaskOwnerSchedulerManifestMagicV3),
		) ||
		binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerTemplateOffsetV3:],
		) != 128 ||
		binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerRegistryOffsetV3:],
		) != 128+actorprogram.RuntimeLocatorPageBytesV2 ||
		binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerRegistryOffsetV3+4:],
		) != actorprogram.HeaderBytesV1+actorprogram.RowBytesV1 {
		return absent, absentLocator, fmt.Errorf(
			"Task owner constructor v3: scheduler manifest differs",
		)
	}
	result := taskOwnerSchedulerPrivateV3{
		locator: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerLocatorSiteV3:],
		),
		ownerCall: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerOwnerCallSiteV3:],
		),
		ownerReturn: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerOwnerReturnV3:],
		),
		sourceRegistry: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerSourceRegistrySiteV4:],
		),
	}
	if result.locator < 3 || uint64(result.locator)+4 > uint64(len(object.Code)) ||
		!bytes.Equal(object.Code[result.locator-3:result.locator], []byte{0x48, 0x8d, 0x3d}) ||
		!bytes.Equal(object.Code[result.locator:result.locator+4], []byte{0, 0, 0, 0}) ||
		result.ownerCall == 0 || uint64(result.ownerCall)+4 > uint64(len(object.Code)) ||
		object.Code[result.ownerCall-1] != 0xe8 ||
		result.ownerReturn != result.ownerCall+4 ||
		result.sourceRegistry < 3 ||
		uint64(result.sourceRegistry)+4 > uint64(len(object.Code)) ||
		!bytes.Equal(
			object.Code[result.sourceRegistry-3:result.sourceRegistry],
			[]byte{0x48, 0x8d, 0x05},
		) ||
		!bytes.Equal(
			object.Code[result.sourceRegistry:result.sourceRegistry+4],
			[]byte{0, 0, 0, 0},
		) {
		return absent, absentLocator, fmt.Errorf(
			"Task owner constructor v3: scheduler private Code site differs",
		)
	}
	ownerRelocations := 0
	for _, relocation := range object.Relocs {
		if relocation.At == result.locator {
			return absent, absentLocator, fmt.Errorf(
				"Task owner constructor v3: scheduler locator became ordinary",
			)
		}
		if relocation.Kind == tobj.RelocCallRel32 &&
			relocation.At == result.ownerCall &&
			relocation.Name == trustedunits.ActorRuntimeEntryBridgeSymbolV3 &&
			relocation.Addend == 0 {
			ownerRelocations++
		}
	}
	if ownerRelocations != 1 {
		return absent, absentLocator, fmt.Errorf(
			"Task owner constructor v3: scheduler owner CALL differs",
		)
	}
	locatorObject, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		return absent, absentLocator, err
	}
	return result, TaskOwnerLocatorSiteV3{
		Role:         runtimeabi.TaskOwnerObjectSchedulerV3,
		At:           result.locator,
		Module:       actorprogramrt.StartupLocatorPageModuleV2,
		ObjectDigest: taskOwnerObjectDigestV3(locatorObject),
	}, nil
}

func validateTaskOwnerSchedulerObjectV3(
	object *tobj.Object,
	program runtimeabi.TaskOwnerProgramBindingV3,
) error {
	if object == nil || object.Target != "linux-x64" ||
		len(object.Data) != runtimeabi.TaskOwnerNativeStateBytesV3 || object.BSSBytes != 0 ||
		len(object.RData) < 32 {
		return fmt.Errorf("Task owner constructor v3: scheduler state or program identity differs")
	}
	programDigest := program.DigestV3()
	if !bytes.Equal(
		object.RData[taskOwnerSchedulerProgramDigestOffsetV3:][:32],
		programDigest[:],
	) {
		return fmt.Errorf("Task owner constructor v3: scheduler program identity differs")
	}
	contract := runtimeabi.BuildTaskOwnerConstructionContractV3()
	want := make(map[string]runtimeabi.TaskOwnerEndpointContractV3)
	for _, endpoint := range contract.Endpoints {
		switch endpoint.Name {
		case runtimeabi.TaskOwnerPrivateQueryV3Symbol,
			runtimeabi.TaskOwnerActivationPublishV3Symbol:
			continue
		default:
			want[endpoint.Name] = endpoint
		}
	}
	seen := make(map[string]bool)
	state := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == runtimeabi.TaskOwnerNativeStateSymbolV3 {
			if state != 0 || symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset != 0 ||
				symbol.HasSignature || symbol.HasContractDigest || symbol.HasCallABIDigest {
				return fmt.Errorf("Task owner constructor v3: scheduler private state differs")
			}
			state++
			continue
		}
		endpoint, ok := want[symbol.Name]
		if !ok || seen[symbol.Name] || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != int(endpoint.ParamSlots) ||
			symbol.ReturnSlots != int(endpoint.ReturnSlots) ||
			!symbol.HasContractDigest || symbol.ContractDigest != endpoint.ContractDigest ||
			!symbol.HasCallABIDigest || symbol.CallABIDigest != endpoint.PhysicalDigest ||
			int(symbol.Offset) >= len(object.Code) {
			return fmt.Errorf("Task owner constructor v3: scheduler endpoint %q differs", symbol.Name)
		}
		seen[symbol.Name] = true
	}
	if state != 1 || len(seen) != len(want) {
		return fmt.Errorf("Task owner constructor v3: scheduler endpoint inventory is incomplete")
	}
	for name := range want {
		if !seen[name] {
			return fmt.Errorf("Task owner constructor v3: scheduler endpoint %q is absent", name)
		}
	}
	if _, _, err := taskOwnerSchedulerPrivateSitesV3(object); err != nil {
		return err
	}
	return nil
}

func buildTaskOwnerProtectedCallerV3(
	program runtimeabi.TaskOwnerProgramBindingV3,
) (*tobj.Object, uint32, []TaskOwnerEdgeV3, error) {
	turn, err := execkernel.BuildKernelActorTurnCodeV2()
	if err != nil {
		return nil, 0, nil, err
	}
	validator, err := actorprogramrt.BuildValidatorV2(actorprogram.EntryKindTaskV1)
	if err != nil {
		return nil, 0, nil, err
	}
	fatal, err := actorprogramrt.BuildFatalV2(0x400000, 0x500000)
	if err != nil {
		return nil, 0, nil, err
	}
	fatalStart := actorprogramrt.FatalMessageLEADisplacementOffsetV2
	for index := fatalStart; index < fatalStart+4; index++ {
		fatal.Code[index] = 0
	}
	e := &x64.Emitter{}
	// The protected entry accepts the exact Kernel CLAIM ABI, including the
	// seventh ready-sequence argument at [entry RSP+8].
	e.Emit(0x55, 0x48, 0x89, 0xe5, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	e.Emit(0x48, 0x83, 0xec, 0x10)
	e.Emit(0x49, 0x89, 0xfc)             // mov r12,rdi: retained WorkerLocal
	e.Emit(0x4c, 0x8b, 0x6d, 0x10)       // mov r13,[rbp+16]: ready sequence
	e.Emit(0x4c, 0x89, 0x2c, 0x24)       // mov [rsp],r13: CLAIM stack argument
	e.Emit(0x48, 0x89, 0x4c, 0x24, 0x08) // preserve CLAIM ticket-arena argument
	e.Emit(0x48, 0x8d, 0x1d, 0, 0, 0, 0) // lea rbx,[rip+scheduler private Data]
	stateAt := uint32(len(e.Buf) - 4)
	e.MovEaxImm32(uint32(runtimeabi.TaskOwnerPhaseActivatedV3))
	e.MovEcxImm32(uint32(runtimeabi.TaskOwnerPhaseRunningV3))
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	e.Buf = binary.LittleEndian.AppendUint32(
		e.Buf,
		runtimeabi.TaskOwnerRecordPhaseOffsetV3,
	)
	phaseFailure := e.JnzRel32()
	e.Emit(0x48, 0x8b, 0x4c, 0x24, 0x08) // restore CLAIM ticket-arena argument
	claimCall := e.CallRel32()
	e.CmpEaxImm32(execkernel.KernelActorTurnFreshV2)
	freshJump := e.JzRel32()
	e.CmpEaxImm32(execkernel.KernelActorTurnResumeV2)
	resumeJump := e.JzRel32()
	otherJump := e.JmpRel32()
	freshAt := len(e.Buf)
	e.Emit(0x4d, 0x89, 0xe7) // mov r15,r12 only after CLAIM authenticated it
	validatorCall := e.CallRel32()
	e.Emit(0x48, 0x89, 0x04, 0x24) // preserve the validator's exact entry ID
	e.MovEaxImm32(runtimeabi.TaskOwnerValidatorProofConstructedV4)
	e.MovEcxImm32(runtimeabi.TaskOwnerValidatorProofPublishedV4)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, runtimeabi.TaskOwnerValidatorProofOffsetV4)
	proofFailure := e.JnzRel32()
	e.Emit(0x48, 0x8b, 0x04, 0x24) // restore the validator's exact entry ID
	e.Emit(0xf0, 0x48, 0xff, 0x83)
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, runtimeabi.TaskOwnerRecordQueryCountOffsetV3)
	e.Emit(0xf0, 0x48, 0xff, 0x83)
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, runtimeabi.TaskOwnerRecordEntryCountOffsetV3)
	e.Emit(0x89, 0xc7) // mov edi,eax: exact P61 ID from the validator
	leafCall := e.CallRel32()
	e.TestRaxRax()
	leafFailure := e.JnzRel32()
	handoffCall := e.CallRel32()
	e.TestRaxRax()
	handoffFailure := e.JnzRel32()
	returnJump := e.JmpRel32()
	resumeAt := len(e.Buf)
	e.Emit(0x4d, 0x89, 0xe7, 0x49, 0x89, 0xd6) // worker to r15; saved RIP to r14
	e.Emit(0x4d, 0x89, 0xf3)                   // mov r11,r14
	e.Emit(0x48, 0x83, 0xc4, 0x10, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d)
	e.Emit(0x41, 0xff, 0xe3) // jmp r11: authenticated saved continuation
	returnAt := len(e.Buf)
	e.Emit(0x48, 0x83, 0xc4, 0x10, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	for len(e.Buf)%16 != 0 {
		e.Emit(0x90)
	}
	turnAt := len(e.Buf)
	e.Buf = append(e.Buf, turn.Code...)
	for len(e.Buf)%16 != 0 {
		e.Emit(0x90)
	}
	validatorAt := len(e.Buf)
	e.Buf = append(e.Buf, validator.Code...)
	for len(e.Buf)%16 != 0 {
		e.Emit(0x90)
	}
	fatalAt := len(e.Buf)
	e.Buf = append(e.Buf, fatal.Code...)
	for _, patch := range []struct{ at, target int }{
		{claimCall, turnAt + int(turn.ClaimOffset)},
		{freshJump, freshAt},
		{resumeJump, resumeAt},
		{otherJump, fatalAt},
		{phaseFailure, fatalAt},
		{validatorCall, validatorAt},
		{proofFailure, fatalAt},
		{leafFailure, fatalAt},
		{handoffFailure, fatalAt},
		{returnJump, returnAt},
		{turnAt + int(turn.FatalRel32), fatalAt},
		{validatorAt + int(validator.FatalRel32), fatalAt},
	} {
		if err := x64.PatchRel32(e.Buf, patch.at, patch.target); err != nil {
			return nil, 0, nil, err
		}
	}
	publish, ok := taskOwnerEndpointV3(runtimeabi.TaskOwnerActivationPublishV3Symbol)
	if !ok {
		return nil, 0, nil, fmt.Errorf("Task owner constructor v3: publish contract is absent")
	}
	protectedLogical := sha256.Sum256([]byte(
		"tetra.task-owner.protected-entry.v3\nparams=7\nreturns=1\n" +
			"fresh=claim-validator-proof-v4-leaf-handoff\n" +
			"resume=authenticated-saved-rip\n",
	))
	protectedPhysical := sha256.Sum256(append(
		[]byte("tetra.task-owner.protected-entry.sysv.v3\x00"),
		protectedLogical[:]...,
	))
	fatalABI, err := actorprogram.DispatchRoleCallABIDigestV3(actorprogram.DispatchRoleFatalV3)
	if err != nil {
		return nil, 0, nil, err
	}
	object := &tobj.Object{
		Target:          "linux-x64",
		Module:          "__tetra_task_owner_protected_caller_v3",
		CompilerVersion: "tetra-task-owner-protected-caller-v3",
		Code:            e.Buf,
		RData:           append([]byte(nil), fatal.Message...),
		RDataAlign:      16,
		Symbols: []tobj.Symbol{
			{
				Name:              runtimeabi.TaskOwnerProtectedEntryV3Symbol,
				Section:           tobj.SymbolSectionCodeV1,
				HasSignature:      true,
				ParamSlots:        7,
				ReturnSlots:       1,
				HasContractDigest: true,
				ContractDigest:    protectedLogical,
				HasCallABIDigest:  true,
				CallABIDigest:     protectedPhysical,
			},
			{
				Name:              runtimeabi.TaskOwnerActivationPublishV3Symbol,
				Section:           tobj.SymbolSectionCodeV1,
				Offset:            uint32(turnAt) + turn.PublishOffset,
				HasSignature:      true,
				ParamSlots:        int(publish.ParamSlots),
				ReturnSlots:       int(publish.ReturnSlots),
				HasContractDigest: true,
				ContractDigest:    publish.ContractDigest,
				HasCallABIDigest:  true,
				CallABIDigest:     publish.PhysicalDigest,
			},
			{
				Name:              taskSourceFatalSymbolV3,
				Section:           tobj.SymbolSectionCodeV1,
				Offset:            uint32(fatalAt),
				HasSignature:      true,
				HasContractDigest: true,
				ContractDigest:    fatalABI,
				HasCallABIDigest:  true,
				CallABIDigest:     fatalABI,
			},
			{
				Name:    "__tetra_task_owner_fatal_message_v3",
				Section: tobj.SymbolSectionRDataV1,
			},
		},
		Relocs: []tobj.Reloc{
			{
				Kind: tobj.RelocDataDisp32,
				At:   stateAt,
				Name: runtimeabi.TaskOwnerNativeStateSymbolV3,
			},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(leafCall),
				Name: program.EntrySymbolV3(),
			},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(handoffCall),
				Name: runtimeabi.TaskOwnerKernelHandoffV3Symbol,
			},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(validatorAt) + validator.QueryRel32,
				Name: runtimeabi.TaskOwnerPrivateQueryV3Symbol,
			},
			{
				Kind: tobj.RelocRDataDisp32,
				At:   uint32(fatalAt + actorprogramrt.FatalMessageLEADisplacementOffsetV2),
				Name: "__tetra_task_owner_fatal_message_v3",
			},
		},
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, 0, nil, err
	}
	object.RequirementProfile = &profile
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, 0, nil, err
	}
	localEdges := []TaskOwnerEdgeV3{
		{
			Role:         runtimeabi.TaskOwnerObjectProtectedCallerV3,
			Kind:         TaskOwnerEdgeLocalDirectV3,
			At:           uint32(claimCall),
			Target:       "kernel-turn-claim-v2",
			TargetOffset: uint32(turnAt) + turn.ClaimOffset,
		},
		{
			Role:         runtimeabi.TaskOwnerObjectProtectedCallerV3,
			Kind:         TaskOwnerEdgeLocalDirectV3,
			At:           uint32(validatorCall),
			Target:       "task-validator-v2",
			TargetOffset: uint32(validatorAt),
		},
		{
			Role:         runtimeabi.TaskOwnerObjectProtectedCallerV3,
			Kind:         TaskOwnerEdgeLocalDirectV3,
			At:           uint32(turnAt) + turn.FatalRel32,
			Target:       taskSourceFatalSymbolV3,
			TargetOffset: uint32(fatalAt),
		},
		{
			Role:         runtimeabi.TaskOwnerObjectProtectedCallerV3,
			Kind:         TaskOwnerEdgeLocalDirectV3,
			At:           uint32(validatorAt) + validator.FatalRel32,
			Target:       taskSourceFatalSymbolV3,
			TargetOffset: uint32(fatalAt),
		},
	}
	return object, uint32(validatorAt) + validator.LocatorRel32, localEdges, nil
}

func taskOwnerCheckedAdd(base uint64, delta uint64) (uint64, bool) {
	if delta > math.MaxUint64-base {
		return 0, false
	}
	return base + delta, true
}
