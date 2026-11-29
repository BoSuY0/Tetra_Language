package semantics

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	semanticsworld "tetra_language/compiler/internal/semantics/world"
)

// The four references below are the lookups as they were written before they
// scanned the name in place: each one splits the name at every dot first.

func closureReservedNameReferenceV8(name string) bool {
	for _, part := range strings.Split(name, ".") {
		if strings.HasPrefix(part, closureNamespaceV7) {
			return true
		}
	}
	return false
}

func splitLastDottedPartReferenceV1(name string) (string, string, bool) {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return "", "", false
	}
	return strings.Join(parts[:len(parts)-1], "."), parts[len(parts)-1], true
}

func resolveImportedTypeNameReferenceV1(
	name string,
	at frontend.Position,
	module string,
	imports map[string]string,
) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		if target, ok := imports[name]; ok {
			if symbol, isSymbol := importSymbolTarget(target); isSymbol {
				return symbol, nil
			}
		}
		return qualifyName(module, name), nil
	}
	if target, ok := imports[parts[0]]; ok {
		if _, isSymbol := importSymbolTarget(target); isSymbol {
			return "", fmt.Errorf(
				"%s: selective import '%s' cannot be used as a namespace",
				frontend.FormatPos(at),
				parts[0],
			)
		}
		if len(parts) != 2 {
			return "", fmt.Errorf(
				"%s: expected '%s.<type>'",
				frontend.FormatPos(at),
				parts[0],
			)
		}
		return target + "." + parts[1], nil
	}
	return name, nil
}

func resolveFunctionFieldCallReference(
	name string,
	locals map[string]LocalInfo,
) (FunctionFieldInfo, bool, error) {
	if !strings.Contains(name, ".") {
		return FunctionFieldInfo{}, false, nil
	}
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return FunctionFieldInfo{}, false, nil
	}
	local, ok := locals[parts[0]]
	if !ok || len(local.FunctionFields) == 0 {
		return FunctionFieldInfo{}, false, nil
	}
	field, ok := local.FunctionFields[strings.Join(parts[1:], ".")]
	return field, ok, nil
}

// dottedNamesForTestV1 is every name of up to five pieces. The pieces put a
// dot, an empty part, the closure namespace and each import alias at the
// start, in the middle and at the end of a name, alone and repeated.
func dottedNamesForTestV1() []string {
	pieces := []string{
		".", "a", "pkg", "sel", "box", closureNamespaceV7,
		closureNamespaceV7[1:], closureNamespaceV7[:len(closureNamespaceV7)-1],
	}
	names := []string{""}
	last := []string{""}
	for length := 1; length <= 5; length++ {
		next := make([]string, 0, len(last)*len(pieces))
		for _, name := range last {
			for _, piece := range pieces {
				next = append(next, name+piece)
			}
		}
		names = append(names, next...)
		last = next
	}
	return names
}

func TestDottedNameScansAnswerLikeSplittingTheName(t *testing.T) {
	at := frontend.Position{File: "main.tetra", Line: 7, Col: 3}
	imports := map[string]string{
		"pkg": "lib.pkg",
		"sel": semanticsworld.ImportSymbolPrefix + "lib.pkg.sel",
		"":    "lib.nameless",
	}
	locals := map[string]LocalInfo{
		"box": {FunctionFields: map[string]FunctionFieldInfo{
			"a":     {FunctionReturnType: "i32"},
			"a.pkg": {FunctionReturnType: "str"},
			"":      {FunctionReturnType: "bool"},
			".a":    {FunctionReturnType: "u8"},
		}},
		"a":   {FunctionFields: map[string]FunctionFieldInfo{}},
		"pkg": {},
		"":    {FunctionFields: map[string]FunctionFieldInfo{"a": {FunctionReturnType: "i64"}}},
	}

	names := dottedNamesForTestV1()
	reserved, dotted, resolved, refused, fields := 0, 0, 0, map[string]int{}, 0
	for _, name := range names {
		got, want := closureReservedNameV8(name), closureReservedNameReferenceV8(name)
		if got != want {
			t.Fatalf("closure namespace in %q = %v, splitting gives %v", name, got, want)
		} else if got {
			reserved++
		}

		head, last, isDotted := splitLastDottedPartV1(name)
		wantHead, wantLast, wantDotted := splitLastDottedPartReferenceV1(name)
		if head != wantHead || last != wantLast || isDotted != wantDotted {
			t.Fatalf("last part of %q = %q, %q, %v; splitting gives %q, %q, %v",
				name, head, last, isDotted, wantHead, wantLast, wantDotted)
		}
		if isDotted {
			dotted++
		}

		for _, module := range []string{"", "app.main"} {
			got, gotErr := resolveImportedTypeNameV1(name, at, module, imports)
			want, wantErr := resolveImportedTypeNameReferenceV1(name, at, module, imports)
			if got != want || (gotErr == nil) != (wantErr == nil) ||
				(gotErr != nil && gotErr.Error() != wantErr.Error()) {
				t.Fatalf("type %q in module %q = %q, %v; splitting gives %q, %v",
					name, module, got, gotErr, want, wantErr)
			}
			if gotErr != nil {
				switch message := gotErr.Error(); {
				case strings.HasSuffix(message, "cannot be used as a namespace"):
					refused["selective import"]++
				case strings.HasSuffix(message, ".<type>'"):
					refused["nested name"]++
				default:
					refused[message]++
				}
			} else {
				resolved++
			}
		}

		field, found, err := resolveFunctionFieldCall(name, locals)
		wantField, wantFound, wantErr := resolveFunctionFieldCallReference(name, locals)
		if !reflect.DeepEqual(field, wantField) || found != wantFound || err != nil ||
			wantErr != nil {
			t.Fatalf("function field %q = %+v, %v, %v; splitting gives %+v, %v, %v",
				name, field, found, err, wantField, wantFound, wantErr)
		}
		if found {
			fields++
		}
	}
	// The sweep met every kind of answer, many times over.
	if len(names) != 37449 || reserved < 5000 || dotted < 15000 || resolved < 60000 ||
		refused["selective import"] < 1000 || refused["nested name"] < 3000 ||
		len(refused) != 2 || fields != 5 {
		t.Fatalf("the sweep met %d names: %d reserved, %d dotted, %d resolved, refusals %v, "+
			"%d function fields", len(names), reserved, dotted, resolved, refused, fields)
	}
}

