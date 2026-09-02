package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"testing"
	"unicode/utf8"

	"tetra_language/compiler/internal/releasecontract"
)

func TestRemoteFunctionContractProjectionIsTotalAndInjective(t *testing.T) {
	base := sampleFunctionContractSig()
	base.ParamOwnership[0] = "owned"
	base.ParamOwnership[1] = "inout"
	base.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{
		{
			Kind: releasecontract.DescriptorRefConcrete,
			DescriptorID: "release:sha256:" +
				"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		nil,
	}
	base.InoutSliceOwnerSummary = map[int]ReturnResourceSummary{
		1: {
			"": {
				{ParamIndex: SummaryParamNone},
				{ParamIndex: SummaryParamUnknown},
				{ParamIndex: 0, ParamPath: ""},
			},
		},
	}

	baseline := projectRemoteFunctionContractBytes(t, "pkg.make", base)
	again := projectRemoteFunctionContractBytes(t, "pkg.make", CloneFuncSig(base))
	if !bytes.Equal(baseline, again) {
		t.Fatal("same canonical contract produced different bytes")
	}
	for _, marker := range [][]byte{
		{0xff, 0xff, 0xff, 0xff},
		{0xff, 0xff, 0xff, 0xfe},
		bytes.Repeat([]byte{0xaa}, 32),
		[]byte("0:0"),
		[]byte("1:0"),
	} {
		if !bytes.Contains(baseline, marker) {
			t.Fatalf("projection omits required marker %x", marker)
		}
	}

	mutations := map[string]func(*FuncSig){
		"none-to-unknown": func(sig *FuncSig) {
			sig.InoutSliceOwnerSummary[1][""] = []ResourceProvenance{
				{ParamIndex: SummaryParamUnknown},
				{ParamIndex: 0},
			}
		},
		"empty-root-path": func(sig *FuncSig) {
			sig.InoutSliceOwnerSummary[1][""][2].ParamPath = "tail"
		},
		"release-digest": func(sig *FuncSig) {
			sig.ParamReleaseDescriptors[0].DescriptorID =
				"release:sha256:" +
					"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"escape-kind": func(sig *FuncSig) {
			sig.ReturnFunctionEscapeKind = CallableEscapeThread
		},
		"field-map-key": func(sig *FuncSig) {
			field := sig.ReturnEnumPayloadFunctions["0:0"]
			delete(sig.ReturnEnumPayloadFunctions, "0:0")
			sig.ReturnEnumPayloadFunctions["2:0"] = field
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := CloneFuncSig(base)
			mutate(&candidate)
			encoded := projectRemoteFunctionContractBytes(t, "pkg.make", candidate)
			if bytes.Equal(baseline, encoded) {
				t.Fatal("unequal canonical contracts produced equal bytes")
			}
		})
	}

	escapeBytes := map[string]bool{}
	for _, escape := range []CallableEscapeKind{
		"", CallableEscapeLocalSnapshot, CallableEscapeHeap,
		CallableEscapeGlobal, CallableEscapeThread,
	} {
		candidate := CloneFuncSig(base)
		candidate.ReturnFunctionEscapeKind = escape
		candidate.ReturnFunctionHandleValue = escape != ""
		encoded := projectRemoteFunctionContractBytes(t, "pkg.make", candidate)
		escapeBytes[string(encoded)] = true
	}
	if len(escapeBytes) != 5 {
		t.Fatalf("escape mapping is not injective: %d unique encodings", len(escapeBytes))
	}
}

func TestRemoteFunctionContractProjectionRejectsInvalidUTF8(t *testing.T) {
	contract, err := ProjectFunctionContractV1("pkg.make", sampleFunctionContractSig())
	if err != nil {
		t.Fatal(err)
	}
	contract.Name = string([]byte{0xff})
	if _, err := encodeRemoteFunctionContractReference(contract); err == nil {
		t.Fatal("invalid UTF-8 unexpectedly encoded")
	}
}

