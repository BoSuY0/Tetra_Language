package world

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestResolveKnownCallNamePreservesImportPrecedence(t *testing.T) {
	pos := frontend.Position{File: "main.tetra", Line: 3, Col: 4}
	imports := map[string]string{
		"dep":   "lib.worker",
		"carry": ImportSymbolPrefix + "lib.worker.carry",
	}
	for _, test := range []struct {
		name      string
		call      string
		known     []string
		want      string
		wantError string
	}{
		{"namespace", "dep.carry", []string{"lib.worker.carry"}, "lib.worker.carry", ""},
		{"selective", "carry", []string{"lib.worker.carry"}, "lib.worker.carry", ""},
		{"local", "local", []string{"app.main.local"}, "app.main.local", ""},
		{"direct known before alias", "carry", []string{"carry", "lib.worker.carry"}, "carry", ""},
		{
			"module dotted fallback",
			"util.carry",
			[]string{"app.main.util.carry"},
			"app.main.util.carry",
			"",
		},
		{"unknown returned for caller", "absent", nil, "app.main.absent", ""},
		{
			"selective cannot be namespace",
			"carry.extra",
			nil,
			"",
			"selective import 'carry' cannot be used as a namespace",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			known := make(map[string]bool, len(test.known))
			for _, name := range test.known {
				known[name] = true
			}
			got, err := ResolveKnownCallName(
				test.call, func(name string) bool { return known[name] },
				"app.main", imports, pos,
			)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("resolve error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("resolved = %q, error = %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestCollectImportAliasesRejectsDeclarationShadow(t *testing.T) {
	file := &frontend.FileAST{
		Funcs:   []*frontend.FuncDecl{{Name: "worker"}},
		Imports: []frontend.ImportDecl{{Path: "lib.worker", Alias: "worker"}},
	}
	if _, err := CollectImportAliases(file); err == nil ||
		!strings.Contains(err.Error(), "conflicts with declaration") {
		t.Fatalf("import alias shadow error = %v", err)
	}
	file.Imports = []frontend.ImportDecl{{Path: "lib.worker", Items: []string{"worker"}}}
	if _, err := CollectImportAliases(file); err == nil ||
		!strings.Contains(err.Error(), "conflicts with declaration") {
		t.Fatalf("selective import shadow error = %v", err)
	}
}
