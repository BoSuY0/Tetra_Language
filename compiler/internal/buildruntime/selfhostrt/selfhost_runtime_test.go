package selfhostrt

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func TestPreparedRuntimeCacheReusesImmutableLowering(t *testing.T) {
	src, err := os.ReadFile(filepath.FromSlash("../../../selfhostrt/time_ilp32.tetra"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	const target = "linux-x86"
	const filename = "<test cached selfhost time_ilp32>"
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
		func(funcs []ir.IRFunc, _ [][]byte) (*tobj.Object, error) {
			if len(funcs) == 0 {
				t.Fatal("first codegen received no functions")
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
			return &tobj.Object{Code: []byte{0x01}}, nil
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
		func(funcs []ir.IRFunc, _ [][]byte) (*tobj.Object, error) {
			if len(funcs) == 0 {
				t.Fatal("second codegen received no functions")
			}
			if funcs[0].Name != firstName {
				t.Fatalf("cached function name = %q, want %q", funcs[0].Name, firstName)
			}
			if funcs[mutatedFuncIndex].Instrs[0].Kind != firstInstrKind {
				t.Fatal("cached instructions retained a prior codegen mutation")
			}
			return &tobj.Object{Code: []byte{0x02}}, nil
		},
	)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	entryAfter, ok := preparedRuntimeCache.Load(key)
	if !ok || entryAfter != entryBefore {
		t.Fatal("second build did not reuse the prepared runtime cache entry")
	}
	if first == second || first.Code[0] != 0x01 || second.Code[0] != 0x02 {
		t.Fatal("codegen results were shared or replaced across cached builds")
	}
}
