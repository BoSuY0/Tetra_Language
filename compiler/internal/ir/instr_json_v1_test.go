package ir

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit/clonecheck"
)

// An instruction holds collection layouts that hold layouts of their own kind,
// so it is filled down to this many lists and pointers. Every field of the
// instruction is set; the innermost layouts are left without their lists.
const instrFillDepthForTestV1 = 4

// requireInstrJSONV1 holds AppendInstrJSONV1 to what json.Marshal returns,
// after whatever the caller's buffer already holds.
func requireInstrJSONV1(t *testing.T, instr *IRInstr, what string) {
	t.Helper()
	want, err := json.Marshal(instr)
	if err != nil {
		t.Fatalf("%s: json.Marshal: %v", what, err)
	}
	got, err := AppendInstrJSONV1([]byte("kept"), instr)
	if err != nil {
		t.Fatalf("%s: AppendInstrJSONV1: %v", what, err)
	}
	if !bytes.Equal(got, append([]byte("kept"), want...)) {
		t.Fatalf("%s:\n got %s\nwant kept%s", what, got, want)
	}
}

// eachJSONLeafForTestV1 visits every value json writes as one piece: a flag,
// a number, a string, a list, a pointer. It goes into structs and arrays, and
// not into lists or pointers.
func eachJSONLeafForTestV1(
	path string,
	value reflect.Value,
	visit func(path string, leaf reflect.Value),
) {
	switch value.Kind() {
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index).Name
			eachJSONLeafForTestV1(path+"."+field, value.Field(index), visit)
		}
	case reflect.Array:
		for index := 0; index < value.Len(); index++ {
			eachJSONLeafForTestV1(path+"[]", value.Index(index), visit)
		}
	default:
		visit(path, value)
	}
}

func TestAppendInstrJSONV1WritesWhatJSONMarshalWrites(t *testing.T) {
	var zero IRInstr
	requireInstrJSONV1(t, &zero, "the zero instruction")

	// Every flag, number and string set on its own.
	changes := 0
	clonecheck.EachChange(t, &zero, func(change string) {
		changes++
		requireInstrJSONV1(t, &zero, "only "+change+" set")
	})
	if changes < 100 {
		t.Fatalf("only %d single changes were tried", changes)
	}

	// Every list empty and not nil, then with one zero element; every pointer
	// set to a zero value.
	containers := 0
	eachJSONLeafForTestV1("IRInstr", reflect.ValueOf(&zero).Elem(),
		func(path string, leaf reflect.Value) {
			switch leaf.Kind() {
			case reflect.Slice:
				containers++
				leaf.Set(reflect.MakeSlice(leaf.Type(), 0, 0))
				requireInstrJSONV1(t, &zero, "only "+path+" set, to an empty list")
				leaf.Set(reflect.MakeSlice(leaf.Type(), 1, 1))
				requireInstrJSONV1(t, &zero, "only "+path+" set, to one zero element")
			case reflect.Pointer:
				containers++
				leaf.Set(reflect.New(leaf.Type().Elem()))
				requireInstrJSONV1(t, &zero, "only "+path+" set, to a zero value")
			}
			leaf.SetZero()
		})
	if containers < 15 {
		t.Fatalf("only %d lists and pointers were tried", containers)
	}

	// Every field set, and then every field changed, cut or cleared on its own.
	var full IRInstr
	clonecheck.FillTo(t, &full, instrFillDepthForTestV1)
	requireInstrJSONV1(t, &full, "the filled instruction")
	clonecheck.EachChange(t, &full, func(change string) {
		requireInstrJSONV1(t, &full, "filled, with "+change+" changed")
	})

	// A function digest writes instructions with an encoder: the same bytes
	// and a newline.
	var stream bytes.Buffer
	if err := json.NewEncoder(&stream).Encode(&full); err != nil {
		t.Fatal(err)
	}
	got, err := AppendInstrJSONV1(nil, &full)
	if err != nil || string(got)+"\n" != stream.String() {
		t.Fatalf("the encoder writes %q, AppendInstrJSONV1 gives %q, %v", &stream, got, err)
	}
}

