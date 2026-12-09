package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"tetra_language/compiler/codegen/backend/x64decode"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/runtimeabi"
)

// The P3 permit denials are exact. The leaf message names the missing input:
// C's closed set is the startup main, B's producer and join, and A's twelve
// roles, so no C permit exists for an image that also links the async leaf.
const (
	AsyncAuthorityCPermitAbsentV3  = "async authority v3: C v4 final permit is absent"
	AsyncAuthorityCPermitUsedV3    = "async authority v3: C v4 final permit was already used"
	AsyncAuthorityCPermitForeignV3 = "async authority v3: C v4 final permit is bound " +
		"to another image or origin"
	AsyncAuthorityCImageChangedV3 = "async authority v3: C v4 closed image content changed"
	AsyncAuthorityLeafUnplacedV3  = "async authority v3: C v4 closed image has no async " +
		"source leaf role or placement"
)

type asyncSourceLeafReplayV3 interface {
	VerifyReplayV3(plir.AsyncNativeLifecycleCertificateV3) error
	ObjectV3() (*tobj.Object, error)
	EntryV3() actorprogram.AsyncSourceEntryV3
	RelocationsV3() []tobj.Reloc
	ManifestDigestV3() [32]byte
}

type asyncSourceControlInventoryV3 struct {
	instructions int
	localEdges   int
	external     int
	returns      int
	syscalls     int
	traps        int
}

// AsyncSourceOriginV3 retains the P1/P2 replay object captured by the compiler
// transaction. Public capture alone is comparison evidence and is not source
// authority or a linker permit.
type AsyncSourceOriginV3 struct {
	leaf        asyncSourceLeafReplayV3
	certificate plir.AsyncNativeLifecycleCertificateV3
	object      *tobj.Object
	wire        []byte
	entry       actorprogram.AsyncSourceEntryV3
	row         []byte
	relocations []tobj.Reloc
	manifest    [32]byte
	control     asyncSourceControlInventoryV3
	seal        [32]byte
}

func CaptureAsyncSourceOriginV3(
	leaf asyncSourceLeafReplayV3,
	certificate plir.AsyncNativeLifecycleCertificateV3,
) (*AsyncSourceOriginV3, error) {
	if !asyncSourceReplayPointerV3(leaf) {
		return nil, fmt.Errorf("async source origin v3: replay input is absent")
	}
	if err := leaf.VerifyReplayV3(certificate); err != nil {
		return nil, fmt.Errorf("async source origin v3: leaf replay: %w", err)
	}
	object, err := leaf.ObjectV3()
	if err != nil {
		return nil, fmt.Errorf("async source origin v3: object: %w", err)
	}
	entry := leaf.EntryV3()
	if err := actorprogram.ValidateAsyncSourceEntryV3(entry); err != nil {
		return nil, err
	}
	origin := &AsyncSourceOriginV3{
		leaf:        leaf,
		certificate: certificate,
		object:      object,
		entry:       entry,
		row:         entry.RowBytesV3(),
		relocations: append([]tobj.Reloc(nil), leaf.RelocationsV3()...),
		manifest:    leaf.ManifestDigestV3(),
	}
	if err := captureAsyncSourceObjectV3(origin); err != nil {
		return nil, err
	}
	origin.seal, err = asyncSourceOriginSealV3(origin)
	if err != nil {
		return nil, err
	}
	return origin, nil
}

func (origin *AsyncSourceOriginV3) ObjectV3() *tobj.Object {
	if origin == nil {
		return nil
	}
	return origin.object
}

func (origin *AsyncSourceOriginV3) EntrySymbolV3() string {
	if origin == nil {
		return ""
	}
	return origin.entry.EntrySymbolV3().Name
}

func (origin *AsyncSourceOriginV3) ManifestDigestV3() [32]byte {
	if origin == nil {
		return [32]byte{}
	}
	return origin.manifest
}

func (origin *AsyncSourceOriginV3) VerifyReplayV3(
	leaf asyncSourceLeafReplayV3,
	certificate plir.AsyncNativeLifecycleCertificateV3,
) error {
	if origin == nil || !asyncSourceReplaySameV3(origin.leaf, leaf) ||
		!reflect.DeepEqual(origin.certificate, certificate) {
		return fmt.Errorf("async source origin v3: retained replay identity changed")
	}
	if err := origin.verifyCurrentV3(); err != nil {
		return err
	}
	current, err := CaptureAsyncSourceOriginV3(leaf, certificate)
	if err != nil {
		return err
	}
	if current.seal != origin.seal || !bytes.Equal(current.wire, origin.wire) {
		return fmt.Errorf("async source origin v3: replayed bytes changed")
	}
	return nil
}

