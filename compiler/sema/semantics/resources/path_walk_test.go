package resources

import (
	"math/rand"
	"strings"
	"testing"
)

// listedPathForTest is a path with the components appendPathComponents lists
// for it when it allows a synthetic root.
type listedPathForTest struct {
	path       Path
	components []string
	wellFormed bool
}

func listPathForTest(raw string) listedPathForTest {
	components, err := appendPathComponents(nil, raw, true)
	return listedPathForTest{path: Path(raw), components: components, wellFormed: err == nil}
}

// isAncestorByListsForTest is the rule IsAncestorOf has to follow, stated over
// whole component lists: both paths are well formed, the second is longer, and
// every component of the first equals the one under it or one of the two is
// the "[_]" wildcard.
func isAncestorByListsForTest(ancestor listedPathForTest, path listedPathForTest) bool {
	if !ancestor.wellFormed || !path.wellFormed ||
		len(ancestor.components) >= len(path.components) {
		return false
	}
	for index, component := range ancestor.components {
		under := path.components[index]
		if component != under && component != "[_]" && under != "[_]" {
			return false
		}
	}
	return true
}

func requireAncestryLikeListsForTest(
	t *testing.T, left, right listedPathForTest,
) bool {
	want := isAncestorByListsForTest(left, right)
	// The full relation and the walk must agree; the early check cannot reject a match.
	if got := left.path.walksAsAncestorOf(right.path); got != want {
		t.Helper()
		t.Fatalf("%q.walksAsAncestorOf(%q) = %v, the component lists %q and %q give %v",
			left.path, right.path, got, left.components, right.components, want)
	}
	if got := left.path.IsAncestorOf(right.path); got != want {
		t.Helper()
		t.Fatalf("%q.IsAncestorOf(%q) = %v, the component lists %q and %q give %v",
			left.path, right.path, got, left.components, right.components, want)
	}
	if got := right.path.IsDescendantOf(left.path); got != want {
		t.Helper()
		t.Fatalf("%q.IsDescendantOf(%q) = %v, want %v", right.path, left.path, got, want)
	}
	aliases := left.path == right.path || want || isAncestorByListsForTest(right, left)
	if got := left.path.Aliases(right.path); got != aliases {
		t.Helper()
		t.Fatalf("%q.Aliases(%q) = %v, want %v", left.path, right.path, got, aliases)
	}
	return want
}

// pathSegmentsForTest are joined with dots into paths. Together they reach
// every kind of component, every refusal, dots inside brackets, a bracket that
// is closed without being opened, and enum cases that differ only in how the
// ordinal or the payload is written.
var pathSegmentsForTest = []string{
	"a", "b", "[_]", "$elem", "$case1", "$case01", "$case2", "payload0", "payload1",
	"", "x[a", "b]", "]", "$tmp", "ab", "[x]",
}

func TestIsAncestorOfAnswersLikeTheComponentLists(t *testing.T) {
	var paths []listedPathForTest
	var grow func(prefix string, left int)
	grow = func(prefix string, left int) {
		for _, segment := range pathSegmentsForTest {
			raw := segment
			if left < 3 {
				raw = prefix + "." + segment
			}
			paths = append(paths, listPathForTest(raw))
			if left > 1 {
				grow(raw, left-1)
			}
		}
	}
	grow("", 3)
	for _, raw := range []string{
		"root.$case007.payload1.$elem", "root.$case7.payload1", "root.$case+7.payload1.x",
		"root.$case7.payload01.x", "root.$case7.payload1.x", "root.[_].x", "root",
		"$case-0.payload0.x", "$case0.payload0", "$case0.payload-0.x",
		"$case99999999999999999999.payload0", "$case1.payload99999999999999999999.x",
		"a[b.c].d", "a[b.c]", "a[b", "a[b.c].d]", "a[[b].c].d", "a[[b].c]",
		"$elem.$elem", "$elem.$elem.$elem", "[_].[_].[_].[_]",
		"$elem0", "a.$elem0", "a.$elem0.b", "a.$elemental.b", "a.$case.payload0.b",
		"a[b.c].d.e", "a[b.c].d.e.f", "a[b", "a[b.c", "a[b.c.d", "a[x].d", "a[x].d.e",
		"[_]x.a", "[_]x.a.b", "[a.b].c", "[a.b].c.d", "[a.b]", "ab.a.b", "abc", "abc.a",
		"a.b.a.b.a.b.a.b.a.b.a.b", "a.b.a.b.a.b.a.b.a.b.a.b.$elem",
		"a.b.a.b.a.b.a.b.a.b.a.b.$tmp", "a.b.a.b.a.b.a.b.a.[_].a.b.x",
		"a.b.a.b.a.b.a.b.a.b.a.b..x",
	} {
		paths = append(paths, listPathForTest(raw))
	}

	wellFormed, ancestries, wildcards := 0, 0, 0
	for _, left := range paths {
		if left.wellFormed {
			wellFormed++
		}
		for _, right := range paths {
			if !requireAncestryLikeListsForTest(t, left, right) {
				continue
			}
			ancestries++
			if strings.Contains(string(left.path)+string(right.path), "[_]") {
				wildcards++
			}
		}
	}
	// Enough of each kind to mean something: paths of both kinds, and pairs
	// that are ancestries with and without a wildcard.
	if wellFormed < 300 || len(paths)-wellFormed < 1500 {
		t.Fatalf("%d of %d paths are well formed", wellFormed, len(paths))
	}
	if ancestries < 2000 || wildcards < 500 || ancestries-wildcards < 300 {
		t.Fatalf("%d pairs are ancestries, %d of them with a wildcard", ancestries, wildcards)
	}
}

