package compiler

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFreestandingDriverLayout(t *testing.T) {
	input := writeDriverFixture(t, `module driver

@used
@align(4096)
@section(".data.driver")
@link_name("driver_page")
var storage: i32 = 5

@weak
@cold
func backup() -> i32:
    return storage
`)
	output := filepath.Join(filepath.Dir(input), "driver.o")
	opt := BuildOptions{Emit: EmitNativeObject}
	if _, err := BuildFileWithStatsOpt(input, output, "x86_64-freestanding", opt); err != nil {
		t.Fatal(err)
	}
	obj, err := elf.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Close()
	if sec := obj.Section(".data.driver"); sec == nil || sec.Addralign != 4096 ||
		sec.Flags&0x200000 == 0 {
		t.Fatalf("missing aligned, retained driver section: %v", sec)
	}
	symbols, err := obj.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var backup, storage bool
	for _, s := range symbols {
		switch s.Name {
		case "driver_page":
			storage = obj.Sections[s.Section].Name == ".data.driver" && s.Value%4096 == 0
		case "backup":
			backup = elf.ST_BIND(s.Info) == elf.STB_WEAK &&
				obj.Sections[s.Section].Name == ".text.unlikely"
		}
	}
	if !backup || !storage {
		t.Fatalf("wrong driver symbols: backup=%t storage=%t", backup, storage)
	}
}

func TestFreestandingInterruptRequiresRealtimeClause(t *testing.T) {
	input := writeDriverFixture(t, `module driver

repr(C) struct InterruptStackFrame:
    ip: u64
    cs: u64
    flags: u64
    sp: u64
    ss: u64

@interrupt
func handler(frame: *const InterruptStackFrame) -> void noalloc noblock:
    return
`)
	output := filepath.Join(filepath.Dir(input), "driver.o")
	opt := BuildOptions{Emit: EmitNativeObject}
	_, err := BuildFileWithStatsOpt(input, output, "x86_64-freestanding", opt)
	if err == nil || !strings.Contains(err.Error(), "@interrupt requires noalloc, noblock") {
		t.Fatalf("missing interrupt clause diagnostic: %v", err)
	}
}

func writeDriverFixture(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driver.t4")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