func (origin *AsyncSourceOriginV3) verifyCurrentV3() error {
	if origin == nil || origin.object == nil || origin.leaf == nil ||
		origin.manifest == ([32]byte{}) || origin.seal == ([32]byte{}) {
		return fmt.Errorf("async source origin v3: retained artifact is incomplete")
	}
	wire, err := tobj.MarshalObject(origin.object)
	if err != nil || !bytes.Equal(wire, origin.wire) {
		return fmt.Errorf("async source origin v3: retained object changed: %v", err)
	}
	seal, err := asyncSourceOriginSealV3(origin)
	if err != nil {
		return err
	}
	if seal != origin.seal {
		return fmt.Errorf("async source origin v3: retained identity changed")
	}
	return nil
}

func captureAsyncSourceObjectV3(origin *AsyncSourceOriginV3) error {
	object := origin.object
	registryBytes := actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if object == nil || object.Target != "linux-x64" ||
		object.Module != "__tetra_async_source_leaf_v3" ||
		object.CompilerVersion != "tetra-async-source-leaf-v3" ||
		len(object.Code) == 0 || len(object.RData) <= registryBytes+32 ||
		len(object.Data) != 0 || object.BSSBytes != 0 || object.BSSAlign != 0 ||
		object.RDataAlign != actorprogram.RegistryAlignmentBytesV1 ||
		object.RequirementProfile == nil || origin.manifest == ([32]byte{}) {
		return fmt.Errorf("async source origin v3: object extent or metadata changed")
	}
	if !bytes.Equal(object.RData[:registryBytes], origin.entry.RegistryBytesV3()) ||
		!bytes.Equal(object.RData[len(object.RData)-32:], origin.manifest[:]) {
		return fmt.Errorf("async source origin v3: P61 or replay manifest bytes changed")
	}
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(
		object.RData[:registryBytes],
	)
	if err != nil {
		return fmt.Errorf("async source origin v3: P61 registry: %w", err)
	}
	if len(registry.Rows) != 1 || registry.Header.RowCount != 1 ||
		registry.Header.ActorRowCount != 0 || registry.Header.TaskRowCount != 1 ||
		!bytes.Equal(registry.Rows[0].Bytes(), origin.row) {
		return fmt.Errorf("async source origin v3: exact Task P61 row is absent")
	}
	if !reflect.DeepEqual(object.Relocs, origin.relocations) {
		return fmt.Errorf("async source origin v3: relocation replay differs")
	}
	if err := validateAsyncSourceSymbolsV3(origin.entry, object.Symbols); err != nil {
		return err
	}
	origin.control, err = inspectAsyncSourceControlV3(object)
	if err != nil {
		return err
	}
	origin.wire, err = tobj.MarshalObject(object)
	if err != nil {
		return fmt.Errorf("async source origin v3: object wire: %w", err)
	}
	return nil
}

func validateAsyncSourceSymbolsV3(
	entry actorprogram.AsyncSourceEntryV3,
	symbols []tobj.Symbol,
) error {
	operations := entry.OperationsV3()
	if len(symbols) != 1+len(operations)*5 {
		return fmt.Errorf("async source origin v3: operation symbol set is incomplete")
	}
	want := make(map[string][2]int, len(symbols))
	entrySymbol := entry.EntrySymbolV3()
	want[entrySymbol.Name] = [2]int{0, 1}
	for _, operation := range operations {
		want[operation.SuspendSymbol] = [2]int{
			runtimeabi.AsyncFrameNativeSuspendParamsV3,
			runtimeabi.AsyncFrameNativeSuspendReturnsV3,
		}
		want[operation.ResumeSymbol] = [2]int{
			runtimeabi.AsyncFrameNativeResumeParamsV3,
			runtimeabi.AsyncFrameNativeResumeReturnsV3,
		}
		for _, name := range []string{
			operation.FailSymbol,
			operation.CancelSymbol,
			operation.DestroySymbol,
		} {
			want[name] = [2]int{
				runtimeabi.AsyncFrameNativeTerminalParamsV3,
				runtimeabi.AsyncFrameNativeTerminalReturnsV3,
			}
		}
	}
	seen := make(map[string]bool, len(want))
	for _, symbol := range symbols {
		shape, ok := want[symbol.Name]
		if !ok || seen[symbol.Name] || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != shape[0] ||
			symbol.ReturnSlots != shape[1] || !symbol.HasContractDigest ||
			symbol.ContractDigest == ([32]byte{}) {
			return fmt.Errorf("async source origin v3: symbol identity changed")
		}
		if symbol.Name == entrySymbol.Name && symbol != entrySymbol {
			return fmt.Errorf("async source origin v3: P61 entry symbol changed")
		}
		seen[symbol.Name] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf("async source origin v3: required Code symbol is absent")
	}
	return nil
}

