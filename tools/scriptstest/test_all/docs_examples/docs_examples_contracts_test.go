package docs_examples

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func Test_cheatsheet_docs_example_eco_pack_unpack(t *testing.T) {
	root := repoRoot(t)
	commands := cheatsheetShellCommandsInSection(
		t,
		filepath.Join(root, "docs", "user", "start", "cli_cheatsheet.md"),
		"## Eco And Artifacts",
	)
	snippet := cheatsheetEcoPackUnpackSnippet(t, commands)
	want := []string{
		`tmp_dir="$(mktemp -d)"`,
		`./tetra eco pack --project examples/projects/hello_t4/Capsule.t4 -o "$tmp_dir/package.tdx"`,
		`./tetra eco unpack "$tmp_dir/package.tdx" -C "$tmp_dir/unpacked"`,
		`go run ./tools/cmd/validate-eco-unpack --dir "$tmp_dir/unpacked"`,
	}
	if strings.Join(snippet, "\n") != strings.Join(want, "\n") {
		t.Fatalf(
			"cheatsheet eco pack/unpack docs example is not the validated command form\n"+
				"want:\n%s\ngot:\n%s",
			strings.Join(want, "\n"),
			strings.Join(snippet, "\n"),
		)
	}

	script := filepath.Join(t.TempDir(), "cheatsheet-eco-pack-unpack.sh")
	if err := os.WriteFile(script, []byte(cheatsheetDocsExampleScript(snippet)), 0o755); err != nil {
		t.Fatalf("write docs example script: %v", err)
	}
	cmd := exec.Command("bash", script)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TMPDIR="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cheatsheet eco pack/unpack docs example failed: %v\n%s", err, out)
	}
}

