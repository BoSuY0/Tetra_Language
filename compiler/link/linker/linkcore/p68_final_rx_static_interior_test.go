package linkcore

import "testing"

// The refusal names the last control edge into the entered offset and into the
// start of the walk that reached the instruction around it. The text is exact:
// it is what a failed link prints.
func TestP68ReachableFinalCodeV3NamesTheEdgesIntoAnInstructionInterior(t *testing.T) {
	const prefix = "P68 final RX: control at 0x400004 enters instruction interior at 0x400002 "
	for _, test := range []struct {
		name  string
		code  []byte
		seeds []int
		want  string
	}{
		{
			// JMP +1 lands inside the UD2 that the second seed starts.
			"separately seeded", []byte{0xeb, 0x01, 0x0f, 0x0b}, []int{0, 2},
			"P68 final RX: control at 0x400003 enters instruction interior at 0x400002 " +
				"in extent [0,4), seed=false predecessor={from:0 kind:direct} " +
				"owner-root=2 root-predecessor={from:0 kind:} steps=0",
		},
		{
			// NOP, NOP, MOV EAX, 1, then JMP back into the MOV. The walk back
			// from the MOV follows two fallthrough edges to the seed.
			"reached by fallthrough",
			[]byte{0x90, 0x90, 0xb8, 0x01, 0x00, 0x00, 0x00, 0xeb, 0xfb}, []int{0},
			prefix + "in extent [0,9), seed=false predecessor={from:7 kind:direct} " +
				"owner-root=0 root-predecessor={from:0 kind:} steps=2",
		},
		{
			// JMP +0 to the MOV, then JMP back into it. The walk back stops at
			// the direct edge.
			"reached by a direct edge",
			[]byte{0xeb, 0x00, 0xb8, 0x01, 0x00, 0x00, 0x00, 0xeb, 0xfb}, []int{0},
			prefix + "in extent [0,9), seed=false predecessor={from:7 kind:direct} " +
				"owner-root=2 root-predecessor={from:0 kind:direct} steps=0",
		},
		{
			// The MOV is a seed itself and is also reached by fallthrough.
			"seeded and reached by fallthrough",
			[]byte{0x90, 0x90, 0xb8, 0x01, 0x00, 0x00, 0x00, 0xeb, 0xfb}, []int{2, 0},
			prefix + "in extent [0,9), seed=false predecessor={from:7 kind:direct} " +
				"owner-root=2 root-predecessor={from:1 kind:fallthrough} steps=0",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			unresolved, err := p68ReachableFinalCodeV3(
				test.code, []p68FinalRXExtentV3{{0, len(test.code)}}, test.seeds, 0x400000,
			)
			if unresolved != 0 || err == nil || err.Error() != test.want {
				t.Fatalf("unresolved %d, error:\n%v\nwant:\n%s", unresolved, err, test.want)
			}
		})
	}
}