func inspectAsyncSourceControlV3(
	object *tobj.Object,
) (asyncSourceControlInventoryV3, error) {
	var result asyncSourceControlInventoryV3
	external := make(map[uint32]tobj.Reloc, len(object.Relocs))
	allowed := map[string]bool{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol: true,
		runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol:   true,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol:         true,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol:        true,
	}
	for _, relocation := range object.Relocs {
		if relocation.Kind != tobj.RelocCallRel32 || relocation.At < 1 ||
			int(relocation.At) > len(object.Code)-4 || !allowed[relocation.Name] ||
			external[relocation.At].Name != "" || object.Code[relocation.At-1] != 0xe8 ||
			!bytes.Equal(object.Code[relocation.At:relocation.At+4], []byte{0, 0, 0, 0}) {
			return result, fmt.Errorf("async source origin v3: external edge changed")
		}
		external[relocation.At] = relocation
	}
	starts := make(map[int]bool, len(object.Code)/3)
	var localTargets []int
	for at := 0; at < len(object.Code); {
		instruction, err := x64decode.Decode(object.Code[at:])
		if err != nil || instruction.Len <= 0 || instruction.Op == x64decode.OpInvalid ||
			instruction.Len > len(object.Code)-at {
			return result, fmt.Errorf(
				"async source origin v3: undecodable instruction at %d: %v",
				at,
				err,
			)
		}
		starts[at] = true
		result.instructions++
		fieldAt := uint32(0)
		if instruction.PCRel == 4 && instruction.PCRelOff >= 0 &&
			instruction.PCRelOff+4 <= instruction.Len {
			fieldAt = uint32(at + instruction.PCRelOff)
		}
		if _, ok := external[fieldAt]; ok {
			if instruction.Op != x64decode.OpCALL {
				return result, fmt.Errorf("async source origin v3: external edge is not a call")
			}
			result.external++
			at += instruction.Len
			continue
		}
		if instruction.Op == x64decode.OpCALL || instruction.Op == x64decode.OpJMP {
			if _, direct := instruction.Args[0].Relative(); !direct {
				return result, fmt.Errorf("async source origin v3: indirect control is unproved")
			}
		}
		for _, argument := range instruction.Args {
			if _, rip := argument.RIPMemory(); rip {
				return result, fmt.Errorf("async source origin v3: unrecorded data edge")
			}
			if relative, ok := argument.Relative(); ok {
				localTargets = append(localTargets, at+instruction.Len+int(relative))
				result.localEdges++
			}
		}
		switch instruction.Op {
		case x64decode.OpRET:
			result.returns++
		case x64decode.OpSYSCALL:
			result.syscalls++
		case x64decode.OpUD2, x64decode.OpHLT:
			result.traps++
		}
		at += instruction.Len
	}
	for _, target := range localTargets {
		if !starts[target] {
			return result, fmt.Errorf(
				"async source origin v3: local edge enters an instruction interior",
			)
		}
	}
	if result.external != len(object.Relocs) || result.returns == 0 {
		return result, fmt.Errorf("async source origin v3: control inventory is incomplete")
	}
	return result, nil
}

func asyncSourceReplayPointerV3(leaf asyncSourceLeafReplayV3) bool {
	if leaf == nil {
		return false
	}
	value := reflect.ValueOf(leaf)
	return value.Kind() == reflect.Pointer && !value.IsNil()
}

func asyncSourceReplaySameV3(
	left asyncSourceLeafReplayV3,
	right asyncSourceLeafReplayV3,
) bool {
	if !asyncSourceReplayPointerV3(left) || !asyncSourceReplayPointerV3(right) {
		return false
	}
	leftValue, rightValue := reflect.ValueOf(left), reflect.ValueOf(right)
	return leftValue.Type() == rightValue.Type() && leftValue.Pointer() == rightValue.Pointer()
}

