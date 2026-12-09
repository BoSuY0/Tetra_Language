package selfhostrt

import (
	"bytes"
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/codegen/backend/linux_x86"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	selfhostsource "tetra_language/runtime/selfhost"
)

func TestPreparedRuntimeCacheReusesImmutableLowering(t *testing.T) {
	const target = "linux-x86"
	src, filename, err := selfhostsource.CompatibilityTime(target)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	key := preparedRuntimeKey{
		target:       target,
		filename:     filename,
		sourceSHA256: sha256.Sum256(src),
	}
	preparedRuntimeCache.Delete(key)
	t.Cleanup(func() { preparedRuntimeCache.Delete(key) })

	var firstName string
	var firstInstrKind ir.IRInstrKind
	mutatedFuncIndex := -1
	first, err := BuildEmbeddedSelfHostRuntimeObject(
		target,
		src,
		filename,
		func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
			if len(funcs) == 0 {
				t.Fatal("first codegen received no functions")
			}
			obj, err := linux_x86.CodegenObjectLinuxX86WithDataPrefix(funcs, dataPrefix)
			if err != nil {
				return nil, err
			}
			firstName = funcs[0].Name
			funcs[0].Name = "mutated_by_codegen"
			for index := range funcs {
				if len(funcs[index].Instrs) == 0 {
					continue
				}
				mutatedFuncIndex = index
				firstInstrKind = funcs[index].Instrs[0].Kind
				funcs[index].Instrs[0].Kind = -1
				break
			}
			if mutatedFuncIndex < 0 {
				t.Fatal("first codegen received no instructions")
			}
			return obj, nil
		},
	)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	entryBefore, ok := preparedRuntimeCache.Load(key)
	if !ok {
		t.Fatal("prepared runtime cache has no entry after first build")
	}

	second, err := BuildEmbeddedSelfHostRuntimeObject(
		target,
		src,
		filename,
		func(funcs []ir.IRFunc, dataPrefix [][]byte) (*tobj.Object, error) {
			if len(funcs) == 0 {
				t.Fatal("second codegen received no functions")
			}
			if funcs[0].Name != firstName {
				t.Fatalf("cached function name = %q, want %q", funcs[0].Name, firstName)
			}
			instrs := funcs[mutatedFuncIndex].Instrs
			if len(instrs) == 0 || instrs[0].Kind != firstInstrKind {
				t.Fatal("cached instructions retained a prior codegen mutation")
			}
			return linux_x86.CodegenObjectLinuxX86WithDataPrefix(funcs, dataPrefix)
		},
	)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	entryAfter, ok := preparedRuntimeCache.Load(key)
	if !ok || entryAfter != entryBefore {
		t.Fatal("second build did not reuse the prepared runtime cache entry")
	}
	if first == second || len(first.Code) == 0 || !bytes.Equal(first.Code, second.Code) {
		t.Fatal("cached and uncached lowering did not produce separate, equivalent objects")
	}
}
