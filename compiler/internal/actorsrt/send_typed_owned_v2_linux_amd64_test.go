//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestSendTypedOwnedPrivateMetadataV2(t *testing.T) {
	for _, test := range []struct {
		name       string
		build      func([]string) (*tobj.Object, error)
		owned      bool
		integrated bool
	}{
		{"integrated_default", BuildLinuxX64, false, true},
		{"ordinary_default", BuildLinuxX64OrdinaryDynamic, false, false},
		{"integrated_explicit_owned", BuildLinuxX64SendTypedOwnedV2, true, true},
		{"ordinary_explicit_owned", BuildLinuxX64OrdinaryDynamicSendTypedOwnedV2, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			obj, err := test.build([]string{"main"})
			if err != nil {
				t.Fatal(err)
			}
			if msgSize != 96 || msgPayload0 != 32 || msgCountOff != 20 || obj.BSSBytes != 0 {
				t.Fatal("private metadata moved the predecessor layout")
			}
			helpers := 0
			for _, symbol := range obj.Symbols {
				if strings.HasPrefix(symbol.Name, "__tetra_actor_owned_") {
					helpers++
				}
			}
			prefixBytes, guardRelocations := 0, 0
			if test.integrated {
				prefixBytes, guardRelocations = 8, 2
			}
			guardDataReferences := 0
			for _, reloc := range obj.Relocs {
				if reloc.Kind == tobj.RelocDataDisp32 && reloc.Addend == 0 && test.integrated {
					guardDataReferences++
				}
			}
			if guardDataReferences != guardRelocations {
				t.Fatalf("guard root has %d references, want %d",
					guardDataReferences, guardRelocations)
			}
			if !test.owned {
				if len(obj.Data) != prefixBytes || helpers != 0 {
					t.Fatalf("ordinary factory acquired owned protocol: Data=%d helpers=%d",
						len(obj.Data), helpers)
				}
				for _, reloc := range obj.Relocs {
					if (reloc.Kind == tobj.RelocDataDisp32 &&
						(!test.integrated || reloc.Addend != 0)) ||
						strings.HasPrefix(reloc.Name, "__tetra_actor_owned_") {
						t.Fatal("ordinary factory acquired an owned protocol boundary hook")
					}
				}
				return
			}
			alignedPrefix := (prefixBytes + 15) &^ 15
			if helpers != 17 || len(obj.Data) != alignedPrefix+ownedMailboxDataBytesV2 {
				t.Fatal("private metadata moved the predecessor layout or lost its bounded sidecar")
			}
			base := len(obj.Data) - ownedMailboxDataBytesV2
			if base%16 != 0 {
				t.Fatal("private metadata lost its exact Data alignment")
			}
			for _, value := range obj.Data[base:] {
				if value != 0 {
					t.Fatal("private metadata is not initialized to zero")
				}
			}
			last := ownedNodeRowsV2 + 2*((msgPoolSize/msgSize-1)*msgSize) + ownedRowTokenV2 + 8*8
			if last > ownedMailboxDataBytesV2 {
				t.Fatal("last node's tokens exceed the private sidecar")
			}
			if ownedRecvIntentV2+maxActors*8 > ownedFailedRowV2 ||
				ownedFailedRowV2+ownedRowTokenV2+8*8 > ownedFailedSlotsV2 ||
				ownedFailedSlotsV2+8*8 > ownedNodeRowsV2 {
				t.Fatal("failed-send staging overlaps the receive intents or node rows")
			}
			names := map[string]bool{}
			for _, symbol := range obj.Symbols {
				names[symbol.Name] = true
			}
			for _, name := range []string{"__tetra_actor_owned_configure_v2",
				"__tetra_actor_owned_row_v2", "__tetra_actor_owned_fatal_v2"} {
				if !names[name] {
					t.Fatalf("missing private helper %s", name)
				}
			}
			metadata := 0
			for _, reloc := range obj.Relocs {
				if strings.HasPrefix(reloc.Name, "__tetra_memory_") ||
					reloc.Name == "__tetra_memrt_process_binding_v1" {
					t.Fatal("default Actor object acquired an external Memory dependency")
				}
				if reloc.Kind == tobj.RelocBSSDisp32 {
					t.Fatal("private metadata requires an unproved ordinary NOBITS placement")
				}
				if reloc.Kind == tobj.RelocDataDisp32 {
					if test.integrated && reloc.Addend == 0 {
						continue // The separate stack fault root.
					}
					metadata++
					if reloc.Name != "" || int(reloc.Addend) < base ||
						int(reloc.Addend) >= len(obj.Data) || int(reloc.At)+4 > len(obj.Code) {
						t.Fatal("invalid private sidecar relocation")
					}
				}
			}
			if metadata == 0 {
				t.Fatal("private metadata is not addressed by the native helpers")
			}
		})
	}
}