func asyncSourceOriginSealV3(origin *AsyncSourceOriginV3) ([32]byte, error) {
	if origin == nil || origin.object == nil {
		return [32]byte{}, fmt.Errorf("async source origin v3: seal input is absent")
	}
	certificate, err := json.Marshal(origin.certificate)
	if err != nil {
		return [32]byte{}, err
	}
	wire, err := json.Marshal(struct {
		Object      []byte
		Certificate [32]byte
		Entry       [32]byte
		Row         []byte
		Relocations []tobj.Reloc
		Manifest    [32]byte
		Control     [6]int
	}{
		origin.wire,
		sha256.Sum256(certificate),
		origin.entry.DigestV3(),
		origin.row,
		origin.relocations,
		origin.manifest,
		[6]int{
			origin.control.instructions,
			origin.control.localEdges,
			origin.control.external,
			origin.control.returns,
			origin.control.syscalls,
			origin.control.traps,
		},
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("async source origin v3: seal: %w", err)
	}
	return sha256.Sum256(wire), nil
}

// AsyncSourcePatchTargetV3 names one object and its final Code-section offset.
// These values are comparison inputs. Only C can authenticate their image
// origin and placement.
type AsyncSourcePatchTargetV3 struct {
	Name       string
	Object     *tobj.Object
	CodeOffset int
}

// AsyncSourcePatchV3 is one exact rel32 patch and its retained target identity.
type AsyncSourcePatchV3 struct {
	At           int
	TargetAt     int
	Name         string
	ObjectDigest [32]byte
	Symbol       tobj.Symbol
}

// AsyncSourceCodeBindingV3 retains a completely patched comparison image.
// It is not final-image authority and cannot create a permit.
type AsyncSourceCodeBindingV3 struct {
	origin     *AsyncSourceOriginV3
	code       []byte
	sourceAt   int
	targets    []AsyncSourcePatchTargetV3
	patches    []AsyncSourcePatchV3
	codeDigest [32]byte
	seal       [32]byte
}

func BindAsyncSourceCodeV3(
	origin *AsyncSourceOriginV3,
	code []byte,
	sourceAt int,
	targets []AsyncSourcePatchTargetV3,
) (*AsyncSourceCodeBindingV3, error) {
	if origin == nil || origin.object == nil || len(code) == 0 || sourceAt < 0 ||
		sourceAt > len(code) || len(origin.object.Code) > len(code)-sourceAt {
		return nil, fmt.Errorf("async source patch v3: source placement is absent")
	}
	if err := origin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if !bytes.Equal(code[sourceAt:sourceAt+len(origin.object.Code)], origin.object.Code) {
		return nil, fmt.Errorf("async source patch v3: source preimage changed")
	}
	targetByName := make(map[string]AsyncSourcePatchTargetV3, len(targets))
	for _, target := range targets {
		if target.Name == "" || target.Object == nil || target.CodeOffset < 0 ||
			targetByName[target.Name].Object != nil {
			return nil, fmt.Errorf("async source patch v3: target inventory is invalid")
		}
		targetByName[target.Name] = target
	}
	required := make(map[string]bool, len(origin.object.Relocs))
	patches := make([]AsyncSourcePatchV3, 0, len(origin.object.Relocs))
	for _, relocation := range origin.object.Relocs {
		target, ok := targetByName[relocation.Name]
		if !ok {
			return nil, fmt.Errorf(
				"async source patch v3: exact target %q is absent",
				relocation.Name,
			)
		}
		required[relocation.Name] = true
		symbol, err := asyncSourceTargetSymbolV3(target.Object, target.Name)
		if err != nil {
			return nil, err
		}
		objectWire, err := tobj.MarshalObject(target.Object)
		if err != nil {
			return nil, err
		}
		at := sourceAt + int(relocation.At)
		targetAt := target.CodeOffset + int(symbol.Offset)
		if at < 1 || at > len(code)-4 || code[at-1] != 0xe8 ||
			targetAt < 0 || targetAt >= len(code) {
			return nil, fmt.Errorf("async source patch v3: edge placement is invalid")
		}
		delta := int64(targetAt) - int64(at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			return nil, fmt.Errorf("async source patch v3: rel32 target exceeds range")
		}
		patches = append(patches, AsyncSourcePatchV3{
			At:           at,
			TargetAt:     targetAt,
			Name:         target.Name,
			ObjectDigest: sha256.Sum256(objectWire),
			Symbol:       symbol,
		})
	}
	if len(required) != len(targetByName) {
		return nil, fmt.Errorf("async source patch v3: foreign target is present")
	}
	for _, patch := range patches {
		delta := int64(patch.TargetAt) - int64(patch.At+4)
		binary.LittleEndian.PutUint32(code[patch.At:patch.At+4], uint32(int32(delta)))
	}
	success := false
	defer func() {
		if success {
			return
		}
		for _, patch := range patches {
			clear(code[patch.At : patch.At+4])
		}
	}()
	binding := &AsyncSourceCodeBindingV3{
		origin:   origin,
		code:     code,
		sourceAt: sourceAt,
		targets:  append([]AsyncSourcePatchTargetV3(nil), targets...),
		patches:  append([]AsyncSourcePatchV3(nil), patches...),
	}
	binding.codeDigest = sha256.Sum256(code)
	seal, err := asyncSourceCodeBindingSealV3(binding)
	if err != nil {
		return nil, err
	}
	binding.seal = seal
	if err := binding.VerifyV3(); err != nil {
		return nil, err
	}
	success = true
	return binding, nil
}

func (binding *AsyncSourceCodeBindingV3) PatchesV3() []AsyncSourcePatchV3 {
	if binding == nil {
		return nil
	}
	return append([]AsyncSourcePatchV3(nil), binding.patches...)
}

func (binding *AsyncSourceCodeBindingV3) VerifyV3() error {
	if binding == nil || binding.origin == nil || binding.origin.object == nil ||
		len(binding.code) == 0 || len(binding.patches) == 0 ||
		binding.codeDigest == ([32]byte{}) || binding.seal == ([32]byte{}) {
		return fmt.Errorf("async source patch v3: retained binding is incomplete")
	}
	if err := binding.origin.verifyCurrentV3(); err != nil {
		return err
	}
	expected := bytes.Clone(binding.origin.object.Code)
	for _, patch := range binding.patches {
		local := patch.At - binding.sourceAt
		if local < 0 || local > len(expected)-4 || patch.At > len(binding.code)-4 {
			return fmt.Errorf("async source patch v3: retained patch is outside Code")
		}
		delta := int64(patch.TargetAt) - int64(patch.At+4)
		binary.LittleEndian.PutUint32(expected[local:local+4], uint32(int32(delta)))
		decoded := int64(int32(binary.LittleEndian.Uint32(
			binding.code[patch.At : patch.At+4],
		)))
		if int64(patch.At+4)+decoded != int64(patch.TargetAt) {
			return fmt.Errorf("async source patch v3: retained edge target changed")
		}
	}
	if binding.sourceAt < 0 || binding.sourceAt > len(binding.code) ||
		len(expected) > len(binding.code)-binding.sourceAt ||
		!bytes.Equal(expected, binding.code[binding.sourceAt:binding.sourceAt+len(expected)]) ||
		sha256.Sum256(binding.code) != binding.codeDigest {
		return fmt.Errorf("async source patch v3: retained Code changed")
	}
	seal, err := asyncSourceCodeBindingSealV3(binding)
	if err != nil {
		return err
	}
	if seal != binding.seal {
		return fmt.Errorf("async source patch v3: retained binding identity changed")
	}
	return nil
}

func asyncSourceTargetSymbolV3(object *tobj.Object, name string) (tobj.Symbol, error) {
	if object == nil {
		return tobj.Symbol{}, fmt.Errorf("async source patch v3: target object is absent")
	}
	var found tobj.Symbol
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			found = symbol
			count++
		}
	}
	shape := map[string][2]int{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol: {7, 1},
		runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol:   {5, 1},
		runtimeabi.MemoryRuntimeDropBeginV2Symbol:         {4, 1},
		runtimeabi.MemoryRuntimeDropFinishV2Symbol:        {4, 1},
	}[name]
	if count != 1 || found.Section != tobj.SymbolSectionCodeV1 ||
		!found.HasSignature || found.ParamSlots != shape[0] ||
		found.ReturnSlots != shape[1] || !found.HasContractDigest ||
		found.ContractDigest == ([32]byte{}) || int(found.Offset) >= len(object.Code) {
		return tobj.Symbol{}, fmt.Errorf(
			"async source patch v3: target %q symbol or ABI changed",
			name,
		)
	}
	return found, nil
}

