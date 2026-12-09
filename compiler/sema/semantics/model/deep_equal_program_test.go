package model

import (
	"math"
	"reflect"
	"testing"
	"unsafe"
)

// The memo compares signatures with a program, so the program must exist for
// FuncSig: without one every comparison would quietly fall back to reflection.
func TestDeepEqualProgramCoversFuncSig(t *testing.T) {
	if funcSigDeepEqualProgram() == nil {
		t.Fatal("FuncSig has no comparison program")
	}
}

// Every single change that can be made to a signature must make the program
// answer what reflect.DeepEqual answers. The fixture holds a value of every type
// a signature can hold, so a field or a type added later is covered too.
func TestDeepEqualProgramAgreesWithReflectOnEveryFuncSigChange(t *testing.T) {
	var filled FuncSig
	// Each change costs a walk over the whole fixture, and each level of nesting
	// doubles it. Starting three levels down keeps the fixture small; the check
	// below proves it still holds every type.
	fillForTest(reflect.ValueOf(&filled).Elem(), 3)
	possible := make(map[reflect.Type]bool)
	typesOfTypeForTest(reflect.TypeFor[FuncSig](), possible)
	held := make(map[reflect.Type]bool)
	typesOfValueForTest(reflect.ValueOf(&filled).Elem(), held)
	for possibleType := range possible {
		if !held[possibleType] {
			t.Fatalf("the fixture holds no value of type %v", possibleType)
		}
	}
	for name, sig := range map[string]FuncSig{
		"filled": filled,
		"sample": sampleFunctionContractSig(),
		"zero":   {},
	} {
		kept, ok := functionContractDigestMemoCopy(sig)
		if !ok {
			t.Fatalf("%s: the fixture has no copy", name)
		}
		if !reflect.DeepEqual(kept, sig) || !funcSigsDeepEqual(&kept, &sig) ||
			!funcSigsDeepEqual(&sig, &sig) {
			t.Fatalf("%s: the copy is not equal to the fixture", name)
		}
		changes := 0
		forEachInPlaceChangeForTest(
			reflect.ValueOf(&sig).Elem(),
			name,
			false,
			func(path string, shared bool, change func() func()) {
				undo := change()
				want := reflect.DeepEqual(kept, sig)
				got := funcSigsDeepEqual(&kept, &sig)
				reversed := funcSigsDeepEqual(&sig, &kept)
				undo()
				if want {
					t.Fatalf("%s: the change left the signature equal to its copy", path)
				}
				if got != want || reversed != want {
					t.Fatalf("%s: program = %v and %v reversed, reflect.DeepEqual = %v",
						path, got, reversed, want)
				}
				changes++
			},
		)
		if name == "filled" && changes < 200 {
			t.Fatalf("tried %d changes on the filled fixture, want at least 200", changes)
		}
		if !funcSigsDeepEqual(&kept, &sig) {
			t.Fatalf("%s: the cases left the fixture changed", name)
		}
	}
}

// typesOfTypeForTest collects t and every type a value of t can hold.
func typesOfTypeForTest(t reflect.Type, types map[reflect.Type]bool) {
	if types[t] {
		return
	}
	types[t] = true
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		typesOfTypeForTest(t.Elem(), types)
	case reflect.Map:
		typesOfTypeForTest(t.Key(), types)
		typesOfTypeForTest(t.Elem(), types)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			typesOfTypeForTest(t.Field(i).Type, types)
		}
	}
}

// typesOfValueForTest collects the type of value and of every value it holds.
func typesOfValueForTest(value reflect.Value, types map[reflect.Type]bool) {
	types[value.Type()] = true
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			typesOfValueForTest(value.Elem(), types)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			typesOfValueForTest(value.Index(i), types)
		}
	case reflect.Map:
		entries := value.MapRange()
		for entries.Next() {
			typesOfValueForTest(entries.Key(), types)
			typesOfValueForTest(entries.Value(), types)
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			typesOfValueForTest(value.Field(i), types)
		}
	}
}

// A nil slice or map and an empty one are different values to
// reflect.DeepEqual, and two empty ones are equal.
func TestDeepEqualProgramKeepsEmptyAndNilApartInFuncSig(t *testing.T) {
	sigType := reflect.TypeFor[FuncSig]()
	tried := 0
	for i := 0; i < sigType.NumField(); i++ {
		field := sigType.Field(i)
		empty := func() reflect.Value {
			switch field.Type.Kind() {
			case reflect.Slice:
				return reflect.MakeSlice(field.Type, 0, 0)
			case reflect.Map:
				return reflect.MakeMap(field.Type)
			}
			return reflect.Value{}
		}
		if !empty().IsValid() {
			continue
		}
		var none, left, right FuncSig
		reflect.ValueOf(&left).Elem().Field(i).Set(empty())
		reflect.ValueOf(&right).Elem().Field(i).Set(empty())
		for name, pair := range map[string][2]*FuncSig{
			"nil and empty": {&none, &left},
			"empty and nil": {&left, &none},
			"two empty":     {&left, &right},
		} {
			want := reflect.DeepEqual(*pair[0], *pair[1])
			if got := funcSigsDeepEqual(pair[0], pair[1]); got != want {
				t.Fatalf("%s, %s: program = %v, reflect.DeepEqual = %v",
					field.Name, name, got, want)
			}
		}
		tried++
	}
	if tried < 20 {
		t.Fatalf("tried %d slice and map fields, want at least 20", tried)
	}
}

