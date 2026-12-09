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

func taskScopeAdmissionNativeEntriesV1(code TaskScopeAdmissionNativeCodeV1) []uint32 {
	return []uint32{code.AcquireOffset, code.ReleaseOffset, code.CloseBeginOffset}
}

func TestTaskScopeAdmissionNativeV1ClosedConstructor(t *testing.T) {
	first, err := BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildTaskScopeAdmissionNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(first.Code)
	if digest := hex.EncodeToString(sum[:]); digest != TaskScopeAdmissionNativeCodeSHA256V1 {
		t.Fatalf("task scope admission native Code digest = %s", digest)
	}
	if !bytes.Equal(first.Code, second.Code) ||
		first.AcquireOffset != second.AcquireOffset ||
		first.ReleaseOffset != second.ReleaseOffset ||
		first.CloseBeginOffset != second.CloseBeginOffset {
		t.Fatal("task scope admission native constructor is not deterministic")
	}
	if err := ValidateTaskScopeAdmissionNativeCodeV1(first); err != nil {
		t.Fatal(err)
	}
	previous := -1
	for _, offset := range taskScopeAdmissionNativeEntriesV1(first) {
		if offset%16 != 0 || int(offset) <= previous || int(offset) >= len(first.Code) {
			t.Fatalf("entry offset %d is not an ordered 16-byte boundary", offset)
		}
		previous = int(offset)
	}
	for index := range first.Code {
		for _, mask := range []byte{0x01, 0x80} {
			mutated := first
			mutated.Code = append([]byte(nil), first.Code...)
			mutated.Code[index] ^= mask
			if ValidateTaskScopeAdmissionNativeCodeV1(mutated) == nil {
				t.Fatalf("a byte flip %#x at %d validated", mask, index)
			}
		}
	}
	for index, offset := range []*uint32{
		&second.AcquireOffset, &second.ReleaseOffset, &second.CloseBeginOffset,
	} {
		*offset += 16
		if ValidateTaskScopeAdmissionNativeCodeV1(second) == nil {
			t.Fatalf("a moved entry %d validated", index)
		}
		*offset -= 16
	}
	second.Code = second.Code[:len(second.Code)-1]
	if ValidateTaskScopeAdmissionNativeCodeV1(second) == nil {
		t.Fatal("truncated Code validated")
	}
}

// TestTaskScopeAdmissionNativeV1DecodedCodeIsClosedLeaf decodes every
// instruction: no call, syscall, stack or flag-direction instruction, only
// the SysV scratch registers, base+disp memory forms, branches to
// instruction starts, and exactly one LOCK CMPXCHG per entry.
func TestTaskScopeAdmissionNativeV1DecodedCodeIsClosedLeaf(t *testing.T) {
	code, err := BuildTaskScopeAdmissionNativeCodeV1()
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
		if inst.Op == x86asm.JMP && !actorSlotNativeIsRelV1(inst.Args[0]) {
			t.Fatalf("indirect branch %v at %d", inst, pc)
		}
		pc += inst.Len
	}
	for _, entry := range taskScopeAdmissionNativeEntriesV1(code) {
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
	// One admission CAS per entry; three APPLIED returns, five refusal tails
	// and the LOST tail.
	if locked != 3 || returns != 9 {
		t.Fatalf("LOCK CMPXCHG sites = %d, RET = %d", locked, returns)
	}
}

// TestTaskScopeAdmissionNativeV1HasNoProductionCaller parses every non-test
// Go file under compiler/ and requires that only this file's declarations
// name the TaskScopeAdmissionNative identifiers.
func TestTaskScopeAdmissionNativeV1HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owner := filepath.Join(root, "internal", "buildruntime", "execkernel",
		"task_scope_admission_native_v1.go")
	if _, err := os.Stat(owner); err != nil {
		t.Fatalf("root %s does not hold the emitter: %v", root, err)
	}
	files := 0
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "testdata" || strings.HasPrefix(name, ".") {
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
		if !bytes.Contains(raw, []byte("TaskScopeAdmissionNative")) &&
			!bytes.Contains(raw, []byte("tsax")) {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			ident, ok := node.(*ast.Ident)
			if ok && (strings.Contains(ident.Name, "TaskScopeAdmissionNative") ||
				strings.HasPrefix(ident.Name, "tsax")) {
				t.Errorf("%s names %s", path, ident.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("scanned only %d production files", files)
	}
}
