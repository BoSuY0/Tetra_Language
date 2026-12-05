package compiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	debugelf "debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeabi"
)

func loopCurrentOwnerNativeProvidersForTestV1(
	t *testing.T, mode loopCurrentOwnerNativeFixtureModeV1,
) *loopCurrentOwnerNativeProvidersV1 {
	t.Helper()
	permit := loopCurrentOwnerNativeSourceObjectPermitForTestV1(t, mode)
	source, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := prepareLoopCurrentOwnerNativeProvidersV1(source)
	if err != nil {
		t.Fatal(err)
	}
	assertLoopCurrentOwnerNativeInventoryForTestV1(t, providers, mode)
	return providers
}

func assertLoopCurrentOwnerNativeInventoryForTestV1(
	t *testing.T,
	providers *loopCurrentOwnerNativeProvidersV1,
	mode loopCurrentOwnerNativeFixtureModeV1,
) {
	t.Helper()
	if providers == nil || providers.source == nil || providers.scalarCount != 0 ||
		len(providers.source.objects) != 1 || len(providers.objects) != 5 ||
		len(providers.linkOrigin.Sources) != 1 || len(providers.linkOrigin.Generated) != 4 {
		t.Fatal("canonical source did not retain one source and four Memory providers")
	}
	wantModules := []string{
		runtimeabi.MemoryRuntimeIslandConsumerModuleV2,
		runtimeabi.MemoryRuntimeIslandBackingModuleV1,
		runtimeabi.MemoryRuntimeIslandBootstrapModuleV1,
		runtimeabi.MemoryRuntimeV2Module,
	}
	for index, module := range wantModules {
		object := providers.objects[index+1]
		if object.Module != module || providers.linkOrigin.Generated[index].ObjectV1() != object ||
			object.Target != providers.target ||
			object.CodegenCacheVariant != providers.selection.CacheDiscriminator() {
			t.Fatalf("selected provider %d lost its actual origin, order, target, or selection", index)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil || !bytes.Equal(wire, providers.origin.wires[index+1]) {
			t.Fatalf("retained provider wire differs at %d: %v", index, err)
		}
	}
	profile, err := memrt.ValidateProviderObject(providers.objects[4])
	if err != nil || profile != memrt.MemoryRuntimeProviderProfileV2Full {
		t.Fatalf("last selected provider is not V2Full: %v", err)
	}
	wantNew, otherNew := runtimeabi.MemoryRuntimeIslandNewV2Symbol,
		runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
	if mode.debug {
		wantNew, otherNew = otherNew, wantNew
	}
	births := 0
	for _, relocation := range providers.source.objects[0].Relocs {
		if relocation.Name == runtimeabi.ScalarTrapSymbolV1 {
			t.Fatal("canonical add/compare source unexpectedly requires a scalar trap")
		}
		if relocation.Name == otherNew {
			t.Fatal("source relocation inventory uses the other debug constructor")
		}
		if relocation.Name == wantNew {
			births++
		}
	}
	if births != 2 {
		t.Fatalf("actual source relocation birth sites = %d, want 2", births)
	}
	permit := providers.source.permit
	logical := permit.state.Plan.LoopCurrentOwnerPhisV1[0].Source
	steps, mainCalls := 0, 0
	for _, function := range permit.lowering.Program.Funcs {
		if function.Name == logical.FunctionID {
			steps++
			if len(function.Instrs) != 65 {
				t.Fatalf("canonical step has %d instructions, want 65", len(function.Instrs))
			}
		}
		if function.Name == permit.mainName {
			for _, instruction := range function.Instrs {
				if instruction.Kind == ir.IRCall && instruction.Name == logical.FunctionID {
					mainCalls++
				}
			}
		}
	}
	if steps != 1 || mainCalls != 4 {
		t.Fatalf("canonical step definitions/main calls = %d/%d, want 1/4", steps, mainCalls)
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, permit.state); err == nil {
		t.Fatal("private provider preparation opened the ordinary selected-output fence")
	}
}

// This group selects source and provider TOBJs only in memory. It does not
// invoke the strict linker, render an ELF, write an executable, or execute it.
func TestLoopCurrentOwnerNativeProvidersV1Fresh(t *testing.T) {
	t.Parallel()
	modes := loopCurrentOwnerNativeFixtureModesV1()
	if len(modes) != 6 {
		t.Fatal("canonical fixture inventory changed")
	}
	for _, mode := range modes[:4] {
		t.Run(mode.name, func(t *testing.T) {
			providers := loopCurrentOwnerNativeProvidersForTestV1(t, mode)
			if err := providers.verifyProvidersV1(); err != nil {
				t.Fatal(err)
			}
			if providers.source.origin != providers.origin.sourceOrigin ||
				providers.objects[0] != providers.source.objects[0] ||
				providers.linkOrigin.Sources[0].ObjectV1() != providers.source.objects[0] ||
				providers.mainName != providers.source.permit.mainName {
				t.Fatal("provider selection lost the checked source/main identity")
			}
		})
	}
}

func TestLoopCurrentOwnerNativeProvidersV1Refusals(t *testing.T) {
	t.Parallel()
	providers := loopCurrentOwnerNativeProvidersForTestV1(t,
		loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128})
	sourceCopy := *providers.source
	for _, test := range []struct {
		name   string
		source *loopCurrentOwnerNativeSourceObjectsV1
	}{
		{"nil-source", nil}, {"zero-source", &loopCurrentOwnerNativeSourceObjectsV1{}},
		{"copied-source", &sourceCopy},
	} {
		t.Run(test.name, func(t *testing.T) {
			if result, err := prepareLoopCurrentOwnerNativeProvidersV1(
				test.source,
			); result != nil ||
				err == nil {
				t.Fatal("unissued source-object result reached provider selection")
			}
		})
	}
	providerCopy := *providers
	for _, test := range []struct {
		name      string
		providers *loopCurrentOwnerNativeProvidersV1
	}{
		{"nil-providers", nil}, {"zero-providers", &loopCurrentOwnerNativeProvidersV1{}},
		{"copied-providers", &providerCopy},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.providers.verifyProvidersV1(); err == nil {
				t.Fatal("unissued provider result verified")
			}
		})
	}
	if err := providers.verifyProvidersV1(); err != nil {
		t.Fatalf("refusal changed the genuine provider result: %v", err)
	}
}