func TestAppendInstrJSONV1EscapesStringsLikeJSONMarshal(t *testing.T) {
	texts := []string{
		`"`, `\`, `<`, `>`, `&`, `'`, "/", " ", "~", "\x7f", "\x00", "\x1f", "\t", "\n", "\r",
		"\b", "\f", "é", "日本語", "\u2028", "\u2029", "\ufffd", "\xff", "\xc3", "\xe2\x80",
		"\U0001F600", "sha256:0123456789abcdef", "module.func$closure#1", `a"b\c<d>e&f`,
		strings.Repeat("x", 300), strings.Repeat("x", 300) + "\n",
	}
	// Every byte value alone, and inside plain text.
	for value := 0; value < 256; value++ {
		char := string([]byte{byte(value)})
		texts = append(texts, char, "ab"+char+"cd")
	}

	var instr IRInstr
	fields := 0
	eachJSONLeafForTestV1("IRInstr", reflect.ValueOf(&instr).Elem(),
		func(path string, leaf reflect.Value) {
			if leaf.Kind() != reflect.String {
				return
			}
			fields++
			for _, text := range texts {
				leaf.SetString(text)
				requireInstrJSONV1(t, &instr, path+" = "+text)
			}
			leaf.SetString("")
		})
	if fields < 50 {
		t.Fatalf("only %d string fields were tried", fields)
	}

	// The same text in every string field at once.
	for _, text := range texts {
		eachJSONLeafForTestV1("IRInstr", reflect.ValueOf(&instr).Elem(),
			func(_ string, leaf reflect.Value) {
				if leaf.Kind() == reflect.String {
					leaf.SetString(text)
				}
			})
		requireInstrJSONV1(t, &instr, "every string = "+text)
	}

	// Blob bytes of every length up to a few base64 groups, and every value.
	instr = IRInstr{Kind: IRStrLit}
	every := make([]byte, 256)
	for index := range every {
		every[index] = byte(index)
	}
	for length := 0; length <= 9; length++ {
		instr.Str = every[100 : 100+length : 100+length]
		requireInstrJSONV1(t, &instr, "a short blob")
	}
	instr.Str = every
	requireInstrJSONV1(t, &instr, "a blob of every byte value")
}

// Fields are set, cleared and pushed to the ends of their ranges together.
func TestAppendInstrJSONV1OnMixedInstructions(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	for round := 0; round < 600; round++ {
		var instr IRInstr
		clonecheck.FillTo(t, &instr, instrFillDepthForTestV1)
		eachJSONLeafForTestV1("IRInstr", reflect.ValueOf(&instr).Elem(),
			func(_ string, leaf reflect.Value) {
				choice := random.Intn(5)
				switch {
				case choice == 0:
					leaf.SetZero()
				case choice == 1 && leaf.Kind() == reflect.Slice:
					leaf.Set(reflect.MakeSlice(leaf.Type(), 0, 0))
				case choice == 1 && leaf.CanInt():
					leaf.SetInt(-1 << (leaf.Type().Bits() - 1))
				case choice == 2 && leaf.CanInt():
					leaf.SetInt(1<<(leaf.Type().Bits()-1) - 1)
				case choice == 1 && leaf.CanUint():
					leaf.SetUint(1<<leaf.Type().Bits() - 1)
				case choice == 2 && leaf.Kind() == reflect.String:
					leaf.SetString(`<` + leaf.String() + `>`)
				case choice == 2 && leaf.Kind() == reflect.Bool:
					leaf.SetBool(false)
				}
			})
		requireInstrJSONV1(t, &instr, "a mixed instruction")
	}
}

