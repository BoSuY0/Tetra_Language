package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestAggregateClaimRequiresCanonicalInitialDropState(t *testing.T) {
	for _, change := range []string{"valid", "external-word", "bit", "word", "clear", "missing"} {
		t.Run(change, func(t *testing.T) {
			b, _ := rawAggregateBuilderV1(t)
			fn := Function{Name: "main", ReleaseBindings: b.releaseBindings, Ops: b.ops}
			for _, op := range fn.Ops {
				if len(op.AggregateTransfers) == 0 {
					continue
				}
				for index := range fn.ReleaseBindings {
					binding := &fn.ReleaseBindings[index]
					if binding.BirthID != op.ID+":output:0" {
						continue
					}
					binding.DropFlags = releaseIncomingDropFlags(
						b.releasePool, binding.DescriptorID, "aggregate-state:"+op.ID)
					switch change {
					case "external-word":
						binding.DropFlags[0].StateValueID = "unrelated-state:0"
					case "bit":
						binding.DropFlags[0].BitIndex++
					case "word":
						binding.DropFlags[0].WordIndex++
					case "clear":
						binding.DropFlags[0].Mode = releasecontract.ReleaseDropFlagAlwaysClear
					case "missing":
						binding.DropFlags = binding.DropFlags[1:]
					}
				}
			}
			err := VerifyAggregateReleaseContinuityV1(fn, b.releasePool)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s initial drop-state proof: %v", change, err)
			}
		})
	}
}