// The answers that pin which part of a name each lookup reads.
func TestDottedNameScansReadTheStatedParts(t *testing.T) {
	for name, want := range map[string]bool{
		closureNamespaceV7:                 true,
		closureNamespaceV7 + "env":         true,
		"app." + closureNamespaceV7:        true,
		"app." + closureNamespaceV7 + "1":  true,
		"a.b." + closureNamespaceV7 + ".c": true,
		"x" + closureNamespaceV7:           false,
		"app.x" + closureNamespaceV7:       false,
		closureNamespaceV7[1:]:             false,
		"app":                              false,
		"":                                 false,
	} {
		if got := closureReservedNameV8(name); got != want {
			t.Fatalf("closure namespace in %q = %v, want %v", name, got, want)
		}
	}

	for _, test := range []struct {
		name, head, last string
		dotted           bool
	}{
		{"Color.red", "Color", "red", true},
		{"lib.Color.red", "lib.Color", "red", true},
		{"Color.", "Color", "", true},
		{".red", "", "red", true},
		{"a..b", "a.", "b", true},
		{".", "", "", true},
		{"red", "", "", false},
		{"", "", "", false},
	} {
		head, last, dotted := splitLastDottedPartV1(test.name)
		if head != test.head || last != test.last || dotted != test.dotted {
			t.Fatalf("last part of %q = %q, %q, %v; want %q, %q, %v",
				test.name, head, last, dotted, test.head, test.last, test.dotted)
		}
	}

	at := frontend.Position{File: "main.tetra", Line: 7, Col: 3}
	imports := map[string]string{
		"pkg": "lib.pkg",
		"sel": semanticsworld.ImportSymbolPrefix + "lib.pkg.sel",
	}
	for _, test := range []struct {
		name, module, want, wantErr string
	}{
		{"Thing", "app.main", "app.main.Thing", ""},
		{"Thing", "", "Thing", ""},
		{"sel", "app.main", "lib.pkg.sel", ""},
		{"pkg", "app.main", "app.main.pkg", ""},
		{"pkg.Thing", "app.main", "lib.pkg.Thing", ""},
		{"pkg.", "app.main", "lib.pkg.", ""},
		{"other.Thing", "app.main", "other.Thing", ""},
		{"other.deep.Thing", "app.main", "other.deep.Thing", ""},
		{"pkg.deep.Thing", "app.main", "", "main.tetra:7:3: expected 'pkg.<type>'"},
		{"pkg..", "app.main", "", "main.tetra:7:3: expected 'pkg.<type>'"},
		{
			"sel.Thing", "app.main", "",
			"main.tetra:7:3: selective import 'sel' cannot be used as a namespace",
		},
		{
			"sel.deep.Thing", "app.main", "",
			"main.tetra:7:3: selective import 'sel' cannot be used as a namespace",
		},
	} {
		got, err := resolveImportedTypeNameV1(test.name, at, test.module, imports)
		if got != test.want || (err == nil) != (test.wantErr == "") ||
			(err != nil && err.Error() != test.wantErr) {
			t.Fatalf("type %q in module %q = %q, %v; want %q, %q",
				test.name, test.module, got, err, test.want, test.wantErr)
		}
		// The whole resolver reaches the same answer for a named type.
		ref := frontend.TypeRef{At: at, Kind: frontend.TypeRefNamed, Name: test.name}
		whole, wholeErr := resolveTypeName(&ref, test.module, imports)
		if whole != got || (wholeErr == nil) != (err == nil) ||
			(err != nil && wholeErr.Error() != err.Error()) {
			t.Fatalf("resolveTypeName(%q) = %q, %v; the named-type lookup gives %q, %v",
				test.name, whole, wholeErr, got, err)
		}
	}

	locals := map[string]LocalInfo{
		"box": {FunctionFields: map[string]FunctionFieldInfo{
			"run":       {FunctionReturnType: "i32"},
			"inner.run": {FunctionReturnType: "str"},
		}},
		"bare": {},
	}
	for _, test := range []struct {
		name, want string
		found      bool
	}{
		{"box.run", "i32", true},
		{"box.inner.run", "str", true},
		{"box.inner", "", false},
		{"box.run.inner", "", false},
		{"box", "", false},
		{"run", "", false},
		{"bare.run", "", false},
		{"other.run", "", false},
		{"inner.run", "", false},
	} {
		field, found, err := resolveFunctionFieldCall(test.name, locals)
		if field.FunctionReturnType != test.want || found != test.found || err != nil {
			t.Fatalf("function field %q = %+v, %v, %v; want return type %q, %v",
				test.name, field, found, err, test.want, test.found)
		}
	}
}

