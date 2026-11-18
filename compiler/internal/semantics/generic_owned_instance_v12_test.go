package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const genericOwnedOptionalPairV12 = `struct ThrowPair:
    data: []u8
    text: String
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> ThrowPair? throws Failure uses alloc, mem:
    let pair: ThrowPair = ThrowPair(data: fill(), text: "abc".copy())
    if fail:
        throw Failure.failed
    let result: ThrowPair? = pair
    return result
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: ThrowPair? = try make(0, fail)
    if let pair = value:
        return pair.data.len + pair.text.len - 11
    return 1
func main() -> Int:
    return 0
`

const genericOwnedHeapEnumV12 = `enum Failure:
    case failed
enum Packet:
    case pair([]u8, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> Packet throws Failure uses alloc, mem:
    let left: []u8 = fill()
    let right: []u8 = fill()
    if fail:
        throw Failure.failed
    return Packet.pair(left, right)
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: Packet = try make(0, fail)
    match value:
    case Packet.pair(left, right):
        return left.len + right.len - 16
    case Packet.empty:
        return 1
func main() -> Int:
    return 0
`

func checkGenericOwnedInstanceV12(
	t *testing.T, source string,
) (*CheckedProgram, *frontend.FileAST) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "generic-owned-instance-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked, file
}

func genericOwnedTemplateAndInstanceV12(
	t *testing.T, checked *CheckedProgram, file *frontend.FileAST,
) (*frontend.FuncDecl, *CheckedFunc) {
	t.Helper()
	var template *frontend.FuncDecl
	for _, fn := range file.Funcs {
		if fn != nil && len(fn.TypeParams) == 1 && fn.HasThrows && len(fn.Params) == 2 {
			if template != nil {
				t.Fatal("more than one structural generic throwing template")
			}
			template = fn
		}
	}
	if template == nil {
		t.Fatal("generic throwing template is absent")
	}

	var instance *CheckedFunc
	for index := range checked.Funcs {
		candidate := &checked.Funcs[index]
		decl := candidate.Decl
		if decl == nil || decl.Pos != template.Pos || len(decl.TypeParams) != 0 ||
			!decl.HasThrows || len(decl.Params) != 2 {
			continue
		}
		if instance != nil {
			t.Fatal("more than one structural monomorphic instance")
		}
		instance = candidate
	}
	if instance == nil {
		t.Fatal("monomorphic instance is absent")
	}
	return template, instance
}

func genericOwnedTryCallerV12(fn *frontend.FuncDecl) bool {
	if fn == nil || !fn.HasThrows || len(fn.Params) != 1 {
		return false
	}
	for _, raw := range fn.Body {
		stmt, ok := raw.(*frontend.LetStmt)
		if !ok {
			continue
		}
		if _, ok := stmt.Value.(*frontend.TryExpr); ok {
			return true
		}
	}
	return false
}

func TestGenericOwnedInstancesUseConcreteThrowingProofV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{name: "optional owned pair", source: genericOwnedOptionalPairV12},
		{name: "heap enum", source: genericOwnedHeapEnumV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, file := checkGenericOwnedInstanceV12(t, row.source)
			template, instance := genericOwnedTemplateAndInstanceV12(t, checked, file)

			templateSig := checked.FuncSigs[checkedFuncFullName(file.Module, template)]
			if !templateSig.Generic || templateSig.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedAggregateTransferV1 {
				t.Fatalf("generic template signature = %#v", templateSig)
			}
			if instance.Decl.Params[0].Type.Name == "T" {
				t.Fatal("instance kept an unresolved type parameter")
			}
			instanceSig := checked.FuncSigs[instance.Name]
			if instanceSig.Generic || instanceSig.ReleaseLifecycleUnsupported != "" {
				t.Fatalf("monomorphic instance signature = %#v", instanceSig)
			}
			if !ThrowingHeapSumFrameProducerV12(instanceSig, checked.Types) {
				t.Fatalf("concrete throwing result proof is absent: %#v", instanceSig)
			}

			callers := 0
			for _, candidate := range checked.Funcs {
				if !genericOwnedTryCallerV12(candidate.Decl) {
					continue
				}
				callers++
				if got := checked.FuncSigs[candidate.Name].ReleaseLifecycleUnsupported; got != "" {
					t.Fatalf("concrete caller quarantine = %q", got)
				}
			}
			if callers != 1 {
				t.Fatalf("structural try callers = %d, want 1", callers)
			}
		})
	}
}