const (
	ownedRSSWarmCheckpoint = 2000
	ownedRSSLateCheckpoint = 9000
)

// These fixtures exercise the private native protocol with the real frozen
// Memory provider. The first successful run preceded public compiler admission.
// The test-only drop-begin tail probe writes one D and preserves every input
// and the callback's stack depth. The private helper checks both real callback
// statuses. A normal exit also executes the real root exit coordinator.
func TestSendTypedOwnedNativeRootProtocolV2(t *testing.T) {
	for _, test := range []struct {
		name       string
		iterations int
		status     int
	}{
		{"undelivered_10k", 10000, 0},
		{"actor_exit_nonempty", 1, 0},
		{"failed_send_10k", 10000, 0},
		{"incompatible_receive", 1, 70},
		{"compatible_receive", 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := sendTypedOwnedNativeImageV2(t, test.name, test.iterations)
			dir := t.TempDir()
			if os.Getenv("W3_SESSION") == "w3-s07" {
				dir = filepath.Join("..", "..", "..", ".cache", "memory-w3-20261011",
					"w3-s07", "native-test", test.name)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			path, err := filepath.Abs(filepath.Join(dir, "payload"))
			if err != nil {
				t.Fatal(err)
			}
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, "sh", "-c", `ulimit -v 1600000; exec "$1"`,
				"send-typed-owned", path)
			var stderr bytes.Buffer
			command.Stderr = &stderr
			stdout, err := command.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdin, err := command.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				cancel()
				if command.ProcessState == nil {
					_ = command.Wait()
				}
			})
			type sample struct{ drops, rss int }
			var samples []sample
			drops := 0
			checkpoints := 0
			buffer := make([]byte, 256)
			for {
				n, readErr := stdout.Read(buffer)
				for _, value := range buffer[:n] {
					switch value {
					case 'D':
						drops++
					case 'S':
						expected := ownedRSSWarmCheckpoint
						if checkpoints == 1 {
							expected = ownedRSSLateCheckpoint
						}
						if checkpoints > 1 || drops != expected {
							t.Fatalf("unexpected RSS checkpoint after %d drops", drops)
						}
						rss := sendTypedOwnedRSSV2(command.Process.Pid)
						if rss == 0 {
							t.Fatalf("no RSS sample at checkpoint after %d drops", drops)
						}
						samples = append(samples, sample{drops, rss})
						if _, err := stdin.Write([]byte{1}); err != nil {
							t.Fatalf("release RSS checkpoint: %v", err)
						}
						checkpoints++
					default:
						t.Fatalf("unexpected native callback output byte %q", value)
					}
				}
				if rss := sendTypedOwnedRSSV2(command.Process.Pid); rss > 0 {
					samples = append(samples, sample{drops, rss})
				}
				if readErr != nil {
					break
				}
			}
			status := 0
			if err := command.Wait(); err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					status = exit.ExitCode()
				} else {
					t.Fatal(err)
				}
			}
			if ctx.Err() != nil || status != test.status || drops != test.iterations {
				t.Fatalf("native status=%d drops=%d, want %d/%d; timeout=%v stderr=%s",
					status, drops, test.status, test.iterations, ctx.Err(), stderr.String())
			}
			if status == 70 {
				if !strings.Contains(stderr.String(), "ACTOROWN2001") {
					t.Fatalf("incompatible receive lost its fail-closed diagnostic: %s", stderr.String())
				}
			} else if stderr.Len() != 0 {
				t.Fatalf("native stderr: %s", stderr.String())
			}
			if test.iterations == 10000 {
				warm, late := 0, 0
				for _, value := range samples {
					if value.drops >= 1000 && value.drops <= 3000 && value.rss > warm {
						warm = value.rss
					}
					if value.drops >= 8000 && value.rss > late {
						late = value.rss
					}
				}
				if checkpoints != 2 || warm == 0 || late == 0 || late > warm+4096 {
					t.Fatalf("no-growth proof missing or exceeded: warm=%d late=%d KiB (%d samples)",
						warm, late, len(samples))
				}
				t.Logf("10000 exact drops; warm RSS=%d KiB; late RSS=%d KiB", warm, late)
			}
			if err := os.WriteFile(filepath.Join(dir, "result.txt"), []byte(fmt.Sprintf(
				"status=%d\ndrops=%d\nsamples=%v\nstderr=%s",
				status, drops, samples, stderr.String())), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func sendTypedOwnedRSSV2(pid int) int {
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			value, _ := strconv.Atoi(fields[1])
			return value
		}
	}
	return 0
}

