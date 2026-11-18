package fromplir

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

// candidateValueIDsReferenceV1 builds the candidate IDs of a path as one list,
// as the two lookups did before they walked the candidates in place.
func candidateValueIDsReferenceV1(path string, values map[string]plir.Value) []string {
	owner := normalizeOwnerID(path)
	if owner == "" {
		return nil
	}
	candidates := []string{owner}
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		candidates = append(candidates, prefix+owner)
	}
	if path != owner {
		candidates = append(candidates, path)
		for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
			candidates = append(candidates, prefix+path)
		}
	}
	out := candidates[:0]
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if candidate == "" || seen[candidate] {
			continue
		}
		if len(values) > 0 {
			if _, ok := values[candidate]; !ok && !strings.Contains(candidate, ":") {
				continue
			}
		}
		seen[candidate] = true
		out = append(out, candidate)
	}
	return out
}

func sourceFactIDForPathReferenceV1(
	path string,
	factIDs map[plirFactKey]FactID,
	values map[string]plir.Value,
) FactID {
	for _, valueID := range candidateValueIDsReferenceV1(path, values) {
		for _, kind := range []plir.FactKind{
			plir.FactBorrowedImm,
			plir.FactBorrowedMut,
			plir.FactProvenanceKnown,
			plir.FactOwned,
			plir.FactNoEscape,
		} {
			if id := factIDs[plirFactKey{kind: kind, valueID: valueID}]; id != "" {
				return id
			}
		}
	}
	return ""
}

func valueIDForPathReferenceV1(path string, values map[string]plir.Value) string {
	for _, valueID := range candidateValueIDsReferenceV1(path, values) {
		if _, ok := values[valueID]; ok {
			return valueID
		}
	}
	return ""
}

// allocationInputUsesReferenceV1 builds the three field prefixes of the
// allocation name, as the check did before it compared in place.
func allocationInputUsesReferenceV1(input string, allocName string) bool {
	input = strings.TrimSpace(input)
	allocName = strings.TrimSpace(allocName)
	if input == "" || allocName == "" {
		return false
	}
	if input == allocName || input == "alloc_intent:"+allocName {
		return true
	}
	prefixes := []string{
		allocName + ".",
		"alloc_intent:" + allocName + ".",
		"view:" + allocName + ".",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(input, prefix) {
			return true
		}
	}
	return false
}

// candidatePathsForTestV1 lists paths with zero, one or two prefixes in front
// of a short, dotted, empty, spaced or long name. The long names do not fit
// the buffer the prefixed lookups write into.
func candidatePathsForTestV1() []string {
	prefixes := []string{
		"", "view:", "alloc_intent:", "local:", "param:", "derived:", "other:", " ", "view",
	}
	names := []string{
		"", "x", "x.y", ".x", "x ", ":", strings.Repeat("n", 83), strings.Repeat("m", 84),
		strings.Repeat("long", 40) + ".field",
	}
	out := make([]string, 0, len(prefixes)*len(prefixes)*len(names))
	for _, first := range prefixes {
		for _, second := range prefixes {
			for _, name := range names {
				out = append(out, first+second+name)
			}
		}
	}
	return out
}