func TestLoopCurrentOwnerNativeProvidersV1Mutations(t *testing.T) {
	t.Parallel()
	type tx = loopCurrentOwnerNativeProvidersV1
	mode := loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128}
	foreign := loopCurrentOwnerNativeProvidersForTestV1(t, mode)
	// Authority is bound to pointer identity, so a transaction cannot be cloned.
	// Every case forges this one genuine transaction and restores the exact slot
	// it changed. The check after the table proves that the restores left it
	// genuine, so no case ran on a transaction that was already refused.
	shared := loopCurrentOwnerNativeProvidersForTestV1(t, mode)
	for _, test := range []struct {
		name string
		edit func(*testing.T, *tx) func()
	}{
		{"foreign-origin", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.origin, foreign.origin)
		}},
		{"foreign-source", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.source, foreign.source)
		}},
		{"source-origin", func(_ *testing.T, p *tx) func() {
			copy := *p.source.origin
			return setForTestV1(&p.source.origin, &copy)
		}},
		{"missing-provider", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects, p.objects[:4])
		}},
		{"extra-provider", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects, append(p.objects, p.objects[4]))
		}},
		{"provider-order", func(_ *testing.T, p *tx) func() {
			return swapForTestV1(&p.objects[1], &p.objects[2])
		}},
		{"full-not-last", func(_ *testing.T, p *tx) func() {
			return swapForTestV1(&p.objects[3], &p.objects[4])
		}},
		{"foreign-provider", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[1], foreign.objects[1])
		}},
		{"provider-copy", func(_ *testing.T, p *tx) func() {
			copy := *p.objects[1]
			return setForTestV1(&p.objects[1], &copy)
		}},
		{"source-prefix", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.linkOrigin.Sources, nil)
		}},
		{"generated-origin", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.linkOrigin.Generated, nil)
		}},
		{"main", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.mainName, p.mainName+"_foreign")
		}},
		{"target", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.target, "windows-x64")
		}},
		{"selection", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.selection, buildnative.CodegenSelection{})
		}},
		{"scalar-count", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.scalarCount, 1)
		}},
		{"artifact-ISA", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.artifactISA, "changed")
		}},
		{"source-code", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[0].Code[0], p.objects[0].Code[0]^1)
		}},
		{"consumer-code", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[1].Code[0], p.objects[1].Code[0]^1)
		}},
		{"backing-data", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[2].Data, []byte{1})
		}},
		{"bootstrap-rdata", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[3].RData, []byte{1})
		}},
		{"provider-relocation", func(_ *testing.T, p *tx) func() {
			name := &p.objects[1].Relocs[0].Name
			return setForTestV1(name, *name+"_foreign")
		}},
		{"provider-profile", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[1].RequirementProfile.Requirements, 0)
		}},
		{"provider-target", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[1].Target, "windows-x64")
		}},
		{"provider-variant", func(_ *testing.T, p *tx) func() {
			return setForTestV1(&p.objects[1].CodegenCacheVariant, "foreign")
		}},
		{"full-provider-metadata", func(_ *testing.T, p *tx) func() {
			hash := &p.objects[4].PublicAPIHash
			return setForTestV1(hash, *hash+"changed")
		}},
		{"recaptured-mutated-provider", func(t *testing.T, p *tx) func() {
			undoCode := setForTestV1(&p.objects[1].Code[0], p.objects[1].Code[0]^1)
			generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(p.objects[1])
			if err != nil {
				undoCode()
				t.Fatal(err)
			}
			undoOrigin := setForTestV1(&p.linkOrigin.Generated[0], generated)
			return func() {
				undoOrigin()
				undoCode()
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			undo := test.edit(t, shared)
			err := shared.verifyProvidersV1()
			undo()
			if err == nil {
				t.Fatal("mutated provider transaction verified")
			}
		})
	}
	if err := shared.verifyProvidersV1(); err != nil {
		t.Fatalf("a mutation case left the shared provider transaction changed: %v", err)
	}
	t.Run("live-source", func(t *testing.T) {
		path := shared.source.permit.build.world.EntryPath
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := shared.verifyProvidersV1(); err == nil {
			t.Fatal("changed live source retained provider authority")
		}
	})
	if err := foreign.verifyProvidersV1(); err != nil {
		t.Fatalf("another genuine provider transaction changed: %v", err)
	}
}

