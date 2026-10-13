//go:build linux && amd64

package memrt

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is an isolated DENIAL-ONLY executable. It contains no Memory root,
// lifecycle/RTM authority, FS fixture, source record, generation issuer or FD.
// Every foreign continuation resolves to a non-CALL UD2 sentinel. Success of
// this test means the real Memory bodies returned STALE before dereferencing
// any absent authority. It cannot prove positive startup or native provenance.
func actorNativeWrongOriginELFForTestV2(t *testing.T, object *tobj.Object, names []string) string {
	t.Helper()
	e := &x64.Emitter{}
	var calls []struct {
		at   int
		name string
	}
	var failures []int
	for _, name := range names {
		e.MovRaxImm64(^uint64(0))
		e.MovRdiRax()
		e.MovRaxImm64(0x8000000000000002)
		e.Emit(0x48, 0x89, 0xc6) // mov rsi,rax
		e.XorEdxEdx()
		e.Emit(0x31, 0xc9, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
		calls = append(calls, struct {
			at   int
			name string
		}{e.CallRel32(), name})
		e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
		failures = append(failures, e.JnzRel32())
	}
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovEaxImm32(60)
	e.Syscall()
	failure := len(e.Buf)
	e.MovEdiImm32(91)
	e.MovEaxImm32(60)
	e.Syscall()
	for _, at := range failures {
		patchMemoryRuntimeJump(e, at, failure)
	}
	sentinel := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	objectStart := len(e.Buf)
	e.Buf = append(e.Buf, object.Code...)
	codeSymbols := map[string]int{}
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			codeSymbols[symbol.Name] = objectStart + int(symbol.Offset)
		}
	}
	layout := elf.LinuxX64Layout(len(e.Buf), 0)
	codeBase := int64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	patch := func(at int, target int64) {
		t.Helper()
		if at < 0 || at+4 > len(e.Buf) {
			t.Fatal("denial-only relocation outside actual Code")
		}
		displacement := target - (codeBase + int64(at) + 4)
		if displacement < -(1<<31) || displacement > (1<<31)-1 {
			t.Fatal("denial-only relocation exceeds disp32")
		}
		binary.LittleEndian.PutUint32(e.Buf[at:at+4], uint32(int32(displacement)))
	}
	for _, call := range calls {
		offset, present := codeSymbols[call.name]
		if !present {
			t.Fatalf("actual negative-test operation absent: %s", call.name)
		}
		patch(call.at, codeBase+int64(offset))
	}
	for _, reloc := range object.Relocs {
		var target int64
		switch reloc.Kind {
		case tobj.RelocFuncAddrDisp32, tobj.RelocCallRel32:
			target = codeBase + int64(sentinel)
			if offset, present := codeSymbols[reloc.Name]; present {
				target = codeBase + int64(offset)
			}
		case tobj.RelocDataDisp32, tobj.RelocBSSDisp32, tobj.RelocRDataDisp32:
			// Nothing writable or authoritative is mapped. If an incorrect
			// origin passes its first gate, the executable must fail the test.
			target = 0
		default:
			t.Fatalf("unsupported denial-only relocation: %d", reloc.Kind)
		}
		patch(objectStart+int(reloc.At), target+int64(reloc.Addend))
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("negative-test source path absent")
	}
	root := filepath.Dir(source)
	for depth := 0; depth < 4; depth++ {
		root = filepath.Dir(root)
	}
	directory, err := os.MkdirTemp(filepath.Join(root, ".cache"), "actor-native-denial-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("preserved denial-only artifact: %s", directory)
			return
		}
		if err := os.RemoveAll(directory); err != nil {
			t.Errorf("remove exact test-owned artifact: %v", err)
		}
	})
	path := filepath.Join(directory, "wrong-origin")
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{Code: e.Buf}); err != nil {
		t.Fatal(err)
	}
	return path
}

func actorNativeRunWrongOriginForTestV2(t *testing.T, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if err != nil {
		t.Fatalf("actual wrong-origin body did not reject before absent authority: %v\n%s", err, output)
	}
	if len(output) != 0 {
		t.Fatalf("wrong-origin gate reached a diagnostic/syscall path: %q", output)
	}
}

func TestLinuxX64ActorChildNativeCandidateV2NativeWrongOriginBeforeAuthority(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	actorNativeRunWrongOriginForTestV2(t, actorNativeWrongOriginELFForTestV2(t, object, []string{
		ActorChildNativeCreateSymbolV2, ActorChildNativeMarkSymbolV2, ActorChildNativeCommitSymbolV2,
		ActorChildNativeAbortSymbolV2, ActorChildNativePrepareSymbolV2, ActorChildNativeUnmapSymbolV2,
		ActorChildNativeReleaseSymbolV2,
	}))
}

func TestLinuxX64ActorOwnerNativeCandidateV2NativeWrongOriginBeforeAuthority(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	actorNativeRunWrongOriginForTestV2(t, actorNativeWrongOriginELFForTestV2(t, object, []string{
		ActorRuntimeNativeDomainOpenSymbolV2,
		ActorTaskNativeTypedOwnerBindSymbolV2,
		ActorRuntimeNativeDomainCloseSymbolV2,
	}))
}