func sendTypedOwnedNativeImageV2(t *testing.T, test string, iterations int) *elf.Image {
	t.Helper()
	const main = "send_typed_native_main_v2"
	const worker = "send_typed_native_worker_v2"
	entries := []string{main, worker}
	actor, err := BuildLinuxX64OrdinaryDynamicSendTypedOwnedV2(entries)
	if err != nil {
		t.Fatal(err)
	}
	entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncs("__tetra_entry")
	if err != nil {
		t.Fatal(err)
	}
	dispatch, err := buildruntime.BuildActorDispatchFunc(entries, nil)
	if err != nil {
		t.Fatal(err)
	}
	id, err := buildruntime.BuildActorMainEntryIDFunc(main)
	if err != nil {
		t.Fatal(err)
	}
	funcs := []ir.IRFunc{entry, binding, dispatch, id,
		sendTypedOwnedNativeMainV2(main, worker, test, iterations),
		{Name: worker, ReturnSlots: 1, Instrs: []ir.IRInstr{{Kind: ir.IRConstI32}, {Kind: ir.IRReturn}}},
	}
	observer := sendTypedOwnedNativeBeginV2(t)
	if strings.HasSuffix(test, "_pair") || test == "empty" || test == "nonroot_config" {
		funcs[4] = sendTypedOwnedNativeOrderMainV2(main, worker, test)
		observer = sendTypedOwnedNativeOrderObserverV2()
	}
	program, err := linux_x64.CodegenObjectLinuxX64(funcs)
	if err != nil {
		t.Fatal(err)
	}
	program.Module = "send_typed_owned_native_program_v2"
	actor.Module = "send_typed_owned_native_actor_v2"
	objects := []*tobj.Object{program, actor, observer}
	for _, object := range objects {
		object.Target = "linux-x64"
		if object.RequirementProfile == nil {
			profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
			if err != nil {
				t.Fatal(err)
			}
			object.RequirementProfile = &profile
		}
		for index := range object.Symbols {
			if object.Symbols[index].Section == 0 {
				object.Symbols[index].Section = tobj.SymbolSectionCodeV1
			}
		}
	}
	objects, err = memrt.SelectProvider("linux-x64", objects)
	if err != nil {
		t.Fatal(err)
	}
	image, err := linker.LinkLinuxX64(objects, buildruntime.MemoryRuntimeV2EntrySymbol)
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func sendTypedOwnedNativeBeginV2(t *testing.T) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var calls []callPatch
	c := &ownedMailboxEmitterV2{e: e, calls: &calls}
	c.frame(48)
	for index, reg := range []int{7, 6, 2, 1} {
		c.store(5, -8*int32(index+1), reg)
	}
	writeByte := func(value uint64) {
		c.imm(0, value)
		c.store(5, -40, 0)
		e.MovEaxImm32(1)
		e.MovEdiImm32(1)
		c.mem(0x8d, 6, 5, -40)
		e.MovEdxImm32(1)
		e.Syscall()
	}
	writeByte('D')
	// Keep the process alive at the warm and late measurements even if the
	// test runner does not read stdout until after many drops are buffered.
	counter := uint32(e.LeaRaxRipDisp())
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(0)
	e.AddEaxImm32(1)
	e.MovMem32RdiDispEax(0)
	e.CmpRaxImm32(ownedRSSWarmCheckpoint)
	warm := e.JzRel32()
	e.CmpRaxImm32(ownedRSSLateCheckpoint)
	skip := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, warm, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	writeByte('S')
	e.XorEaxEax() // read one byte from stdin after the RSS measurement
	e.MovEdiImm32(0)
	c.mem(0x8d, 6, 5, -40)
	e.MovEdxImm32(1)
	e.Syscall()
	e.CmpRaxImm32(1)
	read := e.JzRel32()
	e.MovEaxImm32(231)
	e.MovEdiImm32(98)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
	for _, jump := range []int{skip, read} {
		if err := x64.PatchRel32(e.Buf, jump, len(e.Buf)); err != nil {
			t.Fatal(err)
		}
	}
	for index, reg := range []int{7, 6, 2, 1} {
		c.load(reg, 5, -8*int32(index+1))
	}
	c.rex(true, 11, 0)
	e.Emit(0x8d, 0x1d, 0, 0, 0, 0) // lea r11,[rip+drop_begin]
	at := uint32(len(e.Buf) - 4)
	e.Leave()
	e.Emit(0x41, 0xff, 0xe3) // jmp r11: retain the exact callback stack depth
	touch := uint32(len(e.Buf))
	c.mov(1, 6)
	c.rex(true, 0, 1)
	e.Emit(0xc1, 0xe9, 3) // shr rcx,3
	c.imm(0, 0x0101010101010101)
	e.Emit(0xfc) // cld
	e.RepStosq() // touch every payload page before placing it in the mailbox
	e.XorEaxEax()
	e.Ret()
	return &tobj.Object{Module: "send_typed_owned_native_begin_v2", Code: e.Buf, Data: make([]byte, 8),
		Symbols: []tobj.Symbol{
			{Name: "__send_typed_native_begin_v2", HasSignature: true, ParamSlots: 4, ReturnSlots: 1},
			{Name: "__send_typed_native_touch_v2", Offset: touch,
				HasSignature: true, ParamSlots: 2, ReturnSlots: 1},
		},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocDataDisp32, At: counter},
			{Kind: tobj.RelocFuncAddrDisp32, At: at, Name: runtimeabi.MemoryRuntimeDropBeginV2Symbol},
		},
	}
}