func TestGenericOwnedThrowingOwnerInputKeepsQuarantineV12(t *testing.T) {
	const source = `struct Pair<T>:
    first: T
    second: String
enum Failure:
    case failed
func make<T>(first: consume T, fail: Bool) -> Pair<T>? throws Failure uses alloc, mem:
    let pair: Pair<T> = Pair<T>(first: first, second: "abc".copy())
    if fail:
        throw Failure.failed
    let result: Pair<T>? = pair
    return result
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let source: []u8 = core.make_u8(8)
    let value: Pair<[]u8>? = try make(source, fail)
    if let pair = value:
        return pair.first.len + pair.second.len - 11
    return 1
func main() -> Int:
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "generic-owned-owner-input-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	callers := 0
	for _, candidate := range checked.Funcs {
		if !genericOwnedTryCallerV12(candidate.Decl) {
			continue
		}
		callers++
		got := checked.FuncSigs[candidate.Name].ReleaseLifecycleUnsupported
		if got != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf("owner-input caller quarantine = %q", got)
		}
	}
	if callers != 1 {
		t.Fatalf("structural try callers = %d, want 1", callers)
	}
}

const genericInstantiatedConstructorProofSourceV12 = `struct Box<T>:
    value: T
struct Pair<A, B>:
    first: A
    second: B
struct TextBox:
    value: String
enum TextPacket:
    case text(String)
    case empty
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func make_pair<A, B>(first: consume A, second: consume B) -> Pair<A, B>:
    return Pair<A, B>(first: first, second: second)
func make_text_box<T>(value: consume T) -> TextBox:
    return TextBox(value: value)
func make_packet<T>(value: consume T) -> TextPacket:
    return TextPacket.text(value)
func step() -> Int uses alloc, mem:
    let box_source: String = "box".copy()
    let box: Box<String> = wrap(box_source)
    let scalar_source: String = "scalar".copy()
    let scalar: Int = 6
    let scalar_pair: Pair<String, Int> = make_pair(scalar_source, scalar)
    let left: String = "left".copy()
    let right: String = "right".copy()
    let owned_pair: Pair<String, String> = make_pair(left, right)
    let fixed_source: String = "fixed".copy()
    let fixed: TextBox = make_text_box(fixed_source)
    let packet_source: String = "packet".copy()
    let packet: TextPacket = make_packet(packet_source)
    return 0
func main() -> Int:
    return 0
`

func TestGenericInstantiatedConstructorProofV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(
		t, genericInstantiatedConstructorProofSourceV12,
	)
	want := map[string]int{
		"value\x00str\x00value":   2,
		"first\x00str\x00first":   2,
		"second\x00str\x00second": 1,
		"text.0\x00str\x00value":  1,
	}
	got := map[string]int{}
	proofs := 0
	var scalarPair *CheckedFunc
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		proof, proved := CheckedInstantiatedOwnedConstructorReturnV12(
			*fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved {
			continue
		}
		proofs++
		if proof.ReturnDescriptorID == "" || proof.ReturnPosition.Line <= 0 {
			t.Fatalf("incomplete constructor proof: %#v", proof)
		}
		for _, leaf := range proof.Leaves {
			key := leaf.ReturnPath + "\x00" + leaf.TypeName + "\x00" + leaf.ParameterName
			got[key]++
			if leaf.ParameterDescriptorID == "" ||
				leaf.ParameterDescriptorID != leaf.LeafDescriptorID {
				t.Fatalf("inexact constructor leaf: %#v", leaf)
			}
		}
		if len(proof.Leaves) == 1 && proof.Leaves[0].ReturnPath == "first" {
			scalarPair = fn
		}
	}
	if proofs != 5 {
		t.Fatalf("constructor proofs = %d, want 5", proofs)
	}
	for key, count := range want {
		if got[key] != count {
			t.Fatalf("constructor leaf %q count = %d, want %d", key, got[key], count)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("constructor leaf set = %v, want %v", got, want)
	}
	templates := 0
	for _, sig := range checked.FuncSigs {
		if !sig.Generic {
			continue
		}
		templates++
		if sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf("generic template quarantine = %q", sig.ReleaseLifecycleUnsupported)
		}
	}
	if templates != 4 {
		t.Fatalf("generic templates = %d, want 4", templates)
	}
	if scalarPair == nil {
		t.Fatal("mixed scalar constructor proof is absent")
	}

	badDescriptorFuncs := make(map[string]FuncSig, len(checked.FuncSigs))
	for name, sig := range checked.FuncSigs {
		badDescriptorFuncs[name] = sig
	}
	badSig := badDescriptorFuncs[scalarPair.Name]
	badSig.ParamReleaseDescriptors = append(
		badSig.ParamReleaseDescriptors[:0:0], badSig.ParamReleaseDescriptors...,
	)
	badSig.ParamReleaseDescriptors[0] = nil
	badDescriptorFuncs[scalarPair.Name] = badSig
	if _, proved := CheckedInstantiatedOwnedConstructorReturnV12(
		*scalarPair, badDescriptorFuncs, checked.Types, checked.ReleaseDescriptors,
	); proved {
		t.Fatal("constructor proof accepted a missing parameter descriptor")
	}

	badSyntax := *scalarPair
	decl := *scalarPair.Decl
	decl.Body = append(decl.Body[:0:0], decl.Body...)
	ret := *decl.Body[0].(*frontend.ReturnStmt)
	literal := *ret.Value.(*frontend.StructLitExpr)
	literal.Fields = append(literal.Fields[:0:0], literal.Fields...)
	for index := range literal.Fields {
		if literal.Fields[index].Name == "first" {
			literal.Fields[index].Value = &frontend.IdentExpr{
				At: literal.Fields[index].At, Name: "second",
			}
		}
	}
	ret.Value = &literal
	decl.Body[0] = &ret
	badSyntax.Decl = &decl
	if _, proved := CheckedInstantiatedOwnedConstructorReturnV12(
		badSyntax, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	); proved {
		t.Fatal("constructor proof accepted a mismatched leaf source")
	}
}

const genericOptionalPayloadProofSourceV12 = `struct TextBox:
    value: String
enum TextPacket:
    case text(String)
    case empty
func make_option<T>(value: consume T) -> T?:
    return value
func choose<T>(value: consume T, keep: Bool) -> T?:
    if keep:
        return value
    drop(value)
    return none
func step() -> Int uses alloc, mem:
    let text_source: String = "text".copy()
    let text: String? = make_option(text_source)
    let bytes_source: []u8 = core.make_u8(8)
    let bytes: []u8? = make_option(bytes_source)
    let box_source: TextBox = TextBox(value: "box".copy())
    let box: TextBox? = make_option(box_source)
    let packet_source: TextPacket = TextPacket.text("packet".copy())
    let packet: TextPacket? = make_option(packet_source)
    let early_text_source: String = "early".copy()
    let early_text: String? = choose(early_text_source, true)
    let early_bytes_source: []u8 = core.make_u8(8)
    let early_bytes: []u8? = choose(early_bytes_source, true)
    return 0
func main() -> Int:
    return 0
`

func TestGenericOptionalPayloadProofV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(t, genericOptionalPayloadProofSourceV12)
	wantTypes := map[string]int{"str": 2, "[]u8": 2, "TextBox": 1, "TextPacket": 1}
	gotTypes := map[string]int{}
	proofs := 0
	var selected CheckedFunc
	var selectedProof OptionalPayloadReturnProofV12
	for _, fn := range checked.Funcs {
		proof, proved := CheckedOptionalPayloadReturnV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved {
			continue
		}
		proofs++
		gotTypes[proof.ParameterType]++
		if proof.ParameterDescriptorID == "" || proof.ReturnDescriptorID == "" ||
			proof.ParameterDescriptorID == proof.ReturnDescriptorID ||
			len(proof.PayloadReturnPositions) != 1 {
			t.Fatalf("incomplete optional payload proof: %#v", proof)
		}
		if checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported != "" {
			t.Fatalf("proved optional clone %s stayed quarantined", fn.Name)
		}
		if selected.Name == "" && proof.ParameterType == "str" {
			selected, selectedProof = fn, proof
		}
	}
	if proofs != 6 {
		t.Fatalf("optional payload proofs = %d, want 6", proofs)
	}
	for name, count := range wantTypes {
		if gotTypes[name] != count {
			t.Fatalf("optional payload %q count = %d, want %d", name, gotTypes[name], count)
		}
	}
	if len(gotTypes) != len(wantTypes) {
		t.Fatalf("optional payload types = %v, want %v", gotTypes, wantTypes)
	}
	if got := checked.FuncSigs["step"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("exact optional caller quarantine = %q", got)
	}
	templates := 0
	for _, sig := range checked.FuncSigs {
		if !sig.Generic {
			continue
		}
		templates++
		if sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf("generic optional template quarantine = %q", sig.ReleaseLifecycleUnsupported)
		}
	}
	if templates != 2 {
		t.Fatalf("generic optional templates = %d, want 2", templates)
	}
	if selected.Name == "" {
		t.Fatal("String optional payload proof is absent")
	}

	tampered := append(checked.ReleaseDescriptors[:0:0], checked.ReleaseDescriptors...)
	changed := false
	for index := range tampered {
		if tampered[index].ID != selectedProof.ReturnDescriptorID {
			continue
		}
		tampered[index].Children = append(
			tampered[index].Children[:0:0], tampered[index].Children...,
		)
		tampered[index].Children[0].DescriptorID = "release:forged"
		changed = true
	}
	if !changed {
		t.Fatal("optional result descriptor was not found")
	}
	if _, proved := CheckedOptionalPayloadReturnV12(
		selected, checked.FuncSigs, checked.Types, tampered,
	); proved {
		t.Fatal("optional proof accepted a mismatched payload descriptor")
	}
}
