package memoryfacts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

// deterministicFactKeyForTest builds the key of a fact from its ten fields.
func deterministicFactKeyForTest(f Fact) string {
	return strings.Join([]string{
		string(f.ID),
		f.ProgramID,
		f.FunctionID,
		f.ValueID,
		f.AllocationSiteID,
		f.ProofID,
		string(f.Claim),
		string(f.SourceStage),
		string(f.ParentFactID),
		f.LoweredArtifactID,
	}, "\x00")
}

// sortFactsComparingBuiltKeysForTest orders facts with a comparison that
// builds both keys every time it is asked.
func sortFactsComparingBuiltKeysForTest(facts []Fact) {
	sort.Slice(facts, func(i, j int) bool {
		return deterministicFactKeyForTest(facts[i]) < deterministicFactKeyForTest(facts[j])
	})
}

// factsForOrderTest gives facts whose keys repeat, so that the order of equal
// keys shows. SourceSpan is no part of the key and names the fact.
func factsForOrderTest(random *rand.Rand, count int) []Fact {
	stages := []SourceStage{StageSemantics, StagePLIR, StageLowering, StageOptimization}
	facts := make([]Fact, count)
	for i := range facts {
		facts[i] = Fact{
			ID:                FactID(fmt.Sprintf("fact-%d", random.Intn(count/3+1))),
			ProgramID:         "program",
			FunctionID:        fmt.Sprintf("fn%d", random.Intn(3)),
			ValueID:           fmt.Sprintf("v%d", random.Intn(2)),
			AllocationSiteID:  []string{"", "site"}[random.Intn(2)],
			ProofID:           []string{"", "proof\x00a", "proof"}[random.Intn(3)],
			SourceStage:       stages[random.Intn(len(stages))],
			ParentFactID:      FactID([]string{"", "parent"}[random.Intn(2)]),
			LoweredArtifactID: []string{"", "artifact"}[random.Intn(2)],
			SourceSpan:        fmt.Sprintf("span-%d", i),
		}
		for derived := random.Intn(4); derived > 0; derived-- {
			facts[i].DerivedFactIDs = append(
				facts[i].DerivedFactIDs,
				FactID(fmt.Sprintf("derived-%d", random.Intn(5))),
			)
		}
	}
	return facts
}

// The order must not depend on how the keys are held: facts of one key keep
// the places the comparison of built keys gives them.
func TestSortFactsByDeterministicKeyOrdersLikeComparingBuiltKeys(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	for _, count := range []int{0, 1, 2, 3, 11, 12, 13, 24, 50, 51, 200, 1000, 5000} {
		for round := 0; round < 4; round++ {
			facts := factsForOrderTest(random, count)
			want := append([]Fact(nil), facts...)
			sortFactsComparingBuiltKeysForTest(want)
			sortFactsByDeterministicKey(facts)
			if len(facts) != len(want) {
				t.Fatalf("%d facts: %d are left", count, len(facts))
			}
			for i := range want {
				if !reflect.DeepEqual(facts[i], want[i]) {
					t.Fatalf("%d facts, round %d: place %d holds %s, want %s",
						count, round, i, facts[i].SourceSpan, want[i].SourceSpan)
				}
			}
			for i := 1; i < len(facts); i++ {
				if deterministicFactKey(&facts[i-1]) > deterministicFactKey(&facts[i]) {
					t.Fatalf("%d facts: place %d is out of order", count, i)
				}
			}
		}
	}
}

func TestDeterministicFactKeyJoinsTheTenFields(t *testing.T) {
	fact := Fact{
		ID: "id", ProgramID: "program", FunctionID: "function", ValueID: "value",
		AllocationSiteID: "site", ProofID: "proof", Claim: "claim",
		SourceStage: StageValidation, ParentFactID: "parent", LoweredArtifactID: "artifact",
		SourceSpan: "not in the key",
	}
	want := "id\x00program\x00function\x00value\x00site\x00proof\x00claim\x00validation" +
		"\x00parent\x00artifact"
	if got := deterministicFactKey(&fact); got != want || got != deterministicFactKeyForTest(fact) {
		t.Fatalf("key = %q, want %q", got, want)
	}
}

// snapshotDigestForTest computes the digest from the facts in the order the
// comparison of built keys gives.
func snapshotDigestForTest(t *testing.T, snapshot Snapshot) string {
	t.Helper()
	facts := snapshot.Facts()
	sortFactsComparingBuiltKeysForTest(facts)
	for i := range facts {
		derived := facts[i].DerivedFactIDs
		sort.Slice(derived, func(a, b int) bool { return derived[a] < derived[b] })
	}
	raw, err := json.Marshal(struct {
		ProgramID string `json:"program_id"`
		Facts     []Fact `json:"facts"`
	}{ProgramID: snapshot.programID, Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestSnapshotDigestAndFactListsKeepTheirOrder(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	for _, count := range []int{0, 1, 30, 400} {
		facts := factsForOrderTest(random, count)
		snapshot := Snapshot{programID: "program", facts: facts, byID: map[FactID]*Fact{}}
		var ids []FactID
		for i := range facts {
			// Facts of one id differ here, so each gets an id of its own.
			id := FactID(fmt.Sprintf("%s#%d", facts[i].ID, i))
			held := facts[i]
			held.ID = FactID(fmt.Sprintf("fact-%d", i%7))
			snapshot.byID[id] = &held
			ids = append(ids, id)
		}
		before := slices.Clone(facts)
		if got, want := snapshot.Digest(), snapshotDigestForTest(t, snapshot); got != want {
			t.Fatalf("%d facts: digest = %s, want %s", count, got, want)
		}
		if !reflect.DeepEqual(facts, before) {
			t.Fatalf("%d facts: the digest reordered the snapshot", count)
		}

		got := snapshot.factsForIDs(ids)
		want := make([]Fact, 0, len(ids))
		for _, id := range ids {
			want = append(want, cloneFact(*snapshot.byID[id]))
		}
		sortFactsComparingBuiltKeysForTest(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%d facts: the list for ids is in another order", count)
		}
	}
}