func TestSendTypedOwnedNativeReverseOrderV2(t *testing.T) {
	for _, test := range []struct {
		name       string
		status     int
		sendStatus int32
		order      string
	}{
		{"empty", 0, -999, ""},
		{"queued_pair", 0, 0, "BA"},
		{"received_pair", 0, 0, "BA"},
		{"failed_pair", 0, -1, "BA"},
		{"closed_pair", 0, -4, "BA"},
		{"actor_exit_pair", 0, 0, "BA"},
		{"incompatible_pair", 70, 0, "BA"},
		{"nonroot_config", 70, -999, ""},
		{"reordered_claims_pair", 0, 0, "BA"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if os.Getenv("W3_SESSION") == "w3-s07" {
				dir = filepath.Join("..", "..", "..", ".cache", "memory-w3-20261011",
					"w3-s07", "turn3-native-order", test.name)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			path, err := filepath.Abs(filepath.Join(dir, "payload"))
			if err != nil {
				t.Fatal(err)
			}
			if err := elf.WriteELF64LinuxX64(
				path, sendTypedOwnedNativeImageV2(t, test.name, 1),
			); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, "sh", "-c",
				`ulimit -v 1600000; ulimit -c 0; exec "$1"`, "send-typed-owned-order", path)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			status := 0
			if err := command.Run(); err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					status = exit.ExitCode()
				} else {
					t.Fatal(err)
				}
			}
			type owner struct{ Pointer, Token uint64 }
			owners := map[owner]byte{}
			counts := map[owner]int{}
			body := stdout.Bytes()
			order, construction := "", ""
			sendStatus := int32(-999)
			valid := len(body)%17 == 0
			for at := 0; at+17 <= len(body); at += 17 {
				value := owner{binary.LittleEndian.Uint64(body[at+1:]), binary.LittleEndian.Uint64(body[at+9:])}
				switch kind := body[at]; kind {
				case 'A', 'B':
					valid = valid && value.Pointer != 0 && value.Token != 0 && owners[value] == 0
					owners[value] = kind
					construction += string(kind)
				case 'D':
					valid = valid && owners[value] != 0
					counts[value]++
					order += string(owners[value])
				case 'S':
					valid = valid && sendStatus == -999
					sendStatus = int32(value.Pointer)
				default:
					valid = false
				}
			}
			wantConstruction := "AB"
			if test.order == "" {
				wantConstruction = ""
			}
			valid = valid && construction == wantConstruction && len(counts) == len(owners)
			for value := range owners {
				valid = valid && counts[value] == 1
			}
			valid = valid && order == test.order && status == test.status &&
				sendStatus == test.sendStatus && ctx.Err() == nil
			if status == 70 {
				valid = valid && strings.Contains(stderr.String(), "ACTOROWN2001")
			} else {
				valid = valid && stderr.Len() == 0
			}
			result, err := json.MarshalIndent(map[string]any{"status": status, "send_status": sendStatus,
				"construction_order": construction, "drop_order": order,
				"exact_once_and_reverse": valid, "stderr": stderr.String()}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(
				filepath.Join(dir, "result.json"), append(result, '\n'), 0o644,
			); err != nil {
				t.Fatal(err)
			}
			if !valid {
				t.Fatalf("reverse/exact-once proof failed: %s; output=%x", result, body)
			}
		})
	}
}