// An instruction with nothing that needs json.Marshal is written into the
// caller's buffer and needs no memory of its own.
func TestAppendInstrJSONV1NeedsNoMemoryForAPlainInstruction(t *testing.T) {
	instr := IRInstr{
		Kind:            IRCall,
		Imm:             -7,
		Imm64:           1 << 40,
		Name:            "module.function",
		ArgSlots:        3,
		CallABIDigest:   "callabi:sha256:0123456789abcdef",
		ProofID:         "proof-1",
		OwnershipDomain: "heap",
		ReleaseKind:     "drop",
		ReleasePlan: IRReleasePlanRefV1{
			PlanID:     "plan-1",
			PlanDigest: "sha256:0123456789abcdef",
			ActionID:   "action-1",
		},
		HasOwnerToken:         true,
		CollectionSlotOffsets: []uint32{0, 8, 16},
		CollectionValueLocals: []int{4, 5},
		Str:                   []byte("text"),
	}
	instr.Pos.File = "src/main.tetra"
	instr.Pos.Line = 12
	instr.Pos.Col = 5
	requireInstrJSONV1(t, &instr, "the plain instruction")

	buffer := make([]byte, 0, 8<<10)
	var err error
	allocations := testing.AllocsPerRun(100, func() {
		buffer, err = AppendInstrJSONV1(buffer[:0], &instr)
	})
	if err != nil || len(buffer) == 0 {
		t.Fatalf("AppendInstrJSONV1 gave %d bytes, %v", len(buffer), err)
	}
	if allocations != 0 {
		t.Fatalf("a plain instruction costs %v allocations, want none", allocations)
	}
}

// hasReleaseAuthorityByComparisonForTestV1 is HasReleaseAuthorityV1 with each
// release plan reference compared against the zero reference.
func hasReleaseAuthorityByComparisonForTestV1(instr *IRInstr) bool {
	return instr.Kind.IsReleaseAuthorityKindV1() ||
		instr.HasOwnerToken || instr.HasConsumeOwnerToken ||
		instr.ReleaseKind != "" ||
		instr.ReleaseLeafPath != "" || instr.ReleaseLeafDescriptor != "" ||
		len(instr.IslandResultPlansV2) != 0 ||
		instr.ReleasePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseProducePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseTransferPlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseConsumePlan != (IRReleasePlanRefV1{})
}

func TestReleasePlanRefIsZeroV1AnswersLikeTheComparison(t *testing.T) {
	var ref IRReleasePlanRefV1
	if !ref.isZeroV1() {
		t.Fatal("the zero reference is not zero")
	}
	changes := 0
	clonecheck.EachChange(t, &ref, func(change string) {
		changes++
		if ref.isZeroV1() || ref == (IRReleasePlanRefV1{}) {
			t.Fatalf("a reference with only %s set is taken for zero", change)
		}
	})
	if changes != reflect.TypeOf(ref).NumField() {
		t.Fatalf("%d fields were tried, the reference has %d",
			changes, reflect.TypeOf(ref).NumField())
	}
	clonecheck.Fill(t, &ref)
	if ref.isZeroV1() {
		t.Fatal("a filled reference is taken for zero")
	}

	// The whole question, for an instruction with one thing set.
	var instr IRInstr
	if instr.HasReleaseAuthorityV1() {
		t.Fatal("the zero instruction carries release authority")
	}
	carriers := 0
	clonecheck.EachChange(t, &instr, func(change string) {
		got, want := instr.HasReleaseAuthorityV1(), hasReleaseAuthorityByComparisonForTestV1(&instr)
		if got != want {
			t.Fatalf("with only %s set: release authority = %v, want %v", change, got, want)
		}
		if got {
			carriers++
		}
	})
	// Four references of ten fields, two token flags, a release kind and two
	// leaf strings.
	if carriers != 4*10+2+1+2 {
		t.Fatalf("%d single fields carry release authority, want 45", carriers)
	}
	for _, kind := range []IRInstrKind{IRDropOwned, IRReleaseAllocation} {
		if instr := (IRInstr{Kind: kind}); !instr.HasReleaseAuthorityV1() {
			t.Fatalf("kind %d carries no release authority", kind)
		}
	}
	planned := IRInstr{IslandResultPlansV2: make([]IRIslandResultPlanV2, 1)}
	if !planned.HasReleaseAuthorityV1() {
		t.Fatal("a result plan carries no release authority")
	}
}