// Long paths made of the same segments, each tried against a path cut from it,
// grown from it, and changed in one segment.
func TestIsAncestorOfOnLongRelatedPaths(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	// Mostly segments that keep a path well formed, so that long paths are.
	plain := []string{"a", "b", "[_]", "$elem", "$case1.payload0", "$case01.payload0",
		"$case2.payload0", "$case1.payload1", "x[a.b]", "]"}
	pick := func() string {
		if random.Intn(40) == 0 {
			return pathSegmentsForTest[random.Intn(len(pathSegmentsForTest))]
		}
		return plain[random.Intn(len(plain))]
	}
	ancestries := 0
	for round := 0; round < 20000; round++ {
		segments := make([]string, 1+random.Intn(14))
		for index := range segments {
			segments[index] = pick()
		}
		related := append([]string(nil), segments...)
		switch random.Intn(4) {
		case 0:
			related = related[:1+random.Intn(len(related))]
		case 1:
			related = append(related, pick())
		case 2:
			related[random.Intn(len(related))] = pick()
			related = append(related, pick(), pick())
		}
		left := listPathForTest(strings.Join(segments, "."))
		right := listPathForTest(strings.Join(related, "."))
		if requireAncestryLikeListsForTest(t, left, right) {
			ancestries++
		}
		if requireAncestryLikeListsForTest(t, right, left) {
			ancestries++
		}
	}
	if ancestries < 4000 {
		t.Fatalf("only %d of the related pairs are ancestries", ancestries)
	}
}

// An enum case component is compared where it stands in the path and is never
// built as a string of its own.
func TestIsAncestorOfDoesNotAllocateForEnumCases(t *testing.T) {
	ancestor := Path("root.$case3.payload2")
	path := Path("root.$case003.payload2.$elem.a.b.c.d.e.f.g.h.leaf")
	other := Path("root.$case4.payload2.$elem.leaf")
	var results [3]bool
	allocations := testing.AllocsPerRun(100, func() {
		results[0] = ancestor.IsAncestorOf(path)
		results[1] = ancestor.IsAncestorOf(other)
		results[2] = path.Aliases(ancestor)
	})
	if results != [3]bool{true, false, true} {
		t.Fatalf("ancestry results = %v", results)
	}
	if allocations != 0 {
		t.Fatalf("the ancestry checks allocate %v times a round, want none", allocations)
	}
}

// A path under another root is refused from its first bytes, before a
// component of either path is read.
func TestAncestryIsRuledOutFromTheFirstBytes(t *testing.T) {
	for _, test := range []struct {
		prefix string
		path   string
		want   bool
	}{
		{prefix: "a", path: "a.b", want: true},
		{prefix: "a.b", path: "a.b.c", want: true},
		{prefix: "a.b", path: "a.c", want: true},
		{prefix: "name", path: "name.field.$elem", want: true},
		{prefix: "a[b.c].d", path: "a[b.c].d.e", want: true},
		{prefix: "a[b.c]", path: "a[b.c].d", want: true},
		{prefix: "[_]", path: "a.b", want: true},
		{prefix: "[x]", path: "a.b", want: true},
		{prefix: "a", path: "[_].b", want: true},
		{prefix: "$case1.payload0", path: "$case01.payload0.a", want: true},
		{prefix: "$elem", path: "$tmp", want: true},

		{prefix: "a", path: "a"},
		{prefix: "a.b", path: "a"},
		{prefix: "a", path: "b.c"},
		{prefix: "a", path: "ab.c"},
		{prefix: "ab", path: "a.b"},
		{prefix: "ab", path: "ac.d"},
		{prefix: "ab.c", path: "ac.c.d"},
		{prefix: "a.b", path: "b.a.b"},
		{prefix: "a", path: "a[x].b"},
		{prefix: "a[b.c].d", path: "a[b"},
		{prefix: "a[b.c].d", path: "a[bxc].d.e"},
		{prefix: "name", path: "names.field"},
		{prefix: "$elem", path: "a.b"},
		{prefix: "a", path: "$elem.b"},
		{prefix: "", path: "a"},
		{prefix: "a", path: ""},
		{prefix: "", path: ""},
		{prefix: "", path: "[_]"},
		{prefix: "[_]", path: ""},
	} {
		if got := mayBeAncestorByFirstBytes(test.prefix, test.path); got != test.want {
			t.Fatalf("mayBeAncestorByFirstBytes(%q, %q) = %v, want %v",
				test.prefix, test.path, got, test.want)
		}
	}
}