func sendTypedOwnedNativeOrderObserverV2() *tobj.Object {
	e := &x64.Emitter{}
	var calls []callPatch
	c := &ownedMailboxEmitterV2{e: e, calls: &calls}
	obj := &tobj.Object{Module: "send_typed_owned_native_order_v2"}
	for _, test := range []struct {
		name string
		kind byte
		tail bool
	}{
		{"__send_typed_native_alloc_a_v2", 'A', false}, {"__send_typed_native_alloc_b_v2", 'B', false},
		{"__send_typed_native_status_v2", 'S', false}, {"__send_typed_native_begin_v2", 'D', true},
	} {
		params := 2
		if test.tail {
			params = 4
		}
		obj.Symbols = append(obj.Symbols, tobj.Symbol{Name: test.name,
			Offset: uint32(len(e.Buf)), HasSignature: true, ParamSlots: params, ReturnSlots: 1})
		c.frame(64)
		for index, reg := range []int{7, 6, 2, 1} {
			c.store(5, -8*int32(index+1), reg)
		}
		c.imm(0, uint64(test.kind))
		c.store(5, -56, 0)
		c.store(5, -55, 7)
		c.store(5, -47, 6)
		e.MovEaxImm32(1)
		e.MovEdiImm32(1)
		c.mem(0x8d, 6, 5, -56)
		e.MovEdxImm32(17)
		e.Syscall()
		for index, reg := range []int{7, 6, 2, 1} {
			c.load(reg, 5, -8*int32(index+1))
		}
		if test.tail {
			c.rex(true, 11, 0)
			e.Emit(0x8d, 0x1d, 0, 0, 0, 0)
			obj.Relocs = append(obj.Relocs, tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32,
				At: uint32(len(e.Buf) - 4), Name: runtimeabi.MemoryRuntimeDropBeginV2Symbol})
			e.Leave()
			e.Emit(0x41, 0xff, 0xe3)
		} else {
			e.XorEaxEax()
			c.ret()
		}
	}
	obj.Code = e.Buf
	return obj
}