// An enum case constructor is named by the enum before the last dot and the
// case after it.
func TestResolveEnumCaseConstructorCallSplitsAtTheLastDot(t *testing.T) {
	at := frontend.Position{File: "main.tetra", Line: 9, Col: 5}
	color := &TypeInfo{Kind: TypeEnum, CaseMap: map[string]EnumCaseInfo{
		"red": {Ordinal: 0}, "blue": {Ordinal: 1},
	}}
	shade := &TypeInfo{Kind: TypeEnum, CaseMap: map[string]EnumCaseInfo{
		"dark": {Ordinal: 2}, "red": {Ordinal: 3},
	}}
	types := map[string]*TypeInfo{
		"app.main.Color": color,
		"lib.pkg.Shade":  shade,
		"app.main.Plain": {Kind: TypeStruct},
		"app.main.red":   {Kind: TypeEnum, CaseMap: map[string]EnumCaseInfo{"Color": {Ordinal: 9}}},
	}
	imports := map[string]string{"pkg": "lib.pkg"}
	for _, test := range []struct {
		call, wantType string
		wantOrdinal    int32
		wantFound      bool
		wantErr        string
	}{
		{"Color.red", "app.main.Color", 0, true, ""},
		{"Color.blue", "app.main.Color", 1, true, ""},
		{"pkg.Shade.dark", "lib.pkg.Shade", 2, true, ""},
		{"pkg.Shade.red", "lib.pkg.Shade", 3, true, ""},
		{"Shade.dark", "lib.pkg.Shade", 2, true, ""},
		{"red.Color", "app.main.red", 9, true, ""},
		{"Color.dark", "", 0, true, "main.tetra:9:5: unknown enum case 'dark' for 'Color'"},
		{"Color.", "", 0, true, "main.tetra:9:5: unknown enum case '' for 'Color'"},
		{"Plain.red", "", 0, false, ""},
		{"Missing.red", "", 0, false, ""},
		{"Color", "", 0, false, ""},
		{"red", "", 0, false, ""},
		{"", "", 0, false, ""},
		{"pkg.deep.Shade.dark", "", 0, false, "main.tetra:9:5: expected 'pkg.<type>'"},
	} {
		call := &frontend.CallExpr{At: at, Name: test.call}
		typeName, info, found, err := resolveEnumCaseConstructorCall(
			call, types, "app.main", imports,
		)
		if typeName != test.wantType || info.Ordinal != test.wantOrdinal ||
			found != test.wantFound ||
			(err == nil) != (test.wantErr == "") || (err != nil && err.Error() != test.wantErr) {
			t.Fatalf("constructor %q = %q, ordinal %d, %v, %v; want %q, ordinal %d, %v, %q",
				test.call, typeName, info.Ordinal, found, err,
				test.wantType, test.wantOrdinal, test.wantFound, test.wantErr)
		}
	}
}
