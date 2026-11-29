package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

func actorMailboxNativeEntriesV2(code ActorMailboxNativeCodeV2) []uint32 {
	return []uint32{
		code.InitOffset, code.ReserveOffset, code.AbortOffset, code.PositionOffset,
		code.PublishOffset, code.ReceiveOffset, code.CloseOffset, code.DrainStepOffset,
	}
}

func TestActorMailboxNativeV2ClosedConstructor(t *testing.T) {
	first, err := BuildActorMailboxNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildActorMailboxNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(first.Code)
	if digest := hex.EncodeToString(sum[:]); digest != ActorMailboxNativeCodeSHA256V2 {
		t.Fatalf("Actor mailbox native Code digest = %s", digest)
	}
	if !bytes.Equal(first.Code, second.Code) {
		t.Fatal("Actor mailbox native constructor is not deterministic")
	}
	if err := ValidateActorMailboxNativeCodeV2(first); err != nil {
		t.Fatal(err)
	}
	previous := -1
	for _, offset := range actorMailboxNativeEntriesV2(first) {
		if offset%16 != 0 || int(offset) <= previous || int(offset) >= len(first.Code) {
			t.Fatalf("entry offset %d is not an ordered 16-byte boundary", offset)
		}
		previous = int(offset)
		mutated := first
		mutated.Code = append([]byte(nil), first.Code...)
		mutated.Code[offset] ^= 0x01
		if ValidateActorMailboxNativeCodeV2(mutated) == nil {
			t.Fatalf("a byte flip at entry %d validated", offset)
		}
	}
	for _, at := range []int{1, len(first.Code) / 2, len(first.Code) - 1} {
		mutated := first
		mutated.Code = append([]byte(nil), first.Code...)
		mutated.Code[at] ^= 0x80
		if ValidateActorMailboxNativeCodeV2(mutated) == nil {
			t.Fatalf("a byte flip at %d validated", at)
		}
	}
	offsets := []*uint32{
		&second.InitOffset, &second.ReserveOffset, &second.AbortOffset,
		&second.PositionOffset, &second.PublishOffset, &second.ReceiveOffset,
		&second.CloseOffset, &second.DrainStepOffset,
	}
	for index, offset := range offsets {
		*offset += 16
		if ValidateActorMailboxNativeCodeV2(second) == nil {
			t.Fatalf("a moved entry %d validated", index)
		}
		*offset -= 16
	}
	second.Code = second.Code[:len(second.Code)-1]
	if ValidateActorMailboxNativeCodeV2(second) == nil {
		t.Fatal("truncated Code validated")
	}
}

// actorMailboxNativeRegisterV2 admits the SysV argument and scratch
// registers, plus RBX and R12/R13 which only PUBLISH saves and restores.
func actorMailboxNativeRegisterV2(reg x86asm.Reg, saved bool) bool {
	name := reg.String()
	switch name {
	case "RAX", "EAX", "AL", "RCX", "ECX", "CL", "RDX", "EDX", "DL",
		"RSI", "ESI", "RDI", "EDI":
		return true
	case "RBX", "R12", "R13":
		return saved
	}
	for _, prefix := range []string{"R8", "R9", "R10", "R11"} {
		if name == prefix || (strings.HasPrefix(name, prefix) && len(name) == len(prefix)+1) {
			return true
		}
	}
	return false
}

func TestActorMailboxNativeV2DecodedCodeIsClosed(t *testing.T) {
	code, err := BuildActorMailboxNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	entries := actorMailboxNativeEntriesV2(code)
	publishStart, publishEnd := int(code.PublishOffset), int(code.ReceiveOffset)
	starts := map[int]bool{}
	type branch struct{ at, target int }
	var branches []branch
	locked, returns, pushes, pops, indirect := 0, 0, 0, 0, 0
	previous := x86asm.Op(0)
	for pc := 0; pc < len(code.Code); {
		inst, err := x86asm.Decode(code.Code[pc:], 64)
		if err != nil {
			t.Fatalf("decode at %d: %v", pc, err)
		}
		starts[pc] = true
		inPublish := pc >= publishStart && pc < publishEnd
		switch inst.Op {
		case x86asm.SYSCALL, x86asm.LEAVE, x86asm.ENTER, x86asm.CLD, x86asm.STD,
			x86asm.SYSENTER, x86asm.HLT:
			t.Fatalf("forbidden %v at %d", inst, pc)
		case x86asm.PUSH, x86asm.POP:
			if !inPublish {
				t.Fatalf("%v outside PUBLISH at %d", inst, pc)
			}
			if inst.Op == x86asm.PUSH {
				pushes++
			} else {
				pops++
			}
		case x86asm.CALL:
			mem, ok := inst.Args[0].(x86asm.Mem)
			if !inPublish || !ok || mem.Base != x86asm.RDI ||
				mem.Disp != ActorMailboxNativeEnvNotifyV2 || mem.Index != 0 {
				t.Fatalf("forbidden call %v at %d", inst, pc)
			}
			indirect++
		case x86asm.INT:
			if code.Code[pc] != 0xcc ||
				(previous != x86asm.RET && previous != x86asm.JMP && previous != x86asm.INT) {
				t.Fatalf("INT3 at %d is not alignment padding", pc)
			}
		case x86asm.RET:
			returns++
		case x86asm.CMPXCHG:
			if code.Code[pc] != 0xf0 {
				t.Fatalf("CMPXCHG at %d is not LOCK-prefixed", pc)
			}
			locked++
		}
		for _, arg := range inst.Args {
			switch value := arg.(type) {
			case nil:
			case x86asm.Reg:
				if !actorMailboxNativeRegisterV2(value, inPublish) {
					t.Fatalf("%v at %d uses register %v", inst, pc, value)
				}
			case x86asm.Mem:
				if value.Segment != 0 || value.Index != 0 ||
					!actorMailboxNativeRegisterV2(value.Base, inPublish) {
					t.Fatalf("%v at %d uses memory form %v", inst, pc, value)
				}
			case x86asm.Rel:
				branches = append(branches, branch{pc, pc + inst.Len + int(value)})
			case x86asm.Imm:
			default:
				t.Fatalf("%v at %d has argument %T", inst, pc, arg)
			}
		}
		if inst.Op == x86asm.JMP {
			if _, ok := inst.Args[0].(x86asm.Rel); !ok {
				t.Fatalf("indirect jump %v at %d", inst, pc)
			}
		}
		previous = inst.Op
		pc += inst.Len
	}
	for _, entry := range entries {
		if !starts[int(entry)] {
			t.Fatalf("entry %d is not an instruction start", entry)
		}
	}
	for _, branch := range branches {
		if !starts[branch.target] {
			t.Fatalf("branch at %d targets %d outside the instruction stream",
				branch.at, branch.target)
		}
	}
	// CAS sites: RESERVE credits, budget and rollback; ABORT credits and
	// budget; POSITION enqueue and close; PUBLISH producer release; RECEIVE
	// and DRAIN credits and budget; CLOSE. Returns: one DONE per entry,
	// DRAIN's FINISHED, REFUSED and seven status tails.
	if locked != 13 || indirect != 1 || pushes != 3 || pops != 6 || returns != 17 {
		t.Fatalf("CMPXCHG = %d, indirect calls = %d, push = %d, pop = %d, RET = %d",
			locked, indirect, pushes, pops, returns)
	}
}