func sendTypedOwnedNativeOrderMainV2(name, worker, test string) ir.IRFunc {
	fn := ir.IRFunc{Name: name, LocalSlots: 24, ReturnSlots: 1}
	emit := func(ins ...ir.IRInstr) { fn.Instrs = append(fn.Instrs, ins...) }
	constant := func(value int32) { emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value}) }
	load := func(local int) { emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local}) }
	store := func(local int) { emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}) }
	call := func(name string, args, returns int) {
		emit(ir.IRInstr{Kind: ir.IRCall, Name: name, ArgSlots: args, RetSlots: returns})
	}
	discard := func() { store(22) }
	fingerprint := func(value string) {
		emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(strings.Repeat(value, 64))})
		discard()
	}
	call(runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, 0, 2)
	store(1)
	store(0)
	if test == "nonroot_config" {
		constant(1)
	} else {
		load(0)
	}
	load(1)
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, "__send_typed_native_begin_v2",
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: symbol})
	}
	call("__tetra_actor_owned_configure_v2", 5, 1)
	discard()
	if test == "empty" || test == "nonroot_config" {
		constant(0)
		emit(ir.IRInstr{Kind: ir.IRReturn})
		return fn
	}
	switch test {
	case "closed_pair", "actor_exit_pair":
		constant(int32(fnv1a32(worker)))
		call("__tetra_actor_spawn", 1, 2)
		store(4)
		store(3)
		if test == "closed_pair" {
			call("__tetra_actor_yield", 0, 1)
			discard()
		}
	case "failed_pair":
		constant(0)
		store(3)
		constant(0)
		store(4)
	default:
		call("__tetra_actor_self", 0, 2)
		store(4)
		store(3)
	}
	for index, pointer := range []int{10, 15} {
		constant(65536)
		constant(16)
		load(0)
		load(1)
		emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: pointer})
		call(runtimeabi.MemoryRuntimeAllocateV2Symbol, 5, 1)
		emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 10 + index})
		constant(99)
		emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: 10 + index})
		load(pointer)
		load(pointer - 1)
		call([]string{"__send_typed_native_alloc_a_v2", "__send_typed_native_alloc_b_v2"}[index], 2, 1)
		discard()
	}
	load(3)
	load(4)
	constant(100)
	constant(4)
	fingerprint("a")
	call("__tetra_actor_owned_send_begin_v2", 5, 1)
	discard()
	for slot := 0; slot < 4; slot++ {
		constant(int32(slot))
		if slot%2 == 0 {
			load([]int{10, 15}[slot/2])
		} else {
			constant(65536)
		}
		call("__tetra_actor_owned_send_slot_v2", 2, 1)
		discard()
	}
	claims := []int{0, 1}
	if test == "reordered_claims_pair" {
		claims = []int{1, 0}
	}
	for _, index := range claims {
		pointer := []int{10, 15}[index]
		constant(int32(2 * index))
		load(pointer)
		load(pointer - 1)
		call("__tetra_actor_owned_send_leaf_v2", 3, 1)
		discard()
	}
	call("__tetra_actor_owned_send_commit_v2", 0, 1)
	discard()
	load(22)
	constant(0)
	call("__send_typed_native_status_v2", 2, 1)
	discard()
	if test == "actor_exit_pair" {
		call("__tetra_actor_yield", 0, 1)
		discard()
	}
	if test == "received_pair" || test == "incompatible_pair" {
		if test == "incompatible_pair" {
			fingerprint("b")
		} else {
			fingerprint("a")
		}
		constant(100)
		constant(1)
		constant(4)
		call("__tetra_actor_owned_recv_begin_v2", 4, 1)
		discard()
		for index, pointer := range []int{10, 15} {
			constant(int32(2 * index))
			call("__tetra_actor_recv_slot", 1, 1)
			store(pointer)
			constant(int32(2 * index))
			call("__tetra_actor_owned_recv_token_v2", 1, 1)
			store(pointer - 1)
		}
		call("__tetra_actor_owned_recv_claim_v2", 0, 1)
		discard()
		for _, pointer := range []int{15, 10} {
			load(pointer)
			load(pointer - 1)
			call("__tetra_actor_owned_drop_v2", 2, 1)
			discard()
		}
	}
	constant(0)
	emit(ir.IRInstr{Kind: ir.IRReturn})
	return fn
}