func asyncSourceCodeBindingSealV3(
	binding *AsyncSourceCodeBindingV3,
) ([32]byte, error) {
	if binding == nil || binding.origin == nil {
		return [32]byte{}, fmt.Errorf("async source patch v3: seal input is absent")
	}
	wire, err := json.Marshal(struct {
		Origin     [32]byte
		SourceAt   int
		CodeDigest [32]byte
		Patches    []AsyncSourcePatchV3
	}{binding.origin.seal, binding.sourceAt, binding.codeDigest, binding.patches})
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(wire), nil
}

// asyncAuthorityPermitInputV3 joins one retained P1/P2 source binding with
// Package C's v4 final permit for one complete closed image. C owns the
// closed-set check, which also authenticates B's producer and join origins.
type asyncAuthorityPermitInputV3 struct {
	origin  *AsyncSourceOriginV3
	binding *AsyncSourceCodeBindingV3
	cPermit *TaskAuthorityFinalPermitV4
	cInput  TaskAuthorityFinalInputV4
}

const (
	asyncAuthorityPermitReadyV3 uint8 = 1
	asyncAuthorityPermitUsedV3  uint8 = 2
)

type asyncAuthorityPermitV3 struct {
	noCopy        noCopyV1
	mu            sync.Mutex
	state         uint8
	cPermit       *TaskAuthorityFinalPermitV4
	cInput        TaskAuthorityFinalInputV4
	origin        *AsyncSourceOriginV3
	binding       *AsyncSourceCodeBindingV3
	authoritySeal [32]byte
}

// prepareAsyncAuthorityPermitV3 is the private future creator. It checks C's
// READY permit and the same closed image without using C. The same-image join
// refuses today: C's closed set has no async source leaf role.
func prepareAsyncAuthorityPermitV3(
	input asyncAuthorityPermitInputV3,
) (*asyncAuthorityPermitV3, error) {
	if input.origin == nil || input.binding == nil || input.binding.origin != input.origin {
		return nil, fmt.Errorf("async authority v3: source binding is absent")
	}
	if err := input.origin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := input.binding.VerifyV3(); err != nil {
		return nil, err
	}
	if input.cPermit == nil {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitAbsentV3)
	}
	bound, boundDigest, ready := input.cPermit.readyV4()
	if !ready {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitUsedV3)
	}
	if !taskAuthoritySameInputV4(bound, input.cInput) {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitForeignV3)
	}
	digest, err := asyncAuthorityClosedImageV3(input.cInput, boundDigest)
	if err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV3(input.cInput, input.origin, input.binding); err != nil {
		return nil, err
	}
	permit := &asyncAuthorityPermitV3{
		state:   asyncAuthorityPermitReadyV3,
		cPermit: input.cPermit,
		cInput:  input.cInput,
		origin:  input.origin,
		binding: input.binding,
	}
	permit.authoritySeal = asyncAuthoritySealV3(input.origin, input.binding, digest)
	return permit, nil
}