func Test_stdlib_standard_library_guide_tetra_doc_examples_invariant(t *testing.T) {
	root := repoRoot(t)
	guidePath := filepath.Join(root, "docs", "user", "platform", "standard_library_guide.md")
	raw, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatalf("read standard library guide: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"stable\nstdlib modules render as `lib.core.<name>`",
		"experimental stdlib modules render as\n`lib.experimental.<name>`",
		"`examples/flow/flow_hello.tetra`",
		"Need: Slice summation helpers (`sum_i32`, `weighted_sum_i32`, `sum_u8`)",
		"Import: `import lib.core.slices as slices`",
		"Example: `examples/core/data/core_slices_smoke.tetra`",
		"Effects: `mem`",
		"`slices.sum_i32(values)`",
		"`slices.weighted_sum_i32(values)`",
		"`slices.sum_u8(values)`",
		"Need: ASCII length, ASCII sum, and empty checks (`ascii_len`, `ascii_sum`, `is_empty`)",
		"Import: `import lib.core.strings as strings`",
		"Example: `examples/core/data/core_strings_smoke.tetra`",
		"Effects: none",
		"`strings.ascii_len(value)`",
		"`strings.ascii_sum(value)`",
		"`strings.is_empty(value)`",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("standard_library_guide missing generated-docs naming invariant %q", want)
		}
	}
	for _, forbidden := range []string{
		"Slice length and first/fallback helpers",
		"String length and prefix-style helpers",
		"prefix-style helpers",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf(
				"standard_library_guide contains outdated slices/strings wording %q",
				forbidden,
			)
		}
	}

	commands := markdownShellCommandsInSection(t, guidePath, "## Verification")
	workflow := strings.Join(commands, "\n")
	for _, want := range []string{
		`./tetra doc \`,
		`lib/core \`,
		`lib/experimental \`,
		`examples/core/memory/core_capability_smoke.tetra \`,
		`examples/core/data/core_math_smoke.tetra \`,
		`> reports/stdlib-api-docs.md`,
		`go run ./tools/cmd/validate-api-docs --docs reports/stdlib-api-docs.md`,
		`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`,
		`./tetra doc examples > reports/examples-docs.md`,
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf(
				"standard_library_guide verification workflow missing %q in commands:\n%s",
				want,
				workflow,
			)
		}
	}
	stdlibDocs := workflow[:strings.Index(
		workflow,
		`go run ./tools/cmd/validate-api-docs --docs reports/stdlib-api-docs.md`,
	)]
	if strings.Contains(stdlibDocs, "./tetra doc examples") ||
		!strings.Contains(stdlibDocs, "lib/core") ||
		!strings.Contains(stdlibDocs, "lib/experimental") {
		t.Fatalf(
			"standard_library_guide stdlib docs workflow must document lib/core and "+
				"lib/experimental before examples-only docs:\n%s",
			workflow,
		)
	}
}

func Test_core_capability_smoke_examples_index_invariant(t *testing.T) {
	root := repoRoot(t)
	examplePath := filepath.Join(root, "examples", "core", "memory", "core_capability_smoke.tetra")
	rawExample, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read core capability smoke example: %v", err)
	}
	example := string(rawExample)
	for _, want := range []string{
		"module examples.core.memory.core_capability_smoke",
		"import lib.core.capability as capability",
		"uses alloc, capability, io, mem, mmio:",
		"unsafe:",
		"let mem_cap: cap.mem = capability.mem()",
		"let io_cap: cap.io = capability.io()",
		"let stored: UInt8 = core.store_u8(mem_ptr, 17, mem_cap)",
		"let written: Int = core.mmio_write_i32(io_ptr, 25, io_cap)",
		"return out",
	} {
		if !strings.Contains(example, want) {
			t.Fatalf("core capability smoke example missing %q", want)
		}
	}

	rawIndex, err := os.ReadFile(
		filepath.Join(root, "docs", "user", "reference", "examples_index.md"),
	)
	if err != nil {
		t.Fatalf("read examples index: %v", err)
	}
	index := string(rawIndex)
	for _, want := range []string{
		"Example: `examples/core/memory/core_capability_smoke.tetra`",
		"Purpose: Current core capability token acquisition smoke for `cap.mem` and `cap.io`.",
		"Target group: native",
		"Expected behavior: exits 42 using only caller-owned heap memory and local MMIO storage;",
		"imply host permission grant",
	} {
		if !strings.Contains(index, want) {
			t.Fatalf("examples index missing capability smoke row %q", want)
		}
	}
}

func Test_examples_index_has_rows_for_every_core_smoke(t *testing.T) {
	root := repoRoot(t)
	coreSmokes, err := filepath.Glob(
		filepath.Join(root, "examples", "core", "*", "core_*_smoke.tetra"),
	)
	if err != nil {
		t.Fatalf("glob core smoke examples: %v", err)
	}
	if len(coreSmokes) == 0 {
		t.Fatal("no core smoke examples found")
	}
	rawIndex, err := os.ReadFile(
		filepath.Join(root, "docs", "user", "reference", "examples_index.md"),
	)
	if err != nil {
		t.Fatalf("read examples index: %v", err)
	}
	rows := examplesIndexRowsByPath(string(rawIndex))
	for _, examplePath := range coreSmokes {
		rel, err := filepath.Rel(root, examplePath)
		if err != nil {
			t.Fatalf("relative path for %s: %v", examplePath, err)
		}
		rel = filepath.ToSlash(rel)
		row, ok := rows[rel]
		if !ok {
			t.Fatalf("examples index missing core smoke row for %s", rel)
		}
		if row.purpose == "" {
			t.Fatalf("examples index core smoke row for %s missing purpose", rel)
		}
		if !strings.Contains(row.target, "native") && !strings.Contains(row.target, "wasm") {
			t.Fatalf(
				"examples index core smoke row for %s has invalid target group %q",
				rel,
				row.target,
			)
		}
		expected := strings.ToLower(row.expected)
		if !strings.Contains(expected, "exits ") &&
			!strings.Contains(expected, "build-only") &&
			!strings.Contains(expected, "check-only") {
			t.Fatalf(
				"examples index core smoke row for %s missing expected behavior: %q",
				rel,
				row.expected,
			)
		}
	}
}
