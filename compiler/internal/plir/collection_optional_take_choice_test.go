package plir

import (
	"slices"
	"strings"
	"testing"
)

const nominalOptionalMixedTakeV4 = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(23)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(4)
    let absent: Packet? = none
    items[3] = absent
    let present: Packet? = Packet(bytes: first())
    items[1] = present
    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Packet? = items[picked]
    let incoming: Packet? = Packet(bytes: fresh())
    items[picked] = incoming
    var length: Int = 2
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem:
    return take_slot(false)
`

func TestNominalOptionalMixedTakeKeepsExactProofV4(t *testing.T) {
	for _, tc := range []struct{ name, diagnostic string }{
		{"unchanged", ""},
		{"none_claims_member", "nominal take lacks exact resident move-out"},
		{"unwritten_slot", "nominal take lacks exact resident move-out"},
		{"refill_different_slot", "nominal refill lacks exact move-out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := aggregateOverwriteProgramV15(t, nominalOptionalMixedTakeV4)
			at := slices.IndexFunc(program.Funcs, func(fn Function) bool {
				return slices.ContainsFunc(fn.Ops, func(op Operation) bool {
					return op.CollectionOptionalMoveOutV4 != nil
				})
			})
			if at < 0 {
				t.Fatal("missing nominal take function")
			}
			fn := &program.Funcs[at]
			layout, known := nominalOptionalTakeLayoutForV4(fn.Ops)
			if !known || layout.refillAt < 0 {
				t.Fatal("missing nominal take and refill")
			}
			row := fn.Ops[layout.takeAt].CollectionOptionalMoveOutV4
			none, member := &row.Choice.Alternatives[0], row.Choice.Alternatives[1]
			if none.Slot != 3 || none.MemberBindingID != "" || none.MemberTokenID != "" ||
				none.ResidentBindingID == "" || member.Slot != 1 || member.MemberBindingID == "" {
				t.Fatalf("take alternatives = %+v", row.Choice.Alternatives)
			}
			switch tc.name {
			case "none_claims_member":
				none.MemberBindingID, none.MemberTokenID = member.MemberBindingID, member.MemberTokenID
			case "unwritten_slot":
				fn.Ops[layout.takeAt-2].Inputs[0] = "2"
				none.Slot = 2
			case "refill_different_slot":
				fn.Ops[layout.refillAt].Inputs[1] = "1"
			}
			err := VerifyProgram(program)
			if tc.diagnostic == "" && err != nil ||
				tc.diagnostic != "" && (err == nil || !strings.Contains(err.Error(), tc.diagnostic)) {
				t.Fatalf("verify = %v; want %q", err, tc.diagnostic)
			}
		})
	}
}
