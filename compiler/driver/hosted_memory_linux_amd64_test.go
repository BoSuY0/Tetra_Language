package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/codegen/backend/linux_x64"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/runtimeabi"
)

func TestHostedMemoryPreservesDynamicLibraryTLS(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("the dynamic TLS test requires a C compiler")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "tls.c")
	library := filepath.Join(dir, "libtls-probe.so.1")
	const fixture = `#include <errno.h>
#include <pthread.h>
#include <stdlib.h>

static volatile _Thread_local int cell = 17;

static void *worker(void *arg) {
    if (cell != 17 || &cell == arg) abort();
    cell = 21;
    errno = ERANGE;
    if (cell != 21 || errno != ERANGE) abort();
    return NULL;
}

__attribute__((constructor)) static void verify_tls(void) {
    pthread_t thread;
    if (cell != 17) abort();
    cell = 92;
    errno = EDOM;
    if (pthread_create(&thread, NULL, worker, (void *)&cell) != 0) abort();
    if (pthread_join(thread, NULL) != 0 || cell != 92 || errno != EDOM) abort();
}
`
	if err := os.WriteFile(source, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	ccArgs := []string{"-std=c11", "-fPIC", "-shared", "-pthread", "-o", library, source}
	if out, err := exec.CommandContext(t.Context(), cc, ccArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build dynamic TLS library: %v\n%s", err, out)
	}
	const mainName = "hosted_tls_probe.main"
	entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncs(mainName)
	if err != nil {
		t.Fatal(err)
	}
	startup, err := linux_x64.CodegenObjectLinuxX64([]ir.IRFunc{entry, binding})
	if err != nil {
		t.Fatal(err)
	}
	startup.Module = "__memrt_entry"
	if err := finalizeCompilerGeneratedObjectsV9([]*Object{startup}, "linux-x64", 0); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, island string
		pie          bool
	}{
		{name: "memory"},
		{name: "island", island: runtimeabi.MemoryRuntimeIslandNewV2Symbol},
		{name: "debug_island_pie", island: runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol, pie: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			probe := hostedMemoryLibraryProbe(t, mainName, library, test.island)
			objects := []*Object{startup, probe}
			builders := []func() (*Object, error){memrt.BuildLinuxX64HostedObject}
			var required tobj.ObjectRequirementV1
			if test.island != "" {
				builders = []func() (*Object, error){memrt.BuildLinuxX64HostedIslandObject,
					memrt.BuildLinuxX64IslandConsumerObject, memrt.BuildLinuxX64HostedIslandBackingObject}
				required = tobj.ObjectRequirementUsesMemoryV1 | tobj.ObjectRequirementOwnerIslandV1 |
					tobj.ObjectRequirementIslandBackingV1
			}
			for _, build := range builders {
				object, err := build()
				if err != nil {
					t.Fatal(err)
				}
				objects = append(objects, object)
			}
			if err := finalizeCompilerGeneratedObjectsV9(objects[1:], "linux-x64", required); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, test.name)
			if err := buildnative.LinkLinuxX64Userland(path, objects, entry.Name, test.pie); err != nil {
				t.Fatal(err)
			}
			if out, code := runBinary(t, path); code != 0 || out != "" {
				t.Fatalf("hosted TLS probe exited %d: %s", code, out)
			}
		})
	}
}

func hostedMemoryLibraryProbe(t *testing.T, main, library, island string) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	call := func(kind tobj.RelocKind, name string) {
		relocs = append(relocs, tobj.Reloc{At: uint32(e.CallRel32()), Kind: kind, Name: name})
	}
	const capability, payload = -8, -16
	const value = 1013
	drop := func() {
		if island != "" {
			e.MovRdiFromRbpDisp(capability)
			call(tobj.RelocCallRel32, runtimeabi.MemoryRuntimeIslandDropV2Symbol)
		}
	}
	e.PushRbp()
	e.MovRbpRsp()
	if island != "" {
		e.SubRspImm32(16)
		call(tobj.RelocCallRel32, runtimeabi.MemoryRuntimeV2ProcessBindingSymbol)
		e.MovRdiRax()
		e.MovRsiRdx()
		e.MovEdxImm32(8192)
		call(tobj.RelocCallRel32, island)
		e.MovMem64RbpDispRax(capability)
		e.MovRdiRax()
		e.MovEsiImm32(4)
		e.MovEdxImm32(4)
		call(tobj.RelocCallRel32, runtimeabi.MemoryRuntimeIslandMakeV2Symbol)
		e.MovMem64RbpDispRax(payload)
		e.MovRdiRax()
		e.MovMem32RdiDispImm32(0, value)
	}
	relocs = append(relocs, tobj.Reloc{At: uint32(e.LeaRaxRipDisp()), Kind: tobj.RelocDataDisp32})
	e.MovRdiRax()
	e.MovEsiImm32(2) // RTLD_NOW
	call(tobj.RelocImportCallRel32, "libc.so.6:dlopen")
	e.TestRaxRax()
	failures := []int{e.JzRel32()}
	e.MovRdiRax()
	call(tobj.RelocImportCallRel32, "libc.so.6:dlclose")
	e.TestEaxEax()
	failures = append(failures, e.JnzRel32())
	if island != "" {
		e.MovRdiFromRbpDisp(payload)
		e.MovEaxFromRdiDisp(0)
		e.CmpEaxImm32(value)
		failures = append(failures, e.JnzRel32())
	}
	drop()
	e.MovEaxImm32(0)
	e.Leave()
	e.Ret()
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			t.Fatal(err)
		}
	}
	drop()
	e.MovEaxImm32(1)
	e.Leave()
	e.Ret()
	return &tobj.Object{
		Target: "linux-x64", Module: "hosted_tls_probe", Code: e.Buf, Data: []byte(library + "\x00"),
		Symbols: []tobj.Symbol{{Name: main, HasSignature: true, ReturnSlots: 1}},
		Relocs:  relocs,
	}
}
