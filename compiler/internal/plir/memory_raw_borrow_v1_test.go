package plir

import (
	"strings"
	"testing"
)

const rawBorrowSourceV1 = `
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, a, m)
        let address = core.borrow_raw(v)
        let alias = address
        let before = core.load_i32(alias, m)
        let written = core.store_i32(alias, 17, m)
        let byte_written = core.store_u8(address, 19, m)
        let after = core.load_u8(address, m)
        drop(v)
        drop(a)
        return before
func main() -> Int:
    return 0
`

func TestRawBorrowV1LocalProjectionAliasAndScalarAccess(t *testing.T) {
	program, err := FromCheckedProgram(checkedProgram(t, rawBorrowSourceV1))
	if err != nil {
		t.Fatal(err)
	}
	fn := findPLIRFunction(t, program, "worker")
	if err := verifyCanonicalRawTryReleaseV1(fn, program.ReleaseDescriptorPool); err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	borrows, accesses := 0, 0
	for _, op := range fn.Ops {
		if op.RawBorrow != nil {
			borrows++
		}
		if op.RawAccess != nil {
			accesses++
		}
	}
	if borrows != 2 || accesses != 4 {
		t.Fatalf("incomplete pointer lifetime: borrows=%d accesses=%d", borrows, accesses)
	}
}

func TestRawBorrowV1RejectsForgedProjectionAndAccess(t *testing.T) {
	for _, mutation := range []string{
		"missing-projection", "missing-access", "wrong-owner", "wrong-projection-input",
		"wrong-projection-target", "wrong-projection-scope", "wrong-pointer-type",
		"wrong-parent", "wrong-alias-input", "wrong-alias-owner", "alias-as-call",
		"projection-consumes", "access-consumes", "mixed-metadata", "wrong-access-scope",
		"unknown-loan", "wrong-access-pointer", "missing-access-input", "extra-access-input",
		"wrong-access-output", "pointer-as-capability", "owner-as-capability",
		"owner-as-stored-value", "pointer-as-stored-value", "unknown-capability",
		"wrong-capability-type", "unknown-stored-value", "byte-overflow", "negative-byte",
		"i32-overflow", "pointer-return", "owner-access-output", "pointer-access-output",
		"alias-before-parent", "read-after-drop", "projection-before-publication",
		"read-on-allocation-failure",
		"pointer-overwrites-owner", "pointer-output-kind",
	} {
		t.Run(mutation, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawBorrowSourceV1)
			fn := &program.Funcs[index]
			var projection, alias, read, write, byteWrite, ownerDrop *Operation
			for i := range fn.Ops {
				op := &fn.Ops[i]
				switch {
				case op.RawBorrow != nil && op.RawBorrow.Parent == "":
					projection = op
				case op.RawBorrow != nil:
					alias = op
				case op.CallTarget == "core.load_i32":
					read = op
				case op.CallTarget == "core.store_i32":
					write = op
				case op.CallTarget == "core.store_u8":
					byteWrite = op
				case op.Kind == OpRelease && len(op.Inputs) == 1 && op.Inputs[0] == "v":
					ownerDrop = op
				}
			}
			if projection == nil || alias == nil || read == nil || write == nil || byteWrite == nil {
				t.Fatal("missing borrow fixture operations")
			}
			switch mutation {
			case "missing-projection":
				projection.RawBorrow = nil
			case "missing-access":
				read.RawAccess = nil
			case "wrong-owner":
				projection.RawBorrow.BindingID = "missing"
			case "wrong-projection-input":
				projection.Inputs[0] = "a"
			case "wrong-projection-target":
				projection.CallTarget = "core.ptr_add"
			case "wrong-projection-scope":
				projection.RawBorrow.Scope = "function"
			case "wrong-pointer-type":
				for i := range fn.Values {
					if fn.Values[i].ID == projection.Outputs[0] {
						fn.Values[i].Type = "u64"
					}
				}
			case "pointer-overwrites-owner":
				projection.Outputs[0] = "local:v"
				for i := range fn.Values {
					if fn.Values[i].ID == "local:v" {
						fn.Values[i].Type = "ptr"
					}
				}
			case "pointer-output-kind":
				for i := range fn.Values {
					if fn.Values[i].ID == projection.Outputs[0] {
						fn.Values[i].Kind = ValueParam
					}
				}
			case "wrong-parent":
				alias.RawBorrow.Parent = "local:missing"
			case "wrong-alias-input":
				alias.Inputs[0] = "v"
			case "wrong-alias-owner":
				alias.RawBorrow.BindingID = "missing"
			case "alias-as-call":
				alias.Kind = OpCall
			case "projection-consumes":
				projection.ReleaseUses = []ReleaseUseV1{{Role: ReleaseUseConsume}}
			case "access-consumes":
				read.ReleaseUses = []ReleaseUseV1{{Role: ReleaseUseConsume}}
			case "mixed-metadata":
				read.RawBorrow = projection.RawBorrow
			case "wrong-access-scope":
				read.RawAccess.Scope = "function"
			case "unknown-loan":
				read.RawAccess.Borrow = "local:missing"
			case "wrong-access-pointer":
				read.Inputs[0] = "address"
			case "missing-access-input":
				read.Inputs = read.Inputs[:1]
			case "extra-access-input":
				read.Inputs = append(read.Inputs, "m")
			case "wrong-access-output":
				read.Outputs[0] = "missing"
			case "pointer-as-capability":
				read.Inputs[1] = "address"
			case "owner-as-capability":
				read.Inputs[1] = "v"
			case "owner-as-stored-value":
				write.Inputs[1] = "v"
			case "pointer-as-stored-value":
				write.Inputs[1] = "alias"
			case "unknown-capability":
				read.Inputs[1] = "missing"
			case "wrong-capability-type":
				read.Inputs[1] = "before"
			case "unknown-stored-value":
				write.Inputs[1] = "missing"
			case "byte-overflow":
				byteWrite.Inputs[1] = "256"
			case "negative-byte":
				byteWrite.Inputs[1] = "-1"
			case "i32-overflow":
				write.Inputs[1] = "2147483648"
			case "pointer-return":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpReturn {
						fn.Ops[i].Inputs = []string{"address"}
					}
				}
			case "owner-access-output":
				read.Outputs[0] = "local:v"
			case "pointer-access-output":
				read.Outputs[0] = "local:address"
			case "alias-before-parent":
				moveRawBorrowOperationV1(t, fn, alias, projection, false)
			case "read-after-drop":
				if ownerDrop == nil {
					t.Fatal("missing allocation drop")
				}
				moveRawBorrowOperationV1(t, fn, read, ownerDrop, true)
			case "projection-before-publication":
				for i := range fn.Ops {
					if fn.Ops[i].CallTarget == "core.allocate_raw" {
						moveRawBorrowOperationV1(t, fn, projection, &fn.Ops[i], false)
						break
					}
				}
			case "read-on-allocation-failure":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpTryFailure {
						moveRawBorrowOperationV1(t, fn, read, &fn.Ops[i], false)
						break
					}
				}
			}
			if err := verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool); err == nil {
				t.Fatal("forged pointer proof passed independent lifecycle verification")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("forged pointer proof passed program verification")
			}
		})
	}
}