func projectRemoteFunctionContractBytes(t *testing.T, name string, sig FuncSig) []byte {
	t.Helper()
	contract, err := ProjectFunctionContractV1(name, sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	encoded, err := encodeRemoteFunctionContractReference(contract)
	if err != nil {
		t.Fatalf("encode FunctionContractV2Binary: %v", err)
	}
	return encoded
}

type remoteContractWriter struct {
	bytes.Buffer
	err error
}

func encodeRemoteFunctionContractReference(contract FunctionContractV1) ([]byte, error) {
	w := &remoteContractWriter{}
	w.string(contract.Schema)
	w.string(contract.Name)
	w.boolean(contract.Generic)
	w.int32(contract.GenericArity)
	w.boolean(contract.Public)
	w.count(len(contract.Params))
	for _, param := range contract.Params {
		w.param(param)
	}
	w.result(contract.Result)
	w.optional(contract.Throws != nil, func() { w.throws(*contract.Throws) })
	w.boolean(contract.Async)
	w.effects(contract.Effects)
	w.boolean(contract.Policy.NoAlloc)
	w.boolean(contract.Policy.NoBlock)
	w.boolean(contract.Policy.Realtime)
	w.boolean(contract.Policy.HasBudget)
	w.int32(int(contract.Policy.Budget))
	w.boolean(contract.TouchesMutableGlobals)
	w.releaseLifecycle(contract.ReleaseLifecycleUnsupported)
	destinations := make([]int, 0, len(contract.InoutSliceOwnerSummary))
	for destination := range contract.InoutSliceOwnerSummary {
		destinations = append(destinations, destination)
	}
	sort.Ints(destinations)
	w.count(len(destinations))
	for _, destination := range destinations {
		w.int32(destination)
		w.resourceSummary(contract.InoutSliceOwnerSummary[destination])
	}
	if w.err != nil {
		return nil, w.err
	}
	return append([]byte(nil), w.Bytes()...), nil
}

func (w *remoteContractWriter) param(param ParamContractV1) {
	w.string(param.Name)
	w.string(param.Type)
	w.ownership(param.Ownership)
	w.optional(param.Callable != nil, func() { w.callableType(*param.Callable) })
	w.optional(param.ReleaseDescriptor != nil, func() {
		w.releaseRef(*param.ReleaseDescriptor)
	})
}

func (w *remoteContractWriter) result(result ResultContractV1) {
	w.string(result.Type)
	w.ownership(result.Ownership)
	w.optional(result.Callable != nil, func() { w.callableValue(*result.Callable) })
	w.boolean(result.RegionUnknown)
	w.regionSummary(result.RegionSummary)
	w.boolean(result.ResourceUnknown)
	w.resourceSummary(result.ResourceSummary)
	w.resourceSummary(result.OwnerSummary)
	w.optional(result.ReleaseDescriptor != nil, func() {
		w.releaseRef(*result.ReleaseDescriptor)
	})
}

func (w *remoteContractWriter) throws(throws ThrowsContractV1) {
	w.string(throws.Type)
	w.resourceSummary(throws.ResourceSummary)
	w.optional(throws.ReleaseDescriptor != nil, func() {
		w.releaseRef(*throws.ReleaseDescriptor)
	})
}

func (w *remoteContractWriter) callableType(callable CallableTypeContractV1) {
	w.strings(callable.ParamTypes)
	w.count(len(callable.ParamOwnership))
	for _, ownership := range callable.ParamOwnership {
		w.ownership(ownership)
	}
	w.string(callable.ReturnType)
	w.ownership(callable.ReturnOwnership)
	w.string(callable.ThrowsType)
	w.effects(callable.Effects)
}

func (w *remoteContractWriter) callableValue(callable CallableValueContractV1) {
	w.callableType(callable.CallableTypeContractV1)
	w.string(callable.Symbol)
	w.string(callable.ParamName)
	w.captures(callable.Captures)
	w.captures(callable.EscapeCaptures)
	w.boolean(callable.TouchesMutableGlobals)
	w.escape(callable.EscapeKind)
	w.boolean(callable.HandleValue)
	w.fieldMap(callable.Fields)
	w.fieldMap(callable.EnumPayloadFunctions)
	w.fieldMap(callable.EnumPayloadFields)
}

func (w *remoteContractWriter) fieldMap(fields map[string]FunctionFieldContractV1) {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return bytes.Compare(encodedRemoteString(keys[i]), encodedRemoteString(keys[j])) < 0
	})
	w.count(len(keys))
	for _, key := range keys {
		w.string(key)
		w.field(fields[key])
	}
}

func (w *remoteContractWriter) field(field FunctionFieldContractV1) {
	w.callableType(field.CallableTypeContractV1)
	w.string(field.Symbol)
	w.string(field.ParamName)
	w.captures(field.Captures)
	w.captures(field.EscapeCaptures)
	w.boolean(field.TouchesMutableGlobals)
	w.boolean(field.ReturnSnapshotAlias)
	w.boolean(field.DirectSnapshotAlias)
	w.escape(field.EscapeKind)
	w.boolean(field.HandleValue)
}

func (w *remoteContractWriter) captures(captures []ClosureCaptureContractV1) {
	w.count(len(captures))
	for _, capture := range captures {
		w.string(capture.Name)
		w.string(capture.Type)
		w.boolean(capture.Mutable)
	}
}

func (w *remoteContractWriter) regionSummary(summary map[string]int) {
	keys := sortedRemoteStringKeys(summary)
	w.count(len(keys))
	for _, key := range keys {
		w.string(key)
		w.int32(summary[key])
	}
}

func (w *remoteContractWriter) resourceSummary(summary map[string][]ResourceProvenance) {
	keys := sortedRemoteStringKeys(summary)
	w.count(len(keys))
	for _, key := range keys {
		w.string(key)
		rows := append([]ResourceProvenance(nil), summary[key]...)
		sort.Slice(rows, func(i, j int) bool {
			return bytes.Compare(encodedRemoteProvenance(rows[i]),
				encodedRemoteProvenance(rows[j])) < 0
		})
		w.count(len(rows))
		for _, row := range rows {
			w.int32(row.ParamIndex)
			w.string(row.ParamPath)
		}
	}
}

