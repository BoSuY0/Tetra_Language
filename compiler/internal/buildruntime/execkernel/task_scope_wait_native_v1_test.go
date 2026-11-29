package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

func tswEntriesV1(code TaskScopeWaitNativeCodeV1) []uint32 {
	return []uint32{code.ArmOffset, code.ParkOffset, code.NotifyOffset, code.ClearOffset}
}

func TestTaskScopeWaitNativeV1ClosedConstructor(t *testing.T) {
	first, err := BuildTaskScopeWaitNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildTaskScopeWaitNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(first.Code)
	if got := hex.EncodeToString(sum[:]); got != TaskScopeWaitNativeCodeSHA256V1 {
		t.Fatalf("constructor digest %s, length %d", got, len(first.Code))
	}
	if !bytes.Equal(first.Code, second.Code) ||
		first.ArmOffset != second.ArmOffset || first.ParkOffset != second.ParkOffset ||
		first.NotifyOffset != second.NotifyOffset ||
		first.ClearOffset != second.ClearOffset {
		t.Fatal("constructor is not deterministic")
	}
	if err := ValidateTaskScopeWaitNativeCodeV1(first); err != nil {
		t.Fatal(err)
	}
	starts := map[int]bool{}
	type branch struct{ at, target int }
	var branches []branch
	locked, returns, stores := 0, 0, 0
	for pc := 0; pc < len(first.Code); {
		inst, err := x86asm.Decode(first.Code[pc:], 64)
		if err != nil {
			t.Fatalf("decode at %d: %v", pc, err)
		}
		starts[pc] = true
		switch inst.Op {
		case x86asm.CALL, x86asm.SYSCALL, x86asm.PUSH, x86asm.POP,
			x86asm.LEAVE, x86asm.ENTER, x86asm.CLD, x86asm.STD:
			t.Fatalf("forbidden instruction %v at %d", inst, pc)
		case x86asm.INT:
			if pc == 0 || first.Code[pc] != 0xcc ||
				(first.Code[pc-1] != 0xc3 && first.Code[pc-1] != 0xcc) {
				t.Fatalf("invalid padding at %d", pc)
			}
		case x86asm.RET:
			returns++
		case x86asm.CMPXCHG:
			if first.Code[pc] != 0xf0 {
				t.Fatalf("unlocked CMPXCHG at %d", pc)
			}
			mem, ok := inst.Args[0].(x86asm.Mem)
			if !ok || mem.Base != x86asm.RSI || mem.Disp != tswSlotWaitV1 {
				t.Fatalf("CMPXCHG at %d writes %v", pc, inst.Args[0])
			}
			locked++
		case x86asm.MOV:
			if mem, ok := inst.Args[0].(x86asm.Mem); ok {
				if mem.Base != x86asm.RSI || mem.Disp < tswSlotTargetV1 ||
					mem.Disp >= tswSlotTargetV1+32 || mem.Disp%8 != 0 {
					t.Fatalf("MOV at %d writes %v", pc, mem)
				}
				stores++
			}
		}
		for _, arg := range inst.Args {
			switch value := arg.(type) {
			case nil, x86asm.Imm:
			case x86asm.Reg:
				if !actorSlotNativeAllowedRegisterV1(value) {
					t.Fatalf("%v at %d uses %v", inst, pc, value)
				}
			case x86asm.Mem:
				if value.Segment != 0 || value.Index != 0 ||
					!actorSlotNativeAllowedRegisterV1(value.Base) {
					t.Fatalf("%v at %d uses memory form %v", inst, pc, value)
				}
			case x86asm.Rel:
				branches = append(branches, branch{pc, pc + inst.Len + int(value)})
			default:
				t.Fatalf("%v at %d has argument %T", inst, pc, arg)
			}
		}
		if inst.Op == x86asm.JMP && !actorSlotNativeIsRelV1(inst.Args[0]) {
			t.Fatalf("indirect branch %v at %d", inst, pc)
		}
		pc += inst.Len
	}
	previous := -1
	for _, offset := range tswEntriesV1(first) {
		if offset%16 != 0 || int(offset) <= previous || !starts[int(offset)] {
			t.Fatalf("invalid entry offset %d", offset)
		}
		previous = int(offset)
	}
	for _, branch := range branches {
		if !starts[branch.target] {
			t.Fatalf("branch at %d targets noninstruction %d", branch.at, branch.target)
		}
	}
	if locked != 7 || stores != 8 || returns < 7 {
		t.Fatalf("LOCK CMPXCHG sites %d, target stores %d, returns %d",
			locked, stores, returns)
	}
	for index := range first.Code {
		for _, mask := range []byte{0x01, 0x80} {
			changed := first
			changed.Code = append([]byte(nil), first.Code...)
			changed.Code[index] ^= mask
			if ValidateTaskScopeWaitNativeCodeV1(changed) == nil {
				t.Fatalf("byte %d mask %#x validated", index, mask)
			}
		}
	}
	for _, offset := range []*uint32{
		&second.ArmOffset, &second.ParkOffset, &second.NotifyOffset, &second.ClearOffset,
	} {
		*offset += 16
		if ValidateTaskScopeWaitNativeCodeV1(second) == nil {
			t.Fatal("moved entry validated")
		}
		*offset -= 16
	}
	second.Code = second.Code[:len(second.Code)-1]
	if ValidateTaskScopeWaitNativeCodeV1(second) == nil {
		t.Fatal("truncated code validated")
	}
	t.Logf("bytes=%d flips=%d locked=%d stores=%d returns=%d sha256=%x",
		len(first.Code), 2*len(first.Code), locked, stores, returns, sum)
}

func TestTaskScopeWaitNativeV1HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owner := filepath.Join(root, "internal", "buildruntime", "execkernel",
		"task_scope_wait_native_v1.go")
	if _, err := os.Stat(owner); err != nil {
		t.Fatal(err)
	}
	files, references := 0, 0
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			path == owner {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		if !bytes.Contains(raw, []byte("TaskScopeWaitNative")) &&
			!bytes.Contains(raw, []byte("tsw")) {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if ident, ok := node.(*ast.Ident); ok &&
				(strings.Contains(ident.Name, "TaskScopeWaitNative") ||
					strings.HasPrefix(ident.Name, "tsw")) {
				references++
				t.Errorf("%s names %s", path, ident.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 || references != 0 {
		t.Fatalf("scanned %d production files; references=%d", files, references)
	}
	t.Logf("production files=%d references=%d", files, references)
}