func moveRawBorrowOperationV1(t *testing.T, fn *Function, op, anchor *Operation, after bool) {
	t.Helper()
	removed, inserted := false, false
	for i := range fn.Blocks {
		block := &fn.Blocks[i]
		var ids []string
		for _, id := range block.Ops {
			if id == op.ID {
				removed = true
				continue
			}
			if id == anchor.ID && !after {
				ids = append(ids, op.ID)
				inserted = true
			}
			ids = append(ids, id)
			if id == anchor.ID && after {
				ids = append(ids, op.ID)
				inserted = true
			}
		}
		block.Ops = ids
	}
	op.Block = anchor.Block
	if !removed || !inserted {
		t.Fatal("cannot relocate fixture operation")
	}
}

func TestRawBorrowV1NamedScalarStore(t *testing.T) {
	source := strings.Replace(rawBorrowSourceV1, "alias, 17, m", "alias, before, m", 1)
	program, _ := rawTryProgramV1(t, source)
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestRawBorrowV1NestedScopeRetiresOnlyInnerAlias(t *testing.T) {
	const source = `
func worker(v: consume raw.Allocation, m: cap.mem) -> Int uses mem:
    unsafe:
        let address = core.borrow_raw(v)
        unsafe:
            let alias = address
            let inner = core.load_i32(alias, m)
        let outer = core.load_i32(address, m)
        return outer
func main() -> Int:
    return 0
`
	for _, forged := range []bool{false, true} {
		program, index := rawTryProgramV1(t, source)
		fn := &program.Funcs[index]
		if forged {
			for i := range fn.Ops {
				op := &fn.Ops[i]
				if op.RawAccess != nil && len(op.Outputs) == 1 && op.Outputs[0] == "local:outer" {
					op.RawAccess.Borrow = "local:alias"
					op.Inputs[0] = "alias"
				}
			}
		}
		err := verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool)
		if (err != nil) != forged {
			t.Fatalf("inner alias expiry: forged=%v, err=%v", forged, err)
		}
		if err := VerifyProgram(program); (err != nil) != forged {
			t.Fatalf("program inner alias expiry: forged=%v, err=%v", forged, err)
		}
	}
}
