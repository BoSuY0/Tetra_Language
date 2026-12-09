package linker

import (
	"reflect"
	"strconv"
	"testing"
)

func TestApplicationTreeUsesDensePreorderAndExactCountsV1(t *testing.T) {
	app := [32]byte{1}
	nodes := []ApplicationSupervisorNodeV1{
		{
			Symbol: "root", ApplicationIDDigest: app, SpecDigest: [32]byte{2},
			Children: []ApplicationChildEdgeV1{
				{Ordinal: 0, FactoryRegistryID: 0x1000},
				{Ordinal: 1, SupervisorSymbol: "nested"},
			},
		},
		{
			Symbol: "nested", ApplicationIDDigest: app, SpecDigest: [32]byte{3},
			Children: []ApplicationChildEdgeV1{
				{Ordinal: 0, FactoryRegistryID: 0x1001},
			},
		},
	}
	plan, err := BuildApplicationTreeV1(nodes)
	if err != nil {
		t.Fatal(err)
	}
	if plan.RootSymbol != "root" ||
		!reflect.DeepEqual(plan.PreorderSymbols, []string{"root", "nested"}) ||
		plan.SupervisorCount != 2 || plan.ActorCount != 4 || plan.MaxDepth != 2 {
		t.Fatalf("application plan = %#v", plan)
	}
}

func TestRestartTreeRejectsCyclesMultipleParentsAndApplicationDriftV1(t *testing.T) {
	app := [32]byte{1}
	tests := map[string][]ApplicationSupervisorNodeV1{
		"cycle": {
			{
				Symbol: "a", ApplicationIDDigest: app, SpecDigest: [32]byte{1},
				Children: []ApplicationChildEdgeV1{{SupervisorSymbol: "b"}},
			},
			{
				Symbol: "b", ApplicationIDDigest: app, SpecDigest: [32]byte{2},
				Children: []ApplicationChildEdgeV1{{SupervisorSymbol: "a"}},
			},
		},
		"multiple-parent": {
			{
				Symbol: "a", ApplicationIDDigest: app, SpecDigest: [32]byte{1},
				Children: []ApplicationChildEdgeV1{
					{SupervisorSymbol: "c"},
					{Ordinal: 1, SupervisorSymbol: "b"},
				},
			},
			{
				Symbol: "b", ApplicationIDDigest: app, SpecDigest: [32]byte{2},
				Children: []ApplicationChildEdgeV1{{SupervisorSymbol: "c"}},
			},
			{Symbol: "c", ApplicationIDDigest: app, SpecDigest: [32]byte{3}},
		},
		"application-drift": {
			{
				Symbol: "a", ApplicationIDDigest: app, SpecDigest: [32]byte{1},
				Children: []ApplicationChildEdgeV1{{SupervisorSymbol: "b"}},
			},
			{Symbol: "b", ApplicationIDDigest: [32]byte{9}, SpecDigest: [32]byte{2}},
		},
	}
	for name, nodes := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := BuildApplicationTreeV1(nodes); err == nil {
				t.Fatal("invalid application tree accepted")
			}
		})
	}
}

func TestApplicationTreeRejectsActorAndDepthBoundsV1(t *testing.T) {
	app := [32]byte{1}
	deep := make([]ApplicationSupervisorNodeV1, 33)
	for index := range deep {
		deep[index] = ApplicationSupervisorNodeV1{
			Symbol:              supervisorTreeSymbolForTestV1(index),
			ApplicationIDDigest: app,
			SpecDigest:          [32]byte{byte(index + 1)},
		}
		if index+1 < len(deep) {
			deep[index].Children = []ApplicationChildEdgeV1{{
				SupervisorSymbol: supervisorTreeSymbolForTestV1(index + 1),
			}}
		}
	}
	if _, err := BuildApplicationTreeV1(deep); err == nil {
		t.Fatal("depth 33 accepted")
	}
}

func supervisorTreeSymbolForTestV1(value int) string {
	return "s" + strconv.Itoa(value)
}