func TestLoopCurrentOwnerNativeProvidersV1NoCache(t *testing.T) {
	t.Parallel()
	mode := loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128}
	permit := loopCurrentOwnerNativeSourceObjectPermitForTestV1(t, mode)
	root := permit.build.world.Root
	cachePath := filepath.Join(root, ".tetra_cache")
	if err := os.Symlink(".tetra_cache", cachePath); err != nil {
		t.Fatal(err)
	}
	source, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := prepareLoopCurrentOwnerNativeProvidersV1(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := providers.verifyProvidersV1(); err != nil {
		t.Fatal(err)
	}
	assertLoopCurrentOwnerNativeInventoryForTestV1(t, providers, mode)
	if target, err := os.Readlink(cachePath); err != nil || target != ".tetra_cache" {
		t.Fatalf("provider replay changed the isolated cache tripwire: %q %v", target, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 || entries[0].Name() != ".tetra_cache" ||
		entries[1].Name() != "main.tetra" {
		t.Fatalf("provider replay wrote an artifact: %v %v", entries, err)
	}
	if len(source.stats.CacheHits) != 0 || len(source.plan.ToCompile) != len(source.plan.Modules) {
		t.Fatal("provider replay lost the cold source plan")
	}
}

func TestLoopCurrentOwnerNativeProvidersV1Objectless(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	emptyPath := filepath.Join(root, "lib", "empty.tetra")
	step, _, ok := strings.Cut(loopCurrentOwnerFacadeSourceV1, "func main() -> Int\n")
	if !ok {
		t.Fatal("canonical source fixture lost its main boundary")
	}
	files := map[string]string{
		"lib/empty.tetra": "module lib.empty\n",
		"lib/step.tetra":  "module lib.step\n" + step,
		"main.tetra": `module main
import lib.step as steps
import lib.empty as empty
func main() -> Int
uses alloc, islands, mem:
    return steps.step(0)
`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(
		filepath.Join(root, "main.tetra"),
		BuildOptions{
			Jobs: 1, Emit: EmitExe, Runtime: RuntimeAuto, MemoryRuntimePolicy: MemoryRuntimeV2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	source, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := prepareLoopCurrentOwnerNativeProvidersV1(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := providers.verifyProvidersV1(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(source.plan.Modules, []string{"lib.empty", "lib.step", "main"}) ||
		!source.plan.ObjectlessModules["lib.empty"] || len(source.receipt.sourceModules) != 3 ||
		len(providers.objects) != 6 || len(providers.linkOrigin.Sources) != 2 ||
		len(providers.linkOrigin.Generated) != 4 ||
		providers.objects[0].Module != "lib.step" || providers.objects[1].Module != "main" ||
		providers.objects[5].Module != runtimeabi.MemoryRuntimeV2Module {
		t.Fatal("provider selection lost the ordered code-bearing or objectless source inventory")
	}
	providers.objects[0], providers.objects[1] = providers.objects[1], providers.objects[0]
	if err := providers.verifyProvidersV1(); err == nil {
		t.Fatal("reordered imported source objects verified")
	}
	providers.objects[0], providers.objects[1] = providers.objects[1], providers.objects[0]
	if err := providers.verifyProvidersV1(); err != nil {
		t.Fatalf("restored source order did not verify: %v", err)
	}
	if err := os.WriteFile(emptyPath, []byte("module lib.empty\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := providers.verifyProvidersV1(); err == nil {
		t.Fatal("changed objectless module retained provider authority")
	}
}

// These early refusals cannot reach provider construction, strict linking,
// image rendering, or the ELF writer. The sentinel is an ordinary test file.
func TestLoopCurrentOwnerNativeExecutableV1Unissued(t *testing.T) {
	t.Parallel()
	if image, err := freezeLoopCurrentOwnerNativeExecutableV1(nil); image != nil || err == nil {
		t.Fatal("nil providers reached strict linking")
	}
	if image, err := freezeLoopCurrentOwnerNativeExecutableV1(
		&loopCurrentOwnerNativeProvidersV1{},
	); image != nil ||
		err == nil {
		t.Fatal("zero providers reached strict linking")
	}
	for _, test := range []struct {
		name  string
		image *loopCurrentOwnerNativeExecutableV1
	}{
		{"nil", nil}, {"zero", &loopCurrentOwnerNativeExecutableV1{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sentinel")
			want := []byte("unissued native result must not write")
			if err := os.WriteFile(path, want, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := test.image.verifyExecutableV1(); err == nil {
				t.Fatal("unissued executable verified")
			}
			if err := writeLoopCurrentOwnerNativeExecutableV1(test.image, path); err == nil {
				t.Fatal("unissued executable wrote output")
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("unissued refusal changed the sentinel: %v", err)
			}
		})
	}
}

// Every following test needs separate selected-link authority and a freshly
// audited current-source pair and exact executing test artifact. None skips
// or manufactures a runtime freshness permit from a historical manifest.
func loopCurrentOwnerNativeExecutableForTestV1(
	t *testing.T, mode loopCurrentOwnerNativeFixtureModeV1,
) *loopCurrentOwnerNativeExecutableV1 {
	t.Helper()
	providers := loopCurrentOwnerNativeProvidersForTestV1(t, mode)
	image, err := freezeLoopCurrentOwnerNativeExecutableV1(providers)
	if err != nil {
		t.Fatal(err)
	}
	if err := image.verifyExecutableV1(); err != nil {
		t.Fatal(err)
	}
	return image
}

func assertLoopCurrentOwnerNativeStaticImageForTestV1(
	t *testing.T,
	image *loopCurrentOwnerNativeExecutableV1,
) []byte {
	t.Helper()
	raw := image.image.BytesCopyV3()
	if len(raw) == 0 || sha256.Sum256(raw) != image.digest || image.digest != image.origin.digest {
		t.Fatal("strict frozen image has no retained byte identity")
	}
	file, err := debugelf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if file.Class != debugelf.ELFCLASS64 || file.Machine != debugelf.EM_X86_64 ||
		file.Type != debugelf.ET_EXEC || file.Entry == 0 {
		t.Fatal("frozen output is not the selected static Linux x64 executable")
	}
	entryExecutable := false
	for _, program := range file.Progs {
		if program.Type == debugelf.PT_INTERP || program.Type == debugelf.PT_DYNAMIC ||
			program.Flags&(debugelf.PF_X|debugelf.PF_W) == debugelf.PF_X|debugelf.PF_W {
			t.Fatal("frozen output has a dynamic or writable-executable segment")
		}
		if program.Type == debugelf.PT_LOAD && program.Flags&debugelf.PF_X != 0 &&
			file.Entry >= program.Vaddr && file.Entry-program.Vaddr < program.Filesz {
			entryExecutable = true
		}
	}
	if !entryExecutable {
		t.Fatal("frozen entry is outside the file-backed executable segment")
	}
	return raw
}

func TestLoopCurrentOwnerNativeExecutableV1Freeze(t *testing.T) {
	t.Parallel()
	for _, mode := range loopCurrentOwnerNativeFixtureModesV1()[:4] {
		t.Run(mode.name, func(t *testing.T) {
			image := loopCurrentOwnerNativeExecutableForTestV1(t, mode)
			assertLoopCurrentOwnerNativeStaticImageForTestV1(t, image)
			root := image.providers.source.permit.build.world.Root
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != "main.tetra" {
				t.Fatalf("strict freeze wrote an output artifact: %v %v", entries, err)
			}
		})
	}
}

func TestLoopCurrentOwnerNativeExecutableV1Write(t *testing.T) {
	t.Parallel()
	image := loopCurrentOwnerNativeExecutableForTestV1(t,
		loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128})
	want := assertLoopCurrentOwnerNativeStaticImageForTestV1(t, image)
	diagnostic := image.image.BytesCopyV3()
	diagnostic[0] ^= 1
	if err := image.verifyExecutableV1(); err != nil {
		t.Fatalf("diagnostic byte copy altered frozen authority: %v", err)
	}
	root := t.TempDir()
	output := filepath.Join(root, "loop")
	if err := writeLoopCurrentOwnerNativeExecutableV1(
		image,
		filepath.Join(root, "absent", "loop"),
	); err == nil {
		t.Fatal("writer unexpectedly created an absent destination directory")
	}
	if err := image.verifyExecutableV1(); err != nil {
		t.Fatalf("failed file creation consumed a valid frozen image: %v", err)
	}
	if err := writeLoopCurrentOwnerNativeExecutableV1(image, output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("written bytes differ from the exact frozen image: %v", err)
	}
	info, err := os.Stat(output)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("written executable mode is not 0755: %v", err)
	}
	if err := image.verifyExecutableV1(); err == nil {
		t.Fatal("consumed executable authority verified")
	}
	second := filepath.Join(root, "sentinel")
	sentinel := []byte("one-shot writer must preserve the second output")
	if err := os.WriteFile(second, sentinel, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeLoopCurrentOwnerNativeExecutableV1(image, second); err == nil {
		t.Fatal("consumed image wrote a second output")
	}
	got, err = os.ReadFile(second)
	if err != nil || !bytes.Equal(got, sentinel) {
		t.Fatalf("second-write refusal changed the sentinel: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 {
		t.Fatalf("atomic writer left temporary artifacts: %v %v", entries, err)
	}
}

func TestLoopCurrentOwnerNativeExecutableV1Mutations(t *testing.T) {
	t.Parallel()
	type tx = loopCurrentOwnerNativeExecutableV1
	mode := loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128}
	foreign := loopCurrentOwnerNativeExecutableForTestV1(t, mode)
	// Every case forges this one genuine executable and restores the exact slot
	// it changed. The check after the table proves that the restores left it
	// genuine, so no case ran on an executable that was already refused.
	shared := loopCurrentOwnerNativeExecutableForTestV1(t, mode)
	refused := func(t *testing.T, image *tx) {
		t.Helper()
		root := t.TempDir()
		output := filepath.Join(root, "sentinel")
		want := []byte("pre-write refusal must preserve this file")
		if err := os.WriteFile(output, want, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := image.verifyExecutableV1(); err == nil {
			t.Fatal("mutated executable verified")
		}
		if err := writeLoopCurrentOwnerNativeExecutableV1(image, output); err == nil {
			t.Fatal("mutated executable wrote output")
		}
		got, err := os.ReadFile(output)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("pre-write refusal changed the sentinel: %v", err)
		}
		entries, err := os.ReadDir(root)
		if err != nil || len(entries) != 1 || entries[0].Name() != "sentinel" {
			t.Fatalf("pre-write refusal left an output artifact: %v %v", entries, err)
		}
	}
	for _, test := range []struct {
		name string
		edit func(*tx) (*tx, func())
	}{
		{"copied", func(image *tx) (*tx, func()) {
			copy := *image
			return &copy, func() {}
		}},
		{"foreign-origin", func(image *tx) (*tx, func()) {
			return image, setForTestV1(&image.origin, foreign.origin)
		}},
		{"foreign-providers", func(image *tx) (*tx, func()) {
			return image, setForTestV1(&image.providers, foreign.providers)
		}},
		{"foreign-image", func(image *tx) (*tx, func()) {
			return image, setForTestV1(&image.image, foreign.image)
		}},
		{"image-digest", func(image *tx) (*tx, func()) {
			return image, setForTestV1(&image.digest[0], image.digest[0]^1)
		}},
		{"provider-main", func(image *tx) (*tx, func()) {
			name := &image.providers.mainName
			return image, setForTestV1(name, *name+"_changed")
		}},
		{"provider-code", func(image *tx) (*tx, func()) {
			code := &image.providers.objects[1].Code[0]
			return image, setForTestV1(code, *code^1)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			image, undo := test.edit(shared)
			defer undo()
			refused(t, image)
		})
	}
	if err := shared.verifyExecutableV1(); err != nil {
		t.Fatalf("a mutation case left the shared executable changed: %v", err)
	}
	t.Run("live-source", func(t *testing.T) {
		path := shared.providers.source.permit.build.world.EntryPath
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		refused(t, shared)
	})
	if err := foreign.verifyExecutableV1(); err != nil {
		t.Fatalf("another genuine executable changed: %v", err)
	}
}

func TestLoopCurrentOwnerNativeExecutableV1Runs(t *testing.T) {
	t.Parallel()
	for _, mode := range loopCurrentOwnerNativeFixtureModesV1()[:4] {
		t.Run(mode.name, func(t *testing.T) {
			image := loopCurrentOwnerNativeExecutableForTestV1(t, mode)
			want := assertLoopCurrentOwnerNativeStaticImageForTestV1(t, image)
			root := t.TempDir()
			output := filepath.Join(root, "loop")
			if err := writeLoopCurrentOwnerNativeExecutableV1(image, output); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(output)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("native input differs from the inspected frozen image: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, output)
			command.Dir = root
			command.Env = []string{"PATH=/usr/bin:/bin"}
			command.WaitDelay = 2 * time.Second
			runOutput, err := command.CombinedOutput()
			if ctx.Err() != nil || err != nil || len(runOutput) != 0 ||
				command.ProcessState == nil || !command.ProcessState.Exited() ||
				command.ProcessState.ExitCode() != 0 {
				t.Fatalf("canonical loop run failed: context=%v process=%v state=%v output=%s",
					ctx.Err(), err, command.ProcessState, runOutput)
			}
			t.Logf("canonical step(0), step(1), step(3), step(3): exit=0 output_sha256=%s",
				fmt.Sprintf("%x", sha256.Sum256(got)))
		})
	}
}
