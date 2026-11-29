package flow

import (
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"testing"
)

// referenceSCCsCalleeFirstV1 is the ordering rule written out literally: of
// the components whose callees are all emitted, emit the one with the smallest
// key. It re-sorts the ready list after every step.
func referenceSCCsCalleeFirstV1(
	raw [][]string,
	graph map[string][]string,
) ([][]string, map[string]int) {
	byKey := func(indexes []int) {
		sort.Slice(indexes, func(i, j int) bool {
			return interproceduralSCCKey(raw[indexes[i]]) <
				interproceduralSCCKey(raw[indexes[j]])
		})
	}
	sort.Slice(raw, func(i, j int) bool {
		return interproceduralSCCKey(raw[i]) < interproceduralSCCKey(raw[j])
	})
	nodeToRaw := map[string]int{}
	for i, scc := range raw {
		for _, name := range scc {
			nodeToRaw[name] = i
		}
	}
	dependencyCount := make([]int, len(raw))
	dependents := make([]map[int]struct{}, len(raw))
	dependencies := make([]map[int]struct{}, len(raw))
	for i := range raw {
		dependents[i] = map[int]struct{}{}
		dependencies[i] = map[int]struct{}{}
	}
	for caller, targets := range graph {
		callerSCC := nodeToRaw[caller]
		for _, target := range targets {
			targetSCC := nodeToRaw[target]
			if callerSCC == targetSCC {
				continue
			}
			if _, exists := dependencies[callerSCC][targetSCC]; exists {
				continue
			}
			dependencies[callerSCC][targetSCC] = struct{}{}
			dependents[targetSCC][callerSCC] = struct{}{}
			dependencyCount[callerSCC]++
		}
	}
	ready := []int(nil)
	for i, count := range dependencyCount {
		if count == 0 {
			ready = append(ready, i)
		}
	}
	byKey(ready)
	out := [][]string(nil)
	for len(ready) > 0 {
		current := ready[0]
		ready = ready[1:]
		out = append(out, append([]string(nil), raw[current]...))
		for dependent := range dependents[current] {
			dependencyCount[dependent]--
			if dependencyCount[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
		byKey(ready)
	}
	nodeSCC := map[string]int{}
	for i, scc := range out {
		for _, name := range scc {
			nodeSCC[name] = i
		}
	}
	return out, nodeSCC
}

// randomCondensationV1 returns shuffled components and a call graph whose
// only cycles lie inside one component. Names share prefixes on purpose, so
// the order of joined keys differs from the order of first members.
func randomCondensationV1(random *rand.Rand) ([][]string, map[string][]string) {
	stems := []string{"a", "a.b", "ab", "a.b.c", "b", "ba", "b.a", "lib.core", "lib.core.x", "z"}
	componentCount := random.Intn(24)
	raw := make([][]string, componentCount)
	graph := map[string][]string{}
	next := 0
	for index := range raw {
		size := 1 + random.Intn(3)
		for member := 0; member < size; member++ {
			name := fmt.Sprintf("%s%d", stems[random.Intn(len(stems))], next)
			next++
			raw[index] = append(raw[index], name)
		}
		sort.Strings(raw[index])
		for member, name := range raw[index] {
			graph[name] = append(graph[name], raw[index][(member+1)%size])
		}
		for callee := 0; callee < index; callee++ {
			if random.Intn(4) != 0 {
				continue
			}
			caller := raw[index][random.Intn(size)]
			target := raw[callee][random.Intn(len(raw[callee]))]
			graph[caller] = append(graph[caller], target)
			if random.Intn(3) == 0 {
				graph[caller] = append(graph[caller], target)
			}
		}
	}
	random.Shuffle(len(raw), func(i, j int) { raw[i], raw[j] = raw[j], raw[i] })
	return raw, graph
}

func cloneComponentsV1(raw [][]string) [][]string {
	out := make([][]string, len(raw))
	for index, component := range raw {
		out[index] = append([]string(nil), component...)
	}
	return out
}

func TestInterproceduralSCCOrderMatchesTheLiteralRuleV1(t *testing.T) {
	random := rand.New(rand.NewSource(20261111))
	for round := 0; round < 400; round++ {
		raw, graph := randomCondensationV1(random)
		wantOrder, wantIndex := referenceSCCsCalleeFirstV1(cloneComponentsV1(raw), graph)
		gotOrder, gotIndex := sortInterproceduralSCCsCalleeFirst(cloneComponentsV1(raw), graph)
		if !reflect.DeepEqual(gotOrder, wantOrder) {
			t.Fatalf("round %d order:\n got %v\nwant %v", round, gotOrder, wantOrder)
		}
		if !reflect.DeepEqual(gotIndex, wantIndex) {
			t.Fatalf("round %d index:\n got %v\nwant %v", round, gotIndex, wantIndex)
		}
		if len(gotOrder) != len(raw) {
			t.Fatalf("round %d emitted %d of %d components", round, len(gotOrder), len(raw))
		}
		for caller, targets := range graph {
			for _, target := range targets {
				if gotIndex[target] > gotIndex[caller] {
					t.Fatalf("round %d: callee %q comes after caller %q", round, target, caller)
				}
			}
		}
	}
}

func TestInterproceduralSCCOrderOfNothingIsNilV1(t *testing.T) {
	order, index := sortInterproceduralSCCsCalleeFirst(nil, nil)
	if order != nil || index == nil || len(index) != 0 {
		t.Fatalf("empty input gave order %#v index %#v", order, index)
	}
}

func TestInterproceduralReadySCCsPopInRisingOrderV1(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	for round := 0; round < 200; round++ {
		var ready interproceduralReadySCCs
		var want []int
		for step := random.Intn(60); step > 0; step-- {
			if len(ready) != 0 && random.Intn(3) == 0 {
				sort.Ints(want)
				if got := ready.pop(); got != want[0] {
					t.Fatalf("round %d popped %d, want %d", round, got, want[0])
				}
				want = want[1:]
				continue
			}
			value := random.Intn(40)
			ready.push(value)
			want = append(want, value)
		}
		sort.Ints(want)
		for _, value := range want {
			if got := ready.pop(); got != value {
				t.Fatalf("round %d drained %d, want %d", round, got, value)
			}
		}
		if len(ready) != 0 {
			t.Fatalf("round %d left %d entries", round, len(ready))
		}
	}
}