// candidateKeysForTestV1 lists every name a lookup of the path can try, and a
// few it must not.
func candidateKeysForTestV1(path string) []string {
	owner := normalizeOwnerID(path)
	keys := []string{path, owner, strings.TrimSpace(path), "", "noise", "local:noise"}
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		keys = append(keys, prefix+owner, prefix+path, prefix+strings.TrimSpace(path))
	}
	seen := map[string]bool{}
	out := keys[:0]
	for _, key := range keys {
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// Walking the candidate IDs in place finds the same value ID as building the
// list: for values holding any one candidate, all of them, or all but one.
func TestValueIDForPathMatchesTheCandidateList(t *testing.T) {
	found := 0
	for _, path := range candidatePathsForTestV1() {
		keys := candidateKeysForTestV1(path)
		all := map[string]plir.Value{}
		for _, key := range keys {
			all[key] = plir.Value{ID: key}
		}
		maps := []map[string]plir.Value{nil, {}, all}
		for _, key := range keys {
			maps = append(maps, map[string]plir.Value{key: all[key]})
			without := map[string]plir.Value{}
			for other, value := range all {
				if other != key {
					without[other] = value
				}
			}
			maps = append(maps, without)
		}
		for _, values := range maps {
			want := valueIDForPathReferenceV1(path, values)
			if got := valueIDForPath(path, values); got != want {
				t.Fatalf("path %q in %d values: got %q, want %q", path, len(values), got, want)
			}
			if want != "" {
				found++
			}
		}
	}
	if found < 10000 {
		t.Fatalf("the sweep finds a value ID %d times", found)
	}

	for _, row := range []struct {
		path string
		keys []string
		want string
	}{
		{"x", []string{"x", "view:x"}, "x"},
		{"x", []string{"param:x", "local:x"}, "local:x"},
		{"x.y", []string{"local:x.y", "param:x"}, "param:x"},
		{"x.y", []string{"x.y", "view:x.y"}, "x.y"},
		{"x.y", []string{"param:x.y", "alloc_intent:x.y"}, "alloc_intent:x.y"},
		{"local:x", []string{"local:x", "x"}, "x"},
		{"local:x", []string{"local:x", "view:local:x"}, "local:x"},
		{"derived:local:x.y", []string{"view:derived:local:x.y"}, "view:derived:local:x.y"},
		{" x", []string{" x", "view:x"}, "view:x"},
		{"local:", []string{"", "local:", "view:"}, ""},
		{".x", []string{"view:.x", "view:"}, "view:.x"},
		{"x", []string{"y"}, ""},
		{"x", nil, ""},
	} {
		values := map[string]plir.Value{}
		for _, key := range row.keys {
			values[key] = plir.Value{ID: key}
		}
		if got := valueIDForPath(row.path, values); got != row.want {
			t.Fatalf("path %q in %q: got %q, want %q", row.path, row.keys, got, row.want)
		}
	}
}

// Walking the candidate IDs in place finds the same source fact as building
// the list. A bare candidate counts only when it is a value ID, when it holds
// a colon, or when no values are known, so each fact is looked up with the
// values empty, holding the fact's own name, and holding another name.
func TestSourceFactIDForPathMatchesTheCandidateList(t *testing.T) {
	kinds := []plir.FactKind{
		plir.FactBorrowedImm, plir.FactBorrowedMut, plir.FactProvenanceKnown, plir.FactOwned,
		plir.FactNoEscape,
	}
	found := 0
	check := func(path string, factIDs map[plirFactKey]FactID, values map[string]plir.Value) {
		t.Helper()
		want := sourceFactIDForPathReferenceV1(path, factIDs, values)
		if got := sourceFactIDForPath(path, factIDs, values); got != want {
			t.Fatalf("path %q in %d facts and %d values: got %q, want %q",
				path, len(factIDs), len(values), got, want)
		}
		if want != "" {
			found++
		}
	}
	for _, path := range candidatePathsForTestV1() {
		keys := candidateKeysForTestV1(path)
		all := map[plirFactKey]FactID{}
		for _, key := range keys {
			for _, kind := range kinds {
				all[plirFactKey{kind: kind, valueID: key}] = FactID(fmt.Sprintf("%d of %s", kind, key))
			}
		}
		other := map[string]plir.Value{"local:other": {ID: "local:other"}}
		check(path, nil, nil)
		check(path, all, nil)
		check(path, all, other)
		for _, key := range keys {
			own := map[string]plir.Value{key: {ID: key}}
			// One kind alone, then each kind with the next one: of two
			// kinds for one name, the earlier kind wins.
			for position, kind := range kinds {
				one := map[plirFactKey]FactID{{kind: kind, valueID: key}: "the fact"}
				check(path, one, nil)
				check(path, one, own)
				check(path, one, other)
				if position+1 == len(kinds) {
					continue
				}
				two := map[plirFactKey]FactID{
					{kind: kind, valueID: key}:              "the earlier kind",
					{kind: kinds[position+1], valueID: key}: "the later kind",
				}
				check(path, two, nil)
				check(path, two, own)
				check(path, two, other)
			}
			// The first kind wins for one name, and an earlier name wins
			// over a later one: drop one name and look again.
			without := map[plirFactKey]FactID{}
			for factKey, id := range all {
				if factKey.valueID != key {
					without[factKey] = id
				}
			}
			check(path, without, nil)
			check(path, without, own)
			check(path, without, other)
		}
	}
	if found < 10000 {
		t.Fatalf("the sweep finds a source fact %d times", found)
	}

	fact := func(kind plir.FactKind, valueID string) plirFactKey {
		return plirFactKey{kind: kind, valueID: valueID}
	}
	values := func(keys ...string) map[string]plir.Value {
		out := map[string]plir.Value{}
		for _, key := range keys {
			out[key] = plir.Value{ID: key}
		}
		return out
	}
	for _, row := range []struct {
		path    string
		factIDs map[plirFactKey]FactID
		values  map[string]plir.Value
		want    FactID
	}{
		{"x", map[plirFactKey]FactID{fact(plir.FactOwned, "x"): "bare"}, nil, "bare"},
		{"x", map[plirFactKey]FactID{fact(plir.FactOwned, "x"): "bare"}, values("y"), ""},
		{"x", map[plirFactKey]FactID{fact(plir.FactOwned, "x"): "bare"}, values("x"), "bare"},
		{"x", map[plirFactKey]FactID{
			fact(plir.FactNoEscape, "view:x"):  "view",
			fact(plir.FactBorrowedImm, "x"):    "bare",
			fact(plir.FactBorrowedImm, "p:x"):  "noise",
			fact(plir.FactBorrowedMut, "x"):    "later kind",
			fact(plir.FactBorrowedImm, "x.y"):  "field",
			fact(plir.FactBorrowedImm, "x.yz"): "noise",
		}, values("y"), "view"},
		{"x.y", map[plirFactKey]FactID{
			fact(plir.FactOwned, "local:x.y"):  "path",
			fact(plir.FactNoEscape, "param:x"): "owner",
		}, values("y"), "owner"},
		{"x.y", map[plirFactKey]FactID{
			fact(plir.FactOwned, "x.y"):       "bare path",
			fact(plir.FactOwned, "local:x.y"): "path",
		}, values("y"), "path"},
		{"local:x", map[plirFactKey]FactID{
			fact(plir.FactOwned, "local:x"):       "path",
			fact(plir.FactOwned, "param:local:x"): "prefixed path",
		}, values("y"), "path"},
		{"local:x", map[plirFactKey]FactID{
			fact(plir.FactOwned, "x"):             "bare owner",
			fact(plir.FactOwned, "param:local:x"): "prefixed path",
		}, values("y"), "prefixed path"},
		{"x", map[plirFactKey]FactID{
			fact(plir.FactOwned, "param:x"):       "owned",
			fact(plir.FactBorrowedMut, "param:x"): "borrowed",
		}, nil, "borrowed"},
		{"local:", map[plirFactKey]FactID{fact(plir.FactOwned, "local:"): "empty"}, nil, ""},
		{"x", nil, nil, ""},
	} {
		if got := sourceFactIDForPath(row.path, row.factIDs, row.values); got != row.want {
			t.Fatalf("path %q in %v: got %q, want %q", row.path, row.factIDs, got, row.want)
		}
	}
}

func TestPathLookupsBuildNoCandidateIDs(t *testing.T) {
	values := map[string]plir.Value{"local:other": {ID: "local:other"}}
	factIDs := map[plirFactKey]FactID{{kind: plir.FactOwned, valueID: "local:other"}: "other"}
	for _, path := range []string{"x", "local:x.field", "derived:view:" + strings.Repeat("n", 70)} {
		allocations := testing.AllocsPerRun(100, func() {
			if valueIDForPath(path, values) != "" || sourceFactIDForPath(path, factIDs, values) != "" {
				t.Fatal("a lookup finds what the maps do not hold")
			}
		})
		if allocations != 0 {
			t.Fatalf("a miss for %q allocates %v times", path, allocations)
		}
	}
}

// Comparing the input in place answers like building the allocation's field
// prefixes.
func TestAllocationInputUsesMatchesTheBuiltPrefixes(t *testing.T) {
	names := []string{
		"", " ", "x", "x.y", "x.", ".x", "xy", "x ", " x", "x.y.z", "alloc_intent:x",
		"alloc_intent:x.y", "alloc_intent:x.", "alloc_intent:", "alloc_intent:xy", "view:x",
		"view:x.y", "view:x.", "view:", "view:xy", "local:x", "local:x.y", "param:x.len",
		"alloc_intent:alloc_intent:x", "view:alloc_intent:x.y", "alloc_intent:view:x.y",
		"view:view:x.y", "alloc_intent", "view", "x.len", "\tx.y\n", "alloc_intent: x",
	}
	uses := 0
	for _, input := range names {
		for _, allocName := range names {
			want := allocationInputUsesReferenceV1(input, allocName)
			if got := allocationInputUses(input, allocName); got != want {
				t.Fatalf("input %q of %q: got %v, want %v", input, allocName, got, want)
			}
			if want {
				uses++
			}
		}
	}
	if uses < 60 {
		t.Fatalf("the sweep uses an allocation %d times", uses)
	}
	for _, row := range []struct {
		input, allocName string
		want             bool
	}{
		{"x", "x", true}, {"alloc_intent:x", "x", true}, {"view:x", "x", false},
		{"x.len", "x", true}, {"alloc_intent:x.len", "x", true}, {"view:x.len", "x", true},
		{"local:x.len", "x", false}, {"xy", "x", false}, {"x", "x.y", false},
		{" x.y ", " x ", true}, {"", "x", false}, {"x", "", false},
		{"alloc_intent:xy", "x", false}, {"view:x.", "x", true},
		{"view:x.y", "view:x", true}, {"alloc_intent:view:x", "view:x", true},
	} {
		if got := allocationInputUses(row.input, row.allocName); got != row.want {
			t.Fatalf("input %q of %q: got %v, want %v", row.input, row.allocName, got, row.want)
		}
	}
	allocations := testing.AllocsPerRun(100, func() {
		if allocationInputUses("view:buffer.items", "buffer.item") ||
			!allocationInputUses("alloc_intent:buffer.items", "buffer") {
			t.Fatal("the check answers wrongly")
		}
	})
	if allocations != 0 {
		t.Fatalf("checking an input against an allocation allocates %v times", allocations)
	}
}