func (w *remoteContractWriter) releaseRef(ref releasecontract.ReleaseDescriptorRefV1) {
	switch ref.Kind {
	case releasecontract.DescriptorRefConcrete:
		w.WriteByte(1)
		const prefix = "release:sha256:"
		if len(ref.DescriptorID) != len(prefix)+64 ||
			ref.DescriptorID[:len(prefix)] != prefix {
			w.fail("invalid concrete release reference")
			return
		}
		for index := len(prefix); index < len(ref.DescriptorID); index += 2 {
			for _, char := range ref.DescriptorID[index : index+2] {
				if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
					w.fail("release digest is not lowercase hexadecimal")
					return
				}
			}
			var value byte
			if _, err := fmt.Sscanf(ref.DescriptorID[index:index+2], "%02x", &value); err != nil {
				w.fail("invalid concrete release digest")
				return
			}
			w.WriteByte(value)
		}
	case releasecontract.DescriptorRefTypeParam:
		w.WriteByte(2)
		if ref.TypeParamIndex == nil {
			w.fail("missing type parameter index")
			return
		}
		w.int32(*ref.TypeParamIndex)
	default:
		w.fail("unknown release reference")
	}
}

func (w *remoteContractWriter) ownership(value string) {
	values := map[string]byte{"owned": 0, "borrow": 1, "inout": 2, "consume": 3}
	if value == "" {
		value = "owned"
	}
	encoded, ok := values[value]
	if !ok {
		w.fail("unknown ownership")
		return
	}
	w.WriteByte(encoded)
}

func (w *remoteContractWriter) escape(value string) {
	values := map[string]byte{
		"": 0, "local-snapshot": 1, "heap": 2, "global": 3, "thread": 4,
	}
	encoded, ok := values[value]
	if !ok {
		w.fail("unknown escape")
		return
	}
	w.WriteByte(encoded)
}

func (w *remoteContractWriter) releaseLifecycle(value string) {
	values := map[string]byte{
		"":                                       0,
		ReleaseLifecycleUnsupportedControlFlowV1: 1,
		ReleaseLifecycleUnsupportedAggregateTransferV1: 2,
		ReleaseLifecycleUnsupportedCleanupFrameV1:      3,
	}
	encoded, ok := values[value]
	if !ok {
		w.fail("unknown release lifecycle")
		return
	}
	w.WriteByte(encoded)
}

func (w *remoteContractWriter) effects(effects []string) {
	names := []string{
		"actors", "alloc", "budget", "capability", "capsule.io",
		"capsule.mem", "control", "io", "islands", "link", "mem",
		"mmio", "privacy", "runtime", "surface", "tasks",
	}
	bits := make(map[string]uint32, len(names))
	for index, name := range names {
		bits[name] = uint32(1) << index
	}
	var mask uint32
	for _, effect := range effects {
		bit, ok := bits[effect]
		if !ok || mask&bit != 0 {
			w.fail("unknown or duplicate effect")
			return
		}
		mask |= bit
	}
	w.uint32(mask)
}

func (w *remoteContractWriter) strings(values []string) {
	w.count(len(values))
	for _, value := range values {
		w.string(value)
	}
}

func (w *remoteContractWriter) string(value string) {
	if !utf8.ValidString(value) || len(value) > 262144 {
		w.fail("invalid remote contract string")
		return
	}
	w.count(len(value))
	w.WriteString(value)
}

func (w *remoteContractWriter) boolean(value bool) {
	if value {
		w.WriteByte(1)
	} else {
		w.WriteByte(0)
	}
}

func (w *remoteContractWriter) optional(present bool, body func()) {
	w.boolean(present)
	if present {
		body()
	}
}

func (w *remoteContractWriter) count(value int) {
	if value < 0 || uint64(value) > math.MaxUint32 {
		w.fail("count overflow")
		return
	}
	w.uint32(uint32(value))
}

func (w *remoteContractWriter) int32(value int) {
	if int64(value) < math.MinInt32 || int64(value) > math.MaxInt32 {
		w.fail("i32 overflow")
		return
	}
	w.uint32(uint32(int32(value)))
}

func (w *remoteContractWriter) uint32(value uint32) {
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], value)
	w.Write(raw[:])
}

func (w *remoteContractWriter) fail(message string) {
	if w.err == nil {
		w.err = fmt.Errorf("FunctionContractV2Binary: %s", message)
	}
}

func sortedRemoteStringKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return bytes.Compare(encodedRemoteString(keys[i]), encodedRemoteString(keys[j])) < 0
	})
	return keys
}

func encodedRemoteString(value string) []byte {
	raw := make([]byte, 4+len(value))
	binary.BigEndian.PutUint32(raw[:4], uint32(len(value)))
	copy(raw[4:], value)
	return raw
}

func encodedRemoteProvenance(value ResourceProvenance) []byte {
	raw := make([]byte, 4)
	binary.BigEndian.PutUint32(raw, uint32(int32(value.ParamIndex)))
	return append(raw, encodedRemoteString(value.ParamPath)...)
}