type deepEqualShapesForTest struct {
	Flag    bool
	Wide    int64
	Small   int8
	Count   uint16
	Ratio   float64
	Short   float32
	Name    string
	Bytes   []byte
	Ratios  []float64
	Grid    [3][2]int16
	Words   [2]string
	Next    *deepEqualShapesForTest
	Kids    []deepEqualShapesForTest
	ByName  map[string]deepEqualShapesForTest
	ByRatio map[float64][]string
	Nested  [][]*int
	Empty   struct{}
	hidden  []string
	_       int32
}

// The program must answer what reflect.DeepEqual answers for every kind it
// covers, including the cases where the two differ from a plain comparison: a
// value that is not equal to itself, a nil and an empty slice, shared storage
// and fields outside the exported set.
func TestDeepEqualProgramAgreesWithReflectOnEveryCoveredKind(t *testing.T) {
	program := compileDeepEqualProgram(reflect.TypeFor[deepEqualShapesForTest]())
	if program == nil {
		t.Fatal("the fixture type has no comparison program")
	}
	one, two := 1, 2
	oneAgain := 1
	nan := math.NaN()
	sharedRatios := []float64{nan, 1}
	sharedMap := map[float64][]string{nan: {"x"}}
	base := func() deepEqualShapesForTest {
		return deepEqualShapesForTest{
			Flag:   true,
			Wide:   -7,
			Small:  -3,
			Count:  9,
			Ratio:  1.5,
			Short:  2.5,
			Name:   "name",
			Bytes:  []byte("bytes"),
			Ratios: []float64{1, 2},
			Grid:   [3][2]int16{{1, 2}, {3, 4}, {5, 6}},
			Words:  [2]string{"a", "b"},
			Next:   &deepEqualShapesForTest{Name: "next", Kids: []deepEqualShapesForTest{{Wide: 1}}},
			Kids:   []deepEqualShapesForTest{{Name: "kid"}, {Bytes: []byte{1}}},
			ByName: map[string]deepEqualShapesForTest{
				"k": {Name: "entry", Next: &deepEqualShapesForTest{Count: 1}},
			},
			ByRatio: map[float64][]string{1: {"one"}},
			Nested:  [][]*int{{&one, nil}, nil, {}},
			hidden:  []string{"h"},
		}
	}
	changes := map[string]func(v *deepEqualShapesForTest){
		"nothing":                func(v *deepEqualShapesForTest) {},
		"bool":                   func(v *deepEqualShapesForTest) { v.Flag = false },
		"wide integer":           func(v *deepEqualShapesForTest) { v.Wide = 7 },
		"small integer":          func(v *deepEqualShapesForTest) { v.Small = 3 },
		"unsigned integer":       func(v *deepEqualShapesForTest) { v.Count++ },
		"float":                  func(v *deepEqualShapesForTest) { v.Ratio = 2 },
		"float not a number":     func(v *deepEqualShapesForTest) { v.Ratio = nan },
		"short float":            func(v *deepEqualShapesForTest) { v.Short = 3 },
		"string":                 func(v *deepEqualShapesForTest) { v.Name = "other" },
		"string length":          func(v *deepEqualShapesForTest) { v.Name = "nam" },
		"bytes":                  func(v *deepEqualShapesForTest) { v.Bytes[4] = 'z' },
		"bytes length":           func(v *deepEqualShapesForTest) { v.Bytes = v.Bytes[:4] },
		"bytes nil":              func(v *deepEqualShapesForTest) { v.Bytes = nil },
		"float slice element":    func(v *deepEqualShapesForTest) { v.Ratios[1] = 3 },
		"float slice not number": func(v *deepEqualShapesForTest) { v.Ratios[0] = nan },
		"float slice shared":     func(v *deepEqualShapesForTest) { v.Ratios = sharedRatios },
		"float slice empty":      func(v *deepEqualShapesForTest) { v.Ratios = []float64{} },
		"array element":          func(v *deepEqualShapesForTest) { v.Grid[2][1] = 0 },
		"string array element":   func(v *deepEqualShapesForTest) { v.Words[1] = "c" },
		"pointer nil":            func(v *deepEqualShapesForTest) { v.Next = nil },
		"pointer target":         func(v *deepEqualShapesForTest) { v.Next.Name = "other" },
		"pointer target slice":   func(v *deepEqualShapesForTest) { v.Next.Kids[0].Wide = 2 },
		"pointer equal copy":     func(v *deepEqualShapesForTest) { next := *v.Next; v.Next = &next },
		"slice element":          func(v *deepEqualShapesForTest) { v.Kids[1].Bytes[0] = 2 },
		"slice shorter":          func(v *deepEqualShapesForTest) { v.Kids = v.Kids[:1] },
		"slice nil":              func(v *deepEqualShapesForTest) { v.Kids = nil },
		"slice empty":            func(v *deepEqualShapesForTest) { v.Kids = v.Kids[:0] },
		"map nil":                func(v *deepEqualShapesForTest) { v.ByName = nil },
		"map empty": func(v *deepEqualShapesForTest) {
			v.ByName = map[string]deepEqualShapesForTest{}
		},
		"map another key": func(v *deepEqualShapesForTest) {
			v.ByName["l"] = deepEqualShapesForTest{}
		},
		"map entry": func(v *deepEqualShapesForTest) { v.ByName["k"].Next.Count = 2 },
		"map key not a number": func(v *deepEqualShapesForTest) {
			v.ByRatio = map[float64][]string{nan: {"x"}}
		},
		"map shared":              func(v *deepEqualShapesForTest) { v.ByRatio = sharedMap },
		"nested pointer target":   func(v *deepEqualShapesForTest) { v.Nested[0][0] = &two },
		"nested pointer equal":    func(v *deepEqualShapesForTest) { v.Nested[0][0] = &oneAgain },
		"nested pointer nil":      func(v *deepEqualShapesForTest) { v.Nested[0][0] = nil },
		"nested nil for empty":    func(v *deepEqualShapesForTest) { v.Nested[1] = []*int{} },
		"nested empty for nil":    func(v *deepEqualShapesForTest) { v.Nested[2] = nil },
		"unexported field":        func(v *deepEqualShapesForTest) { v.hidden[0] = "i" },
		"unexported field length": func(v *deepEqualShapesForTest) { v.hidden = nil },
		"blank field": func(v *deepEqualShapesForTest) {
			blank := reflect.TypeFor[deepEqualShapesForTest]().Field(18)
			*(*int32)(unsafe.Add(unsafe.Pointer(v), blank.Offset)) = 5
		},
	}
	if blank := reflect.TypeFor[deepEqualShapesForTest]().Field(18); blank.Name != "_" {
		t.Fatalf("field 18 of the fixture is %q, want the blank field", blank.Name)
	}
	answers := map[bool]int{}
	for leftName, changeLeft := range changes {
		for rightName, changeRight := range changes {
			left, right := base(), base()
			changeLeft(&left)
			changeRight(&right)
			want := reflect.DeepEqual(left, right)
			got := program.equal(unsafe.Pointer(&left), unsafe.Pointer(&right))
			if got != want {
				t.Fatalf("%q against %q: program = %v, reflect.DeepEqual = %v",
					leftName, rightName, got, want)
			}
			answers[want]++
		}
	}
	if answers[true] < 20 || answers[false] < 1000 {
		t.Fatalf("the cases gave %d equal and %d different pairs, want at least 20 and 1000",
			answers[true], answers[false])
	}

	// Bytes between two fields belong to no field and take no part.
	type padded struct {
		Flag bool
		Wide int64
	}
	paddedProgram := compileDeepEqualProgram(reflect.TypeFor[padded]())
	left, right := padded{Flag: true, Wide: 1}, padded{Flag: true, Wide: 1}
	*(*byte)(unsafe.Add(unsafe.Pointer(&left), 1)) = 0xff
	if !reflect.DeepEqual(left, right) || paddedProgram == nil ||
		!paddedProgram.equal(unsafe.Pointer(&left), unsafe.Pointer(&right)) {
		t.Fatal("bytes between two fields changed the comparison")
	}
}

