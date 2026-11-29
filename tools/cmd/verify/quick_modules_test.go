package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestQuickRunReviewedModuleInputs(t *testing.T) {
	const compilerTest = "compiler/actorwire/frame_test.go"
	const toolsTest = "tools/internal/reportdecode/reportdecode_test.go"
	const body = "package fixture\nimport \"testing\"\n" +
		"func TestChanged(t *testing.T) { t.Log(\"base\") }\n"
	for _, tc := range []struct {
		name, path, dependency, wantPlan, wantImage string
	}{
		{name: "compiler", path: compilerTest},
		{name: "tools", path: toolsTest, dependency: "closure"},
		{name: "unlisted package", path: "cli/internal/symbolgraph/symbolgraph_test.go",
			wantPlan: "unsupported or sensitive"},
		{name: "not in inventory", path: compilerTest, dependency: "inventory",
			wantPlan: "outside the base test inventory"},
		{name: "fixture edit", path: compilerTest, dependency: "fixture-edit",
			wantPlan: "one existing Go test"},
		{name: "renamed file", path: toolsTest, dependency: "rename",
			wantPlan: "one existing Go test"},
		{name: "outside module", path: compilerTest, dependency: "root",
			wantImage: "not in the pinned compiler module"},
		{name: "unreviewed dependency", path: compilerTest, dependency: "outside",
			wantImage: "unreviewed import"},
		{name: "compiler fixtures", path: compilerTest, dependency: "embed",
			wantImage: "unreviewed source or fixture inputs"},
		{name: "inactive test file", path: "compiler/actorwire/frame_windows_test.go",
			wantImage: "not active in the sealed package"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, base := quickRunRepo(t)
			writeAcceptFile(t, root, "tools/go.mod", "module tetra_language/tools\n\ngo 1.26.0\n")
			work := "go 1.26.0\n\nuse (\n .\n ./tools\n"
			if tc.dependency != "root" {
				writeAcceptFile(t, root, "compiler/go.mod",
					"module tetra_language/compiler\n\ngo 1.26.0\n")
				work += " ./compiler\n"
			}
			writeAcceptFile(t, root, "go.work", work+")\n")
			tiersPath := "scripts/ci/test-tiers.json"
			raw, err := os.ReadFile(filepath.Join(root, tiersPath))
			if err != nil {
				t.Fatal(err)
			}
			if tc.dependency != "inventory" {
				writeAcceptFile(t, root, tiersPath, strings.ReplaceAll(string(raw),
					`["./..."]`, `["./...", "./compiler/...", "./tools/..."]`))
			}
			dir := filepath.Dir(tc.path)
			source := "package fixture\n"
			switch tc.dependency {
			case "closure":
				writeAcceptFile(t, root, "internal/strictjson/base.go", "package strictjson\n")
				writeAcceptFile(t, root, "internal/toon/base.go", "package toon\n")
				source += "import (\n _ \"tetra_language/internal/strictjson\"\n" +
					" _ \"tetra_language/internal/toon\"\n)\n"
			case "outside":
				source += "import _ \"tetra_language/internal/number\"\n"
			case "embed":
				source += "import _ \"embed\"\n//go:embed data.txt\nvar data string\n"
			}
			writeAcceptFile(t, root, filepath.Join(dir, "source.go"), source)
			writeAcceptFile(t, root, filepath.Join(dir, "data.txt"), "base fixture\n")
			writeAcceptFile(t, root, tc.path, body)
			base = quickCommit(t, root, base)
			writeAcceptFile(t, root, tc.path, strings.Replace(body, `"base"`, `"candidate"`, 1))
			if tc.dependency == "fixture-edit" {
				writeAcceptFile(t, root, filepath.Join(dir, "data.txt"), "modified fixture\n")
			}
			if tc.dependency == "rename" {
				if err := os.Rename(filepath.Join(root, tc.path),
					filepath.Join(root, dir, "renamed_test.go")); err != nil {
					t.Fatal(err)
				}
			}
			head := quickCommit(t, root, base)
			plan, tests, err := planQuickRun(t.Context(), root, base, head)
			if tc.wantPlan != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantPlan) || len(tests) != 0 {
					t.Fatalf("unexpected plan: %+v, %v", tests, err)
				}
				return
			}
			if err != nil || len(tests) != 1 || tests[0].ID() != "./"+dir+"/TestChanged" {
				t.Fatalf("unexpected named plan: %+v, %v", tests, err)
			}
			b := quickRunBinding{Head: head, Tree: plan.HeadTree, Tests: tests}
			image := slot.Image{GitTree: plan.HeadTree, Digest: "fixture",
				Sealed: true, Level: slot.Full}
			_, err = b.checkImage(t.Context(), root, image)
			if tc.wantImage == "" && err != nil ||
				tc.wantImage != "" && (err == nil || !strings.Contains(err.Error(), tc.wantImage)) {
				t.Fatalf("metadata proof: got %v, want %q", err, tc.wantImage)
			}
		})
	}
}