// consumeV3 erases this permit first and then uses C's permit exactly once,
// so a later failure can reuse neither single-use authority.
func (permit *asyncAuthorityPermitV3) consumeV3(
	cInput TaskAuthorityFinalInputV4,
	binding *AsyncSourceCodeBindingV3,
) (*TaskAuthorityFinalGrantV4, error) {
	if permit == nil {
		return nil, fmt.Errorf("async authority v3: missing single-use permit")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != asyncAuthorityPermitReadyV3 {
		return nil, fmt.Errorf("async authority v3: permit was already consumed")
	}
	cPermit := permit.cPermit
	boundC := permit.cInput
	boundOrigin := permit.origin
	boundBinding := permit.binding
	boundSeal := permit.authoritySeal
	permit.state = asyncAuthorityPermitUsedV3
	permit.cPermit = nil
	permit.cInput = TaskAuthorityFinalInputV4{}
	permit.origin = nil
	permit.binding = nil
	permit.authoritySeal = [32]byte{}
	grant, err := cPermit.consumeForAsyncV4(cInput)
	if err != nil {
		return nil, fmt.Errorf("async authority v3: C v4 permit use: %w", err)
	}
	if !taskAuthoritySameInputV4(boundC, cInput) || boundOrigin == nil ||
		binding == nil || boundBinding != binding {
		return nil, fmt.Errorf("async authority v3: retained authority identity changed")
	}
	if err := boundOrigin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := binding.VerifyV3(); err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV3(cInput, boundOrigin, binding); err != nil {
		return nil, err
	}
	want := asyncAuthoritySealV3(boundOrigin, binding, grant.DigestV4())
	if boundSeal == ([32]byte{}) || want != boundSeal {
		return nil, fmt.Errorf("async authority v3: retained authority content changed")
	}
	return grant, nil
}

// asyncAuthorityClosedImageV3 reruns C's complete closed-set check. Missing or
// foreign B, A, startup, edge, or placement origins deny with C's message.
func asyncAuthorityClosedImageV3(
	cInput TaskAuthorityFinalInputV4,
	boundDigest [32]byte,
) ([32]byte, error) {
	_, digest, err := checkTaskAuthorityFinalV4(cInput)
	if err != nil {
		return [32]byte{}, fmt.Errorf("async authority v3: C v4 closed image: %w", err)
	}
	if boundDigest == ([32]byte{}) || digest != boundDigest {
		return [32]byte{}, fmt.Errorf("%s", AsyncAuthorityCImageChangedV3)
	}
	return digest, nil
}

// asyncAuthorityJoinV3 requires every source edge to target the one closed C
// object that defines it, and the source object itself to be placed in C's
// image Text at the binding's offset.
func asyncAuthorityJoinV3(
	cInput TaskAuthorityFinalInputV4,
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
) error {
	if origin == nil || binding == nil || binding.origin != origin ||
		cInput.Image == nil || cInput.Image.normalStackOriginLedgerV2 == nil {
		return fmt.Errorf("async authority v3: source binding is absent")
	}
	closed := []*tobj.Object{cInput.Main, cInput.Producer, cInput.Join}
	closed = append(closed, cInput.Owner[:]...)
	for _, target := range binding.targets {
		var definer *tobj.Object
		for _, object := range closed {
			for _, symbol := range object.Symbols {
				if symbol.Name != target.Name || symbol.Section != tobj.SymbolSectionCodeV1 {
					continue
				}
				if definer != nil {
					return fmt.Errorf(
						"async authority v3: target %q has two C v4 closed definers",
						target.Name,
					)
				}
				definer = object
			}
		}
		if definer == nil || target.Object != definer {
			return fmt.Errorf(
				"async authority v3: target %q is not its C v4 closed definer",
				target.Name,
			)
		}
	}
	ledger := cInput.Image.normalStackOriginLedgerV2.placement
	place, err := ledger.placementForV3(origin.object)
	if err != nil {
		return fmt.Errorf("%s", AsyncAuthorityLeafUnplacedV3)
	}
	if binding.sourceAt != place.codeBase || !bytes.Equal(binding.code, cInput.Image.Text) {
		return fmt.Errorf("async authority v3: source binding is not the C v4 image Text")
	}
	for _, target := range binding.targets {
		targetPlace, err := ledger.placementForV3(target.Object)
		if err != nil || targetPlace.codeBase != target.CodeOffset {
			return fmt.Errorf(
				"async authority v3: target %q is not at its C v4 placement",
				target.Name,
			)
		}
	}
	return nil
}

func asyncAuthoritySealV3(
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
	cDigest [32]byte,
) [32]byte {
	seal := append([]byte("tetra.async-authority.permit.v3\x00"), origin.seal[:]...)
	seal = append(seal, binding.seal[:]...)
	return sha256.Sum256(append(seal, cDigest[:]...))
}

// The P3 v5 permit binds the async source continuation to C's v5 final permit,
// whose closed set places the async source leaf. Its denials are exact.
const (
	AsyncAuthorityCPermitAbsentV5  = "async authority v5: C v5 final permit is absent"
	AsyncAuthorityCPermitUsedV5    = "async authority v5: C v5 final permit was already used"
	AsyncAuthorityCPermitForeignV5 = "async authority v5: C v5 final permit is bound " +
		"to another image or origin"
	AsyncAuthorityCImageChangedV5 = "async authority v5: C v5 closed image content changed"
	AsyncAuthorityLeafUnplacedV5  = "async authority v5: C v5 closed image has no async " +
		"source leaf placement"
	AsyncAuthorityCPermitIssuedV5 = "async authority v5: C v5 final permit already " +
		"yielded its async permit"
)

// asyncAuthorityPermitInputV5 joins one retained P1/P2 source binding of the
// final image Text with Package C's v5 final permit for that image.
type asyncAuthorityPermitInputV5 struct {
	origin  *AsyncSourceOriginV3
	binding *AsyncSourceCodeBindingV3
	cPermit *TaskAuthorityFinalPermitV5
	cInput  TaskAuthorityFinalInputV5
}

type asyncAuthorityPermitV5 struct {
	noCopy        noCopyV1
	mu            sync.Mutex
	state         uint8
	cPermit       *TaskAuthorityFinalPermitV5
	cInput        TaskAuthorityFinalInputV5
	origin        *AsyncSourceOriginV3
	binding       *AsyncSourceCodeBindingV3
	authoritySeal [32]byte
}

// asyncAuthorityGrantV5 is the one successful P3 v5 use: C's v5 grant and the
// async leaf's checked edge patches. It selects and launches nothing.
type asyncAuthorityGrantV5 struct {
	c       *TaskAuthorityFinalGrantV5
	patches []AsyncSourcePatchV3
}

// prepareAsyncAuthorityPermitV5 is the private future creator. It checks C's
// READY v5 permit and the same closed image without using C, then marks C's
// permit so it yields exactly one async permit.
func prepareAsyncAuthorityPermitV5(
	input asyncAuthorityPermitInputV5,
) (*asyncAuthorityPermitV5, error) {
	if input.origin == nil || input.binding == nil || input.binding.origin != input.origin {
		return nil, fmt.Errorf("async authority v5: source binding is absent")
	}
	if err := input.origin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := input.binding.VerifyV3(); err != nil {
		return nil, err
	}
	if input.cPermit == nil {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitAbsentV5)
	}
	bound, boundDigest, ready := input.cPermit.readyV5()
	if !ready {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitUsedV5)
	}
	if !taskAuthoritySameInputV5(bound, input.cInput) ||
		input.cInput.AsyncOrigin != input.origin {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitForeignV5)
	}
	digest, err := asyncAuthorityClosedImageV5(input.cInput, boundDigest)
	if err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV5(input.cInput, input.origin, input.binding); err != nil {
		return nil, err
	}
	if !input.cPermit.issueAsyncV5(digest) {
		return nil, fmt.Errorf("%s", AsyncAuthorityCPermitIssuedV5)
	}
	permit := &asyncAuthorityPermitV5{
		state:   asyncAuthorityPermitReadyV3,
		cPermit: input.cPermit,
		cInput:  input.cInput,
		origin:  input.origin,
		binding: input.binding,
	}
	permit.authoritySeal = asyncAuthoritySealV5(input.origin, input.binding, digest)
	return permit, nil
}