// A type the program cannot read from memory has no program, so its caller
// compares it with reflect.DeepEqual instead.
func TestDeepEqualProgramRefusesWhatItDoesNotCover(t *testing.T) {
	for name, value := range map[string]any{
		"interface":       struct{ Value any }{},
		"function":        struct{ Run func() }{},
		"channel":         struct{ Events chan int }{},
		"complex number":  struct{ Value complex128 }{},
		"unsafe pointer":  struct{ Value unsafe.Pointer }{},
		"behind a slice":  struct{ Values []any }{},
		"behind an array": struct{ Values [2]func() }{},
		"behind pointers": struct{ Value **chan int }{},
		"nested struct":   struct{ Inner struct{ Value any } }{},
	} {
		if compileDeepEqualProgram(reflect.TypeOf(value)) != nil {
			t.Fatalf("%s: got a comparison program", name)
		}
	}
}

func BenchmarkFuncSigsDeepEqual(b *testing.B) {
	sig := sampleFunctionContractSig()
	kept, ok := functionContractDigestMemoCopy(sig)
	if !ok {
		b.Fatal("the fixture has no copy")
	}
	b.Run("program", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !funcSigsDeepEqual(&kept, &sig) {
				b.Fatal("not equal")
			}
		}
	})
	b.Run("reflect", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !reflect.DeepEqual(kept, sig) {
				b.Fatal("not equal")
			}
		}
	})
}
