package lower

import "testing"

func TestInheritedAggregateResultV3Native(t *testing.T) {
	result := inheritedAggregatePipelineV3(t, aggregateResultNamedSourceV1)
	assertInheritedAggregateNativeV3(t, result)
}
