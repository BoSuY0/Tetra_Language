package linker

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/runtimeabi"
)

type ApplicationChildEdgeV1 struct {
	Ordinal           uint32
	SupervisorSymbol  string
	FactoryRegistryID uint32
}

type ApplicationSupervisorNodeV1 struct {
	Symbol              string
	ApplicationIDDigest [32]byte
	SpecDigest          [32]byte
	Children            []ApplicationChildEdgeV1
}

type ApplicationTreePlanV1 struct {
	RootSymbol      string
	PreorderSymbols []string
	SupervisorCount uint32
	ActorCount      uint32
	MaxDepth        uint32
}

func BuildApplicationTreeV1(nodes []ApplicationSupervisorNodeV1) (ApplicationTreePlanV1, error) {
	if len(nodes) == 0 || len(nodes) > runtimeabi.SupervisorMaxRuntimeRowsV1 {
		return ApplicationTreePlanV1{}, fmt.Errorf("application supervisor count is invalid")
	}
	bySymbol := make(map[string]ApplicationSupervisorNodeV1, len(nodes))
	indegree := make(map[string]uint32, len(nodes))
	applicationID := nodes[0].ApplicationIDDigest
	if applicationID == ([32]byte{}) {
		return ApplicationTreePlanV1{}, fmt.Errorf("application identity digest is zero")
	}
	actorCount := uint64(1)
	for _, node := range nodes {
		if node.Symbol == "" || node.SpecDigest == ([32]byte{}) ||
			node.ApplicationIDDigest != applicationID {
			return ApplicationTreePlanV1{}, fmt.Errorf("application supervisor identity is invalid")
		}
		if _, exists := bySymbol[node.Symbol]; exists {
			return ApplicationTreePlanV1{}, fmt.Errorf(
				"duplicate application supervisor symbol %q",
				node.Symbol,
			)
		}
		if len(node.Children) > runtimeabi.SupervisorMaxChildrenV1 {
			return ApplicationTreePlanV1{}, fmt.Errorf("application supervisor has more than 64 children")
		}
		for index, child := range node.Children {
			if child.Ordinal != uint32(index) {
				return ApplicationTreePlanV1{}, fmt.Errorf("application child ordinals are not dense")
			}
			nested := child.SupervisorSymbol != ""
			if nested && child.FactoryRegistryID != 0 || !nested &&
				(child.FactoryRegistryID < runtimeabi.SupervisorFactoryFirstIDV1 ||
					child.FactoryRegistryID > runtimeabi.SupervisorFactoryLastIDV1) {
				return ApplicationTreePlanV1{}, fmt.Errorf("application child target is invalid")
			}
		}
		actorCount += uint64(len(node.Children))
		bySymbol[node.Symbol] = ApplicationSupervisorNodeV1{
			Symbol: node.Symbol, ApplicationIDDigest: node.ApplicationIDDigest,
			SpecDigest: node.SpecDigest, Children: append([]ApplicationChildEdgeV1(nil), node.Children...),
		}
	}
	// A nested-supervisor edge replaces the ordinary child at that ordinal, so
	// each nested node was counted once both as an edge and in the root offset.
	if actorCount > 4_096 {
		return ApplicationTreePlanV1{}, fmt.Errorf("application has more than 4,096 initial actors")
	}
	for _, node := range bySymbol {
		for _, child := range node.Children {
			if child.SupervisorSymbol == "" {
				continue
			}
			if child.SupervisorSymbol == node.Symbol {
				return ApplicationTreePlanV1{}, fmt.Errorf("application supervisor self edge")
			}
			if _, exists := bySymbol[child.SupervisorSymbol]; !exists {
				return ApplicationTreePlanV1{}, fmt.Errorf(
					"application supervisor target %q is absent",
					child.SupervisorSymbol,
				)
			}
			indegree[child.SupervisorSymbol]++
			if indegree[child.SupervisorSymbol] > 1 {
				return ApplicationTreePlanV1{}, fmt.Errorf("application supervisor has multiple parents")
			}
		}
	}
	roots := make([]string, 0, 1)
	for symbol := range bySymbol {
		if indegree[symbol] == 0 {
			roots = append(roots, symbol)
		}
	}
	sort.Strings(roots)
	if len(roots) != 1 {
		return ApplicationTreePlanV1{}, fmt.Errorf("application must have one supervisor root")
	}
	visiting := make(map[string]bool, len(nodes))
	visited := make(map[string]bool, len(nodes))
	preorder := make([]string, 0, len(nodes))
	var maxDepth uint32
	var walk func(string, uint32) error
	walk = func(symbol string, depth uint32) error {
		if depth > 32 {
			return fmt.Errorf("application supervisor depth exceeds 32")
		}
		if visiting[symbol] {
			return fmt.Errorf("application supervisor graph has a back edge")
		}
		if visited[symbol] {
			return nil
		}
		visiting[symbol] = true
		visited[symbol] = true
		preorder = append(preorder, symbol)
		if depth > maxDepth {
			maxDepth = depth
		}
		node := bySymbol[symbol]
		for _, child := range node.Children {
			if child.SupervisorSymbol != "" {
				if err := walk(child.SupervisorSymbol, depth+1); err != nil {
					return err
				}
			}
		}
		visiting[symbol] = false
		return nil
	}
	if err := walk(roots[0], 1); err != nil {
		return ApplicationTreePlanV1{}, err
	}
	if len(visited) != len(nodes) {
		return ApplicationTreePlanV1{}, fmt.Errorf(
			"application has unreachable supervisor specifications",
		)
	}
	return ApplicationTreePlanV1{
		RootSymbol: roots[0], PreorderSymbols: preorder,
		SupervisorCount: uint32(len(nodes)), ActorCount: uint32(actorCount), MaxDepth: maxDepth,
	}, nil
}
