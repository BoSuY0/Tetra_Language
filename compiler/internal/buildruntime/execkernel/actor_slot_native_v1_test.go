package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

func actorSlotNativeEntriesV1(code ActorSlotNativeCodeV1) []uint32 {
	return []uint32{
		code.LifecycleCASOffset, code.RetireOffset, code.ArmOffset, code.ParkOffset,
		code.NotifyOffset, code.ClearOffset, code.PublishOffset,
	}
}

func TestActorSlotNativeV1ClosedConstructor(t *testing.T) {
	first, err := BuildActorSlotNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildActorSlotNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(first.Code)
	if digest := hex.EncodeToString(sum[:]); digest != ActorSlotNativeCodeSHA256V1 {
		t.Fatalf("ActorSlot native Code digest = %s", digest)
	}
	if !bytes.Equal(first.Code, second.Code) {
		t.Fatal("ActorSlot native constructor is not deterministic")
	}
	if err := ValidateActorSlotNativeCodeV1(first); err != nil {
		t.Fatal(err)
	}
	previous := -1
	for _, offset := range actorSlotNativeEntriesV1(first) {
		if offset%16 != 0 || int(offset) <= previous || int(offset) >= len(first.Code) {
			t.Fatalf("entry offset %d is not an ordered 16-byte boundary", offset)
		}
		previous = int(offset)
		mutated := first
		mutated.Code = append([]byte(nil), first.Code...)
		mutated.Code[offset] ^= 0x01
		if ValidateActorSlotNativeCodeV1(mutated) == nil {
			t.Fatalf("a byte flip at entry %d validated", offset)
		}
	}
	offsets := []*uint32{
		&second.LifecycleCASOffset, &second.RetireOffset, &second.ArmOffset,
		&second.ParkOffset, &second.NotifyOffset, &second.ClearOffset, &second.PublishOffset,
	}
	for index, offset := range offsets {
		*offset += 16
		if ValidateActorSlotNativeCodeV1(second) == nil {
			t.Fatalf("a moved entry %d validated", index)
		}
		*offset -= 16
	}
	second.Code = second.Code[:len(second.Code)-1]
	if ValidateActorSlotNativeCodeV1(second) == nil {
		t.Fatal("truncated Code validated")
	}
}

// actorSlotNativeAllowedRegisterV1 admits only the SysV argument and scratch
// registers: never RBX, RBP, RSP or R12-R15 (and so never an R15 save).
func actorSlotNativeAllowedRegisterV1(reg x86asm.Reg) bool {
	name := reg.String()
	switch name {
	case "RAX", "EAX", "AL", "RCX", "ECX", "CL", "RDX", "EDX", "DL",
		"RSI", "ESI", "RDI", "EDI":
		return true
	}
	for _, prefix := range []string{"R8", "R9", "R10", "R11"} {
		if name == prefix || (strings.HasPrefix(name, prefix) && len(name) == len(prefix)+1) {
			return true
		}
	}
	return false
}

func TestActorSlotNativeV1DecodedCodeIsClosedLeaf(t *testing.T) {
	code, err := BuildActorSlotNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	starts := map[int]bool{}
	type branch struct{ at, target int }
	var branches []branch
	locked, returns := 0, 0
	for pc := 0; pc < len(code.Code); {
		inst, err := x86asm.Decode(code.Code[pc:], 64)
		if err != nil {
			t.Fatalf("decode at %d: %v", pc, err)
		}
		starts[pc] = true
		switch inst.Op {
		case x86asm.CALL, x86asm.SYSCALL, x86asm.PUSH, x86asm.POP,
			x86asm.LEAVE, x86asm.ENTER, x86asm.CLD, x86asm.STD:
			t.Fatalf("forbidden %v at %d", inst, pc)
		case x86asm.INT:
			if code.Code[pc] != 0xcc || (code.Code[pc-1] != 0xc3 && code.Code[pc-1] != 0xcc) {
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
				if !actorSlotNativeAllowedRegisterV1(value) {
					t.Fatalf("%v at %d uses register %v", inst, pc, value)
				}
			case x86asm.Mem:
				if value.Segment != 0 || value.Index != 0 ||
					!actorSlotNativeAllowedRegisterV1(value.Base) {
					t.Fatalf("%v at %d uses memory form %v", inst, pc, value)
				}
			case x86asm.Rel:
				branches = append(branches, branch{pc, pc + inst.Len + int(value)})
			case x86asm.Imm:
			default:
				t.Fatalf("%v at %d has argument %T", inst, pc, arg)
			}
		}
		branchOp := inst.Op == x86asm.JMP || inst.Op == x86asm.CALL
		if branchOp && !actorSlotNativeIsRelV1(inst.Args[0]) {
			t.Fatalf("indirect branch %v at %d", inst, pc)
		}
		pc += inst.Len
	}
	for _, entry := range actorSlotNativeEntriesV1(code) {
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
	// LIFECYCLE_CAS, RETIRE (one site for retire and recycle), ARM, PARK,
	// NOTIFY, CLEAR and PUBLISH each own one CAS site; seven APPLIED returns
	// plus the shared REFUSED and LOST tails.
	if locked != 7 || returns != 9 {
		t.Fatalf("LOCK CMPXCHG sites = %d, RET = %d", locked, returns)
	}
}

func actorSlotNativeIsRelV1(arg x86asm.Arg) bool {
	_, ok := arg.(x86asm.Rel)
	return ok
}