// consumeV5 erases this permit first and then uses C's v5 permit exactly
// once, so a later failure can reuse neither single-use authority.
func (permit *asyncAuthorityPermitV5) consumeV5(
	cInput TaskAuthorityFinalInputV5,
	binding *AsyncSourceCodeBindingV3,
) (*asyncAuthorityGrantV5, error) {
	if permit == nil {
		return nil, fmt.Errorf("async authority v5: missing single-use permit")
	}
	permit.mu.Lock()
	defer permit.mu.Unlock()
	if permit.state != asyncAuthorityPermitReadyV3 {
		return nil, fmt.Errorf("async authority v5: permit was already consumed")
	}
	cPermit := permit.cPermit
	boundC := permit.cInput
	boundOrigin := permit.origin
	boundBinding := permit.binding
	boundSeal := permit.authoritySeal
	permit.state = asyncAuthorityPermitUsedV3
	permit.cPermit = nil
	permit.cInput = TaskAuthorityFinalInputV5{}
	permit.origin = nil
	permit.binding = nil
	permit.authoritySeal = [32]byte{}
	grant, err := cPermit.consumeForAsyncV5(cInput)
	if err != nil {
		return nil, fmt.Errorf("async authority v5: C v5 permit use: %w", err)
	}
	if !taskAuthoritySameInputV5(boundC, cInput) || boundOrigin == nil ||
		cInput.AsyncOrigin != boundOrigin || binding == nil || boundBinding != binding {
		return nil, fmt.Errorf("async authority v5: retained authority identity changed")
	}
	if err := boundOrigin.verifyCurrentV3(); err != nil {
		return nil, err
	}
	if err := binding.VerifyV3(); err != nil {
		return nil, err
	}
	if err := asyncAuthorityJoinV5(cInput, boundOrigin, binding); err != nil {
		return nil, err
	}
	want := asyncAuthoritySealV5(boundOrigin, binding, grant.DigestV5())
	if boundSeal == ([32]byte{}) || want != boundSeal {
		return nil, fmt.Errorf("async authority v5: retained authority content changed")
	}
	patches := binding.PatchesV3()
	edges := grant.LeafEdgesV5()
	if len(patches) != len(edges) {
		return nil, fmt.Errorf("async authority v5: leaf patches differ from C v5 edges")
	}
	for index, patch := range patches {
		edge := edges[index]
		if patch.At != edge.TextAt || patch.TargetAt != edge.TargetAt ||
			patch.Name != edge.Name {
			return nil, fmt.Errorf("async authority v5: leaf patches differ from C v5 edges")
		}
	}
	return &asyncAuthorityGrantV5{c: grant, patches: patches}, nil
}

