package plir

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/releasecontract"
)

// A complete claim initializes every destination flag. Dynamic state belongs
// exclusively to that claim; it cannot inherit an arbitrary incoming word.
func aggregateClaimStateIsCanonicalV1(
	binding ReleaseBindingV1, op Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	pool := releasecontract.ReleaseDescriptorPoolV1{}
	for _, descriptor := range descriptors {
		pool.Descriptors = append(pool.Descriptors, descriptor)
	}
	constant := releaseAlwaysSetDropFlags(pool, binding.DescriptorID)
	dynamic := releaseIncomingDropFlags(pool, binding.DescriptorID, "aggregate-state:"+op.ID)
	return reflect.DeepEqual(binding.DropFlags, constant) ||
		reflect.DeepEqual(binding.DropFlags, dynamic)
}

func (b *builder) addLocalAggregateStateValuesV1(binding ReleaseBindingV1, op Operation) error {
	seen := map[string]bool{}
	for _, flag := range binding.DropFlags {
		if flag.Mode != releasecontract.ReleaseDropFlagBitset || seen[flag.StateValueID] {
			continue
		}
		seen[flag.StateValueID] = true
		if _, exists := b.values[flag.StateValueID]; exists {
			return fmt.Errorf("plir: duplicate local aggregate state %q", flag.StateValueID)
		}
		b.addValue(Value{
			ID: flag.StateValueID, Kind: ValueDropState, Type: "u64", Source: op.Source,
			Region:     "fn:" + b.fn.Name,
			Provenance: Provenance{Kind: ProvenanceUnknown, Root: "drop-state:" + binding.ValueID},
			Lifetime:   Lifetime{Birth: binding.BirthID, Death: "release", Owner: binding.ValueID},
			Borrow:     BorrowMove,
		})
	}
	return nil
}
