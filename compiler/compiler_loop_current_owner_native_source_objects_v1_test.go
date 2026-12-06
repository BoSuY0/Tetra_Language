package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func loopCurrentOwnerNativeSourceObjectPermitForTestV1(
	t *testing.T, mode loopCurrentOwnerNativeFixtureModeV1,
) *loopCurrentOwnerNativeSourceIRPermitV1 {
	t.Helper()
	if mode.initialBytes <= 0 || mode.initialBytes > 4096 ||
		mode.bodyBytes <= 0 || mode.bodyBytes > 4096 || mode.fatal {
		t.Fatal("source-object fixture requires a small nonfatal source case")
	}
	path := filepath.Join(t.TempDir(), "main.tetra")
	if err := os.WriteFile(
		path,
		[]byte(loopCurrentOwnerNativeFixtureSourceV1(mode)),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, BuildOptions{
		Jobs: 1, Emit: EmitExe, Runtime: RuntimeAuto, MemoryRuntimePolicy: MemoryRuntimeV2,
		IslandsDebug: mode.debug, ReleaseOptimize: mode.optimize,
	})
	if err != nil {
		t.Fatal(err)
	}
	return permit
}

func loopCurrentOwnerNativeSourceObjectsForTestV1(
	t *testing.T,
) *loopCurrentOwnerNativeSourceObjectsV1 {
	t.Helper()
	permit := loopCurrentOwnerNativeSourceObjectPermitForTestV1(t,
		loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128})
	result, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.objects) != 1 || len(result.objects[0].Code) == 0 ||
		len(result.objects[0].Relocs) == 0 || result.objects[0].RequirementProfile == nil {
		t.Fatal("real source emission did not produce the expected code-bearing object")
	}
	return result
}

// The emitted machine bytes stay in TOBJ values. This test does not select a
// provider, link an image, write an object, or execute the source loop.
func TestLoopCurrentOwnerNativeSourceObjectsV1Fresh(t *testing.T) {
	t.Parallel()
	modes := loopCurrentOwnerNativeFixtureModesV1()
	if len(modes) != 6 {
		t.Fatal("native source fixture inventory changed")
	}
	for _, mode := range modes[:4] {
		t.Run(mode.name, func(t *testing.T) {
			permit := loopCurrentOwnerNativeSourceObjectPermitForTestV1(t, mode)
			result, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
			if err != nil {
				t.Fatal(err)
			}
			if err := result.verifySourceObjectsV1(); err != nil {
				t.Fatal(err)
			}
			if result.permit != permit || result.lowering != permit.lowering ||
				len(result.plan.Modules) != 1 || len(result.plan.ToCompile) != 1 ||
				len(result.plan.ObjectsByModule) != 1 || len(result.plan.ObjectlessModules) != 0 ||
				len(result.objects) != 1 || len(result.sources) != 1 ||
				len(result.receipt.sourceModules) != 1 || len(result.receipt.modules) != 1 ||
				len(result.stats.CacheHits) != 0 || len(result.stats.CompiledModules) != 1 ||
				len(result.stats.LoweredModules) != 1 {
				t.Fatal("source-only transaction lost its complete cold object inventory")
			}
			object := result.objects[0]
			identity := result.receipt.sourceModules[0]
			if identity.objectless || !identity.compiled || identity.object != object ||
				result.sources[0].ObjectV1() != object ||
				object.Target != permit.target ||
				object.CodegenCacheVariant != permit.selection.CacheDiscriminator() {
				t.Fatal("source-object identity differs from the genuine emitted module")
			}
			wire, err := tobj.MarshalObject(object)
			if err != nil || !bytes.Equal(wire, identity.wire) {
				t.Fatalf("complete source-object wire differs from its receipt: %v", err)
			}
			wantNew, otherNew := runtimeabi.MemoryRuntimeIslandNewV2Symbol,
				runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
			if mode.debug {
				wantNew, otherNew = otherNew, wantNew
			}
			births := 0
			for _, reloc := range object.Relocs {
				if reloc.Name == otherNew {
					t.Fatal("source emission used the other debug-mode constructor symbol")
				}
				if reloc.Name == wantNew {
					births++
				}
			}
			if births != 2 {
				t.Fatalf("emitted source birth sites = %d, want 2", births)
			}
			if err := permit.verifySourceIRV1(); err != nil {
				t.Fatalf("source emission changed the committed source/IR: %v", err)
			}
			if err := refuseLoopCurrentOwnerSelectedOutputV1(
				permit.build.checked,
				permit.state,
			); err == nil {
				t.Fatal("source-object receipt opened ordinary selected output")
			}
		})
	}
}