// asyncAuthorityClosedImageV5 reruns C's complete sixteen-object check.
// Missing or foreign B, A, startup, async leaf, edge, or placement origins
// deny with C's message.
func asyncAuthorityClosedImageV5(
	cInput TaskAuthorityFinalInputV5,
	boundDigest [32]byte,
) ([32]byte, error) {
	checked, err := checkTaskAuthorityFinalV5(cInput)
	if err != nil {
		return [32]byte{}, fmt.Errorf("async authority v5: C v5 closed image: %w", err)
	}
	if boundDigest == ([32]byte{}) || checked.digest != boundDigest {
		return [32]byte{}, fmt.Errorf("%s", AsyncAuthorityCImageChangedV5)
	}
	return checked.digest, nil
}

// asyncAuthorityJoinV5 requires every source edge to target the one closed C
// object that defines it, at that object's C placement, and the binding to
// be the C image Text itself with the leaf at its C placement.
func asyncAuthorityJoinV5(
	cInput TaskAuthorityFinalInputV5,
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
) error {
	image := cInput.Base.Image
	if origin == nil || binding == nil || binding.origin != origin ||
		image == nil || image.normalStackOriginLedgerV2 == nil {
		return fmt.Errorf("async authority v5: source binding is absent")
	}
	if cInput.AsyncOrigin != origin || cInput.AsyncLeaf != origin.object {
		return fmt.Errorf("async authority v5: source binding is not the C v5 async leaf")
	}
	base := cInput.Base
	closed := []*tobj.Object{base.Main, base.Producer, base.Join}
	closed = append(closed, base.Owner[:]...)
	for _, target := range binding.targets {
		var definer *tobj.Object
		for _, object := range closed {
			for _, symbol := range object.Symbols {
				if symbol.Name != target.Name || symbol.Section != tobj.SymbolSectionCodeV1 {
					continue
				}
				if definer != nil {
					return fmt.Errorf(
						"async authority v5: target %q has two C v5 closed definers",
						target.Name,
					)
				}
				definer = object
			}
		}
		if definer == nil || target.Object != definer {
			return fmt.Errorf(
				"async authority v5: target %q is not its C v5 closed definer",
				target.Name,
			)
		}
	}
	ledger := image.normalStackOriginLedgerV2.placement
	place, err := ledger.placementForV3(origin.object)
	if err != nil {
		return fmt.Errorf("%s", AsyncAuthorityLeafUnplacedV5)
	}
	if binding.sourceAt != place.codeBase {
		return fmt.Errorf("async authority v5: source binding is not at the C v5 leaf placement")
	}
	if !bytes.Equal(binding.code, image.Text) {
		return fmt.Errorf("async authority v5: source binding is not the C v5 image Text")
	}
	for _, target := range binding.targets {
		targetPlace, err := ledger.placementForV3(target.Object)
		if err != nil || targetPlace.codeBase != target.CodeOffset {
			return fmt.Errorf(
				"async authority v5: target %q is not at its C v5 placement",
				target.Name,
			)
		}
	}
	return nil
}

func asyncAuthoritySealV5(
	origin *AsyncSourceOriginV3,
	binding *AsyncSourceCodeBindingV3,
	cDigest [32]byte,
) [32]byte {
	seal := append([]byte("tetra.async-authority.permit.v5\x00"), origin.seal[:]...)
	seal = append(seal, binding.seal[:]...)
	return sha256.Sum256(append(seal, cDigest[:]...))
}
