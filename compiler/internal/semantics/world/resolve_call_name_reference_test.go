package world

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// resolveCallNameReference is ResolveCallName as it was written before it
// read the name in place: the name is split at every dot first.
func resolveCallNameReference(
	name string,
	module string,
	imports map[string]string,
	pos frontend.Position,
) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		if target, ok := imports[name]; ok {
			if symbol, isSymbol := ImportSymbolTarget(target); isSymbol {
				return symbol, nil
			}
		}
		return QualifyName(module, name), nil
	}
	if target, ok := imports[parts[0]]; ok {
		if _, isSymbol := ImportSymbolTarget(target); isSymbol {
			return "", fmt.Errorf(
				"%s: selective import '%s' cannot be used as a namespace",
				frontend.FormatPos(pos), parts[0],
			)
		}
		if len(parts) < 2 {
			return "", fmt.Errorf(
				"%s: expected '%s.<func>'",
				frontend.FormatPos(pos), parts[0],
			)
		}
		suffix := strings.Join(parts[1:], ".")
		if suffix == "" {
			return "", fmt.Errorf(
				"%s: expected '%s.<func>'",
				frontend.FormatPos(pos), parts[0],
			)
		}
		return target + "." + suffix, nil
	}
	modPath := strings.Join(parts[:len(parts)-1], ".")
	return modPath + "." + parts[len(parts)-1], nil
}

func TestResolveCallNameAnswersLikeSplittingTheName(t *testing.T) {
	pos := frontend.Position{File: "main.tetra", Line: 3, Col: 4}
	imports := map[string]string{
		"dep":   "lib.worker",
		"carry": ImportSymbolPrefix + "lib.worker.carry",
		"":      "lib.nameless",
	}
	// Every name of up to five pieces: a dot, an empty part and each import
	// alias at the start, in the middle and at the end of a name.
	pieces := []string{".", "dep", "carry", "run", "x"}
	names, last := []string{""}, []string{""}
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
	resolved, refused := 0, map[string]int{}
	for _, name := range names {
		for _, module := range []string{"", "app.main"} {
			got, gotErr := ResolveCallName(name, module, imports, pos)
			want, wantErr := resolveCallNameReference(name, module, imports, pos)
			if got != want || (gotErr == nil) != (wantErr == nil) ||
				(gotErr != nil && gotErr.Error() != wantErr.Error()) {
				t.Fatalf("call %q in module %q = %q, %v; splitting gives %q, %v",
					name, module, got, gotErr, want, wantErr)
			}
			switch {
			case gotErr == nil:
				resolved++
			case strings.HasSuffix(gotErr.Error(), "cannot be used as a namespace"):
				refused["selective import"]++
			case strings.HasSuffix(gotErr.Error(), ".<func>'"):
				refused["no function"]++
			default:
				refused[gotErr.Error()]++
			}
		}
	}
	if len(names) != 3906 || resolved < 7000 || refused["selective import"] < 100 ||
		refused["no function"] != 4 || len(refused) != 2 {
		t.Fatalf("the sweep met %d names: %d resolved, refusals %v", len(names), resolved, refused)
	}

	// The answers that pin which part of a name the lookup reads.
	for _, test := range []struct {
		name, module, want, wantErr string
	}{
		{"run", "app.main", "app.main.run", ""},
		{"run", "", "run", ""},
		{"carry", "app.main", "lib.worker.carry", ""},
		{"dep", "app.main", "app.main.dep", ""},
		{"dep.run", "app.main", "lib.worker.run", ""},
		{"dep.deep.run", "app.main", "lib.worker.deep.run", ""},
		{"dep..", "app.main", "lib.worker..", ""},
		{"util.run", "app.main", "util.run", ""},
		{"util.deep.run", "app.main", "util.deep.run", ""},
		{"util.", "app.main", "util.", ""},
		{"dep.", "app.main", "", "main.tetra:3:4: expected 'dep.<func>'"},
		{
			"carry.run", "app.main", "",
			"main.tetra:3:4: selective import 'carry' cannot be used as a namespace",
		},
		{
			"carry.", "app.main", "",
			"main.tetra:3:4: selective import 'carry' cannot be used as a namespace",
		},
	} {
		got, err := ResolveCallName(test.name, test.module, imports, pos)
		if got != test.want || (err == nil) != (test.wantErr == "") ||
			(err != nil && err.Error() != test.wantErr) {
			t.Fatalf("call %q in module %q = %q, %v; want %q, %q",
				test.name, test.module, got, err, test.want, test.wantErr)
		}
	}
}