func TestLoopCurrentOwnerNativeSourceObjectsV1NoCache(t *testing.T) {
	t.Parallel()
	permit := loopCurrentOwnerNativeSourceObjectPermitForTestV1(t,
		loopCurrentOwnerNativeFixtureModeV1{initialBytes: 64, bodyBytes: 128})
	root := permit.build.world.Root
	cachePath := filepath.Join(root, ".tetra_cache")
	// A load returns ELOOP and a store cannot create its directory through this
	// link. Both paths must be bypassed by the genuine typed permit.
	if err := os.Symlink(".tetra_cache", cachePath); err != nil {
		t.Fatal(err)
	}
	result, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.verifySourceObjectsV1(); err != nil {
		t.Fatal(err)
	}
	if len(result.plan.ToCompile) != len(result.plan.Modules) ||
		len(result.stats.CacheHits) != 0 || len(result.stats.CompiledModules) != 1 ||
		len(result.objects) != 1 {
		t.Fatal("source-object emission did not use cold no-cache jobs")
	}
	if target, err := os.Readlink(cachePath); err != nil || target != ".tetra_cache" {
		t.Fatalf("source-object emission changed the cache tripwire: target=%q error=%v", target, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 || entries[0].Name() != ".tetra_cache" ||
		entries[1].Name() != "main.tetra" {
		t.Fatalf("source-object emission wrote an artifact: entries=%v error=%v", entries, err)
	}
}

func TestLoopCurrentOwnerNativeSourceObjectsV1Mutations(t *testing.T) {
	t.Parallel()
	foreign := loopCurrentOwnerNativeSourceObjectsForTestV1(t)
	copy := *foreign
	for _, test := range []struct {
		name   string
		result *loopCurrentOwnerNativeSourceObjectsV1
	}{
		{"nil", nil}, {"zero", &loopCurrentOwnerNativeSourceObjectsV1{}}, {"copied", &copy},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.result.verifySourceObjectsV1(); err == nil {
				t.Fatal("nil, zero, or copied source-object result verified")
			}
		})
	}
	if result, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(nil); result != nil || err == nil {
		t.Fatal("a nil source/IR permit reached source-object preparation")
	}
	type tx = loopCurrentOwnerNativeSourceObjectsV1
	// Authority is bound to pointer identity, so a transaction cannot be cloned.
	// Every case forges this one genuine transaction and restores the exact slot
	// it changed. The check after the table proves that the restores left it
	// genuine, so no case ran on a transaction that was already refused.
	shared := loopCurrentOwnerNativeSourceObjectsForTestV1(t)
	for _, test := range []struct {
		name string
		edit func(*tx) func()
	}{
		{"foreign-permit", func(r *tx) func() { return setForTestV1(&r.permit, foreign.permit) }},
		{"foreign-lowering", func(r *tx) func() {
			return setForTestV1(&r.lowering, foreign.lowering)
		}},
		{"foreign-receipt", func(r *tx) func() { return setForTestV1(&r.receipt, foreign.receipt) }},
		{"receipt-snapshot", func(r *tx) func() {
			return setForTestV1(&r.receipt.snapshot, foreign.receipt.snapshot)
		}},
		{"receipt-core", func(r *tx) func() {
			copy := *r.receipt.checkedSourceReceiptV1
			return setForTestV1(&r.receipt.checkedSourceReceiptV1, &copy)
		}},
		{"source-prefix", func(r *tx) func() { return setForTestV1(&r.sources, nil) }},
		{"missing-source", func(r *tx) func() { return setForTestV1(&r.objects, nil) }},
		{"extra-source", func(r *tx) func() {
			return setForTestV1(&r.objects, append(r.objects, r.objects[0]))
		}},
		{"source-pointer", func(r *tx) func() {
			copy := *r.objects[0]
			return setForTestV1(&r.objects[0], &copy)
		}},
		{"source-code", func(r *tx) func() {
			return setForTestV1(&r.objects[0].Code[0], r.objects[0].Code[0]^1)
		}},
		{"source-rdata", func(r *tx) func() {
			return setForTestV1(&r.objects[0].RData, append(r.objects[0].RData, 1))
		}},
		{"source-data", func(r *tx) func() {
			return setForTestV1(&r.objects[0].Data, append(r.objects[0].Data, 1))
		}},
		{"source-relocation", func(r *tx) func() {
			name := &r.objects[0].Relocs[0].Name
			return setForTestV1(name, *name+"_changed")
		}},
		{"source-target", func(r *tx) func() {
			return setForTestV1(&r.objects[0].Target, "windows-x64")
		}},
		{"source-codegen", func(r *tx) func() {
			return setForTestV1(&r.objects[0].CodegenCacheVariant, "changed")
		}},
		{"source-requirements", func(r *tx) func() {
			return setForTestV1(&r.objects[0].RequirementProfile.Requirements, 0)
		}},
		{"source-module", func(r *tx) func() {
			return setForTestV1(&r.objects[0].Module, "foreign")
		}},
		{"module-inventory", func(r *tx) func() {
			return setForTestV1(&r.plan.Modules, []string{"foreign"})
		}},
		{"missing-job", func(r *tx) func() { return setForTestV1(&r.plan.ToCompile, nil) }},
		{"job-source-hash", func(r *tx) func() {
			hash := &r.plan.ToCompile[0].SrcHash[0]
			return setForTestV1(hash, *hash^1)
		}},
		{"job-dependency-hash", func(r *tx) func() {
			hash := &r.plan.ToCompile[0].DepHash[0]
			return setForTestV1(hash, *hash^1)
		}},
		{"build-tag", func(r *tx) func() {
			return setForTestV1(&r.plan.BuildTag, r.plan.BuildTag+"changed")
		}},
		{"cache-tag", func(r *tx) func() {
			return setForTestV1(&r.plan.ObjectCacheTag, r.plan.ObjectCacheTag+"changed")
		}},
		{"compiled-as-objectless", func(r *tx) func() {
			return setMapEntryForTestV1(r.plan.ObjectlessModules, r.plan.Modules[0], true)
		}},
		{"cache-statistics", func(r *tx) func() {
			return setForTestV1(&r.stats.CacheHits, []string{r.plan.Modules[0]})
		}},
		{"lowered-statistics", func(r *tx) func() {
			return setForTestV1(&r.stats.LoweredModules, nil)
		}},
		{"receipt-compiled-identity", func(r *tx) func() {
			return setForTestV1(&r.receipt.sourceModules[0].compiled, false)
		}},
		{"committed-main", func(r *tx) func() {
			return setForTestV1(&r.permit.lowering.Program.MainIndex, -1)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			undo := test.edit(shared)
			err := shared.verifySourceObjectsV1()
			undo()
			if err == nil {
				t.Fatal("mutated source-object transaction verified")
			}
		})
	}
	if err := shared.verifySourceObjectsV1(); err != nil {
		t.Fatalf("a mutation case left the shared source-object transaction changed: %v", err)
	}
	t.Run("live-source", func(t *testing.T) {
		path := shared.permit.build.world.EntryPath
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(source, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := shared.verifySourceObjectsV1(); err == nil {
			t.Fatal("changed live source retained source-object authority")
		}
	})
	if err := foreign.verifySourceObjectsV1(); err != nil {
		t.Fatalf("another genuine source-object transaction changed: %v", err)
	}
}

// setForTestV1 stores value in *slot and returns the undo that restores the
// previous value. A mutation test uses it to forge one slot of a shared genuine
// transaction and to put that slot back afterwards.
func setForTestV1[T any](slot *T, value T) func() {
	old := *slot
	*slot = value
	return func() { *slot = old }
}

// swapForTestV1 exchanges *left and *right and returns the undo.
func swapForTestV1[T any](left, right *T) func() {
	swap := func() { *left, *right = *right, *left }
	swap()
	return swap
}

// setMapEntryForTestV1 stores value under key and returns the undo that restores
// the previous entry, or its absence.
func setMapEntryForTestV1[K comparable, V any](entries map[K]V, key K, value V) func() {
	old, present := entries[key]
	entries[key] = value
	return func() {
		if present {
			entries[key] = old
		} else {
			delete(entries, key)
		}
	}
}

func TestLoopCurrentOwnerNativeSourceObjectsV1Objectless(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "main.tetra")
	if err := os.Mkdir(filepath.Join(root, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	emptyPath := filepath.Join(root, "lib", "empty.tetra")
	if err := os.WriteFile(emptyPath, []byte("module lib.empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	step, _, ok := strings.Cut(loopCurrentOwnerFacadeSourceV1, "func main() -> Int\n")
	if !ok {
		t.Fatal("canonical source fixture lost its main boundary")
	}
	if err := os.WriteFile(filepath.Join(root, "lib", "step.tetra"),
		[]byte("module lib.step\n"+step), 0o600); err != nil {
		t.Fatal(err)
	}
	source := `module main
import lib.step as steps
import lib.empty as empty
func main() -> Int
uses alloc, islands, mem:
    return steps.step(0)
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, BuildOptions{
		Jobs: 1, Emit: EmitExe, Runtime: RuntimeAuto, MemoryRuntimePolicy: MemoryRuntimeV2,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.verifySourceObjectsV1(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.plan.Modules, []string{"lib.empty", "lib.step", "main"}) ||
		len(result.plan.ToCompile) != 3 || len(result.plan.ObjectsByModule) != 2 ||
		len(result.plan.ObjectlessModules) != 1 || !result.plan.ObjectlessModules["lib.empty"] ||
		len(
			result.objects,
		) != 2 || result.objects[0].Module != "lib.step" || result.objects[1].Module != "main" ||
		len(result.sources) != 2 || len(result.receipt.sourceModules) != 3 ||
		len(result.receipt.modules) != 2 ||
		result.receipt.sourceModules[0].name != "lib.empty" ||
		!result.receipt.sourceModules[0].objectless || !result.receipt.sourceModules[0].compiled ||
		result.receipt.sourceModules[1].name != "lib.step" ||
		result.receipt.sourceModules[1].objectless ||
		result.receipt.sourceModules[2].name != "main" || result.receipt.sourceModules[2].objectless {
		t.Fatal("source-object replay omitted or misplaced the objectless source module")
	}
	result.objects[0], result.objects[1] = result.objects[1], result.objects[0]
	if err := result.verifySourceObjectsV1(); err == nil {
		t.Fatal("reordered code-bearing source objects verified")
	}
	result.objects[0], result.objects[1] = result.objects[1], result.objects[0]
	modules := slices.Clone(result.plan.Modules)
	result.plan.Modules = []string{"lib.step", "main"}
	if err := result.verifySourceObjectsV1(); err == nil {
		t.Fatal("omitted objectless source module verified")
	}
	result.plan.Modules = modules
	result.plan.ObjectlessModules["lib.empty"] = false
	if err := result.verifySourceObjectsV1(); err == nil {
		t.Fatal("changed objectless completion identity verified")
	}
	result.plan.ObjectlessModules["lib.empty"] = true
	if err := result.verifySourceObjectsV1(); err != nil {
		t.Fatalf("restored complete source inventory no longer verifies: %v", err)
	}
	if err := os.WriteFile(emptyPath, []byte("module lib.empty\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := result.verifySourceObjectsV1(); err == nil {
		t.Fatal("changed objectless source bytes retained source-object authority")
	}
}