func sendTypedOwnedNativeMainV2(name, worker, test string, iterations int) ir.IRFunc {
	// Locals 6..10 form a contiguous real allocate(out40) record. Addressing
	// local 10 points at its pointer field; local 9 holds the returned token.
	fn := ir.IRFunc{Name: name, LocalSlots: 16, ReturnSlots: 1}
	emit := func(instructions ...ir.IRInstr) { fn.Instrs = append(fn.Instrs, instructions...) }
	constant := func(value int32) { emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value}) }
	load := func(local int) { emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local}) }
	store := func(local int) { emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}) }
	call := func(name string, args, returns int) {
		emit(ir.IRInstr{Kind: ir.IRCall, Name: name, ArgSlots: args, RetSlots: returns})
	}
	fingerprint := func(value string) {
		emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(strings.Repeat(value, 64))})
		store(15)
	}
	call(runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, 0, 2)
	store(1)
	store(0)
	load(0)
	load(1)
	for _, symbol := range []string{runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
		"__send_typed_native_begin_v2", runtimeabi.MemoryRuntimeDropFinishV2Symbol} {
		emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: symbol})
	}
	call("__tetra_actor_owned_configure_v2", 5, 1)
	store(15)
	switch test {
	case "actor_exit_nonempty":
		constant(int32(fnv1a32(worker)))
		call("__tetra_actor_spawn", 1, 2)
	case "failed_send_10k":
		constant(0)
		constant(0)
	default:
		call("__tetra_actor_self", 0, 2)
	}
	store(4)
	store(3)
	constant(0)
	store(5)
	emit(ir.IRInstr{Kind: ir.IRLabel, Label: 1})
	constant(65536)
	constant(16)
	load(0)
	load(1)
	emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: 10})
	call(runtimeabi.MemoryRuntimeAllocateV2Symbol, 5, 1)
	emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 2})
	constant(99)
	emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: 2})
	load(10)
	constant(65536)
	call("__send_typed_native_touch_v2", 2, 1)
	store(15)
	load(3)
	load(4)
	constant(100)
	constant(2)
	fingerprint("a")
	call("__tetra_actor_owned_send_begin_v2", 5, 1)
	store(15)
	constant(0)
	load(10)
	call("__tetra_actor_owned_send_slot_v2", 2, 1)
	store(15)
	constant(1)
	constant(65536)
	call("__tetra_actor_owned_send_slot_v2", 2, 1)
	store(15)
	constant(0)
	load(10)
	load(9)
	call("__tetra_actor_owned_send_leaf_v2", 3, 1)
	store(15)
	call("__tetra_actor_owned_send_commit_v2", 0, 1)
	store(15)
	load(5)
	constant(1)
	emit(ir.IRInstr{Kind: ir.IRAddI32})
	store(5)
	load(5)
	constant(int32(iterations))
	emit(ir.IRInstr{Kind: ir.IRCmpLtI32}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 3},
		ir.IRInstr{Kind: ir.IRJmp, Label: 1}, ir.IRInstr{Kind: ir.IRLabel, Label: 3})
	switch test {
	case "actor_exit_nonempty":
		call("__tetra_actor_yield", 0, 1)
		store(15)
	case "incompatible_receive", "compatible_receive":
		value := "a"
		if test == "incompatible_receive" {
			value = "b"
		}
		fingerprint(value)
		constant(100)
		constant(1)
		constant(2)
		call("__tetra_actor_owned_recv_begin_v2", 4, 1)
		store(15)
		constant(0)
		call("__tetra_actor_recv_slot", 1, 1)
		store(10)
		constant(0)
		call("__tetra_actor_owned_recv_token_v2", 1, 1)
		store(9)
		call("__tetra_actor_owned_recv_claim_v2", 0, 1)
		store(15)
		load(10)
		load(9)
		call("__tetra_actor_owned_drop_v2", 2, 1)
		store(15)
	}
	constant(0)
	emit(ir.IRInstr{Kind: ir.IRReturn})
	return fn
}
