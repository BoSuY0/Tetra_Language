package resources

import (
	"reflect"
	"strings"
	"testing"
)

func TestAppendPathComponentsSplitsAndNamesEveryRefusal(t *testing.T) {
	for _, test := range []struct {
		raw       string
		synthetic bool
		want      []string
		err       string
	}{
		{raw: "root", want: []string{"root"}},
		{raw: "root.field", want: []string{"root", "field"}},
		{raw: "root.$elem", want: []string{"root", "$elem"}},
		{raw: "root.$case3.payload2", want: []string{"root", "$case3.payload2"}},
		{raw: "root.$case007.payload1.$elem", want: []string{"root", "$case7.payload1", "$elem"}},
		{raw: "root.$case+3.payload02", want: []string{"root", "$case3.payload02"}},
		{raw: "root[index.with.dot].field", want: []string{"root[index.with.dot]", "field"}},
		{raw: "root[a[b.c].d].e]", want: []string{"root[a[b.c].d]", "e]"}},
		{raw: "root].a", want: []string{"root]", "a"}},
		{raw: "root.[_].field", want: []string{"root", "[_]", "field"}},
		{raw: "$elem", synthetic: true, want: []string{"$elem"}},
		{raw: "$elem.field", synthetic: true, want: []string{"$elem", "field"}},
		{raw: "$case1.payload0", synthetic: true, want: []string{"$case1.payload0"}},
		{
			raw:  "a.b.c.d.e.f.g.h.i.j.k.l",
			want: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"},
		},

		{raw: "", err: `ownership path is empty`},
		{raw: ".root", err: `ownership path ".root" contains an empty segment`},
		{raw: "root.", err: `ownership path "root." contains an empty segment`},
		{raw: "root..field", err: `ownership path "root..field" contains an empty segment`},
		{raw: "$elem", err: `ownership path root "$elem" must not be synthetic`},
		{
			raw:       "$tmp.field",
			synthetic: true,
			err:       `ownership path "$tmp.field" has malformed synthetic segment "$tmp"`,
		},
		{
			raw: "root.$case",
			err: `ownership path "root.$case" has malformed enum case segment "$case"`,
		},
		{
			raw: "root.$case-1.payload0",
			err: `ownership path "root.$case-1.payload0" has malformed enum case segment "$case-1"`,
		},
		{raw: "root.$case3", err: `ownership path "root.$case3" enum case segment lacks payload`},
		{
			raw: "root.$case3.field",
			err: `ownership path "root.$case3.field" has malformed enum payload segment "field"`,
		},
		{
			raw: "root.$case3.payload",
			err: `ownership path "root.$case3.payload" has malformed enum payload ` +
				`segment "payload"`,
		},
		{
			raw: "root.$elem0",
			err: `ownership path "root.$elem0" has malformed synthetic segment "$elem0"`,
		},
		{
			raw: "a.b.c.d.e.f.g.h.i.j.$unknown",
			err: `ownership path "a.b.c.d.e.f.g.h.i.j.$unknown" has malformed ` +
				`synthetic segment "$unknown"`,
		},
	} {
		got, err := appendPathComponents(nil, test.raw, test.synthetic)
		if test.err != "" {
			if got != nil || err == nil || err.Error() != test.err {
				t.Fatalf("%q = %q, %v; want %q", test.raw, got, err, test.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%q = %q, %v; want %q", test.raw, got, err, test.want)
		}

		// A caller's buffer gets the same components, after what it holds.
		var buffer [4]string
		buffer[0] = "kept"
		appended, err := appendPathComponents(buffer[:1], test.raw, test.synthetic)
		if err != nil || !reflect.DeepEqual(appended, append([]string{"kept"}, test.want...)) {
			t.Fatalf("%q after a kept component = %q, %v", test.raw, appended, err)
		}
	}
}

// Paths longer than the buffers the operations keep on their stack rule like
// short ones.
func TestTypedPathOperationsOnLongPaths(t *testing.T) {
	segments := strings.Split("a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r", ".")
	for length := 1; length < len(segments); length++ {
		ancestor := Path(strings.Join(segments[:length], "."))
		path := Path(strings.Join(segments[:length+1], "."))
		whole := Path(strings.Join(segments, "."))
		if !ancestor.IsAncestorOf(path) || !ancestor.IsAncestorOf(whole) ||
			path.IsAncestorOf(ancestor) || ancestor.IsAncestorOf(ancestor) ||
			!whole.IsDescendantOf(ancestor) || !ancestor.Aliases(whole) {
			t.Fatalf("ancestry of %q, %q and %q is wrong", ancestor, path, whole)
		}
		if parent, ok := path.Parent(); !ok || parent != ancestor {
			t.Fatalf("parent of %q = %q, %v; want %q", path, parent, ok, ancestor)
		}
		rest, ok := whole.RelativeTo(ancestor)
		if want := Path(strings.Join(segments[length:], ".")); !ok || rest != want {
			t.Fatalf("%q relative to %q = %q, %v; want %q", whole, ancestor, rest, ok, want)
		}
		sibling := Path(strings.Join(segments[:length], ".") + ".other")
		if sibling.IsAncestorOf(whole) || sibling.Aliases(whole) {
			t.Fatalf("%q is taken for an ancestor of %q", sibling, whole)
		}
		wildcard := Path(strings.Join(segments[:length], ".") + ".[_]")
		if length+1 < len(segments) && !wildcard.IsAncestorOf(whole) {
			t.Fatalf("%q is not taken for an ancestor of %q", wildcard, whole)
		}
	}
	// A malformed side is no ancestor and has none, wherever the fault is.
	for _, malformed := range []Path{"", "a..b", "a.b.c.d.e.f.g.h.i.j.$unknown", "a.$case1"} {
		if malformed.IsAncestorOf("a.b.c") || Path("a").IsAncestorOf(malformed) {
			t.Fatalf("malformed path %q takes part in ancestry", malformed)
		}
		if parent, ok := malformed.Parent(); ok || parent != "" {
			t.Fatalf("malformed path %q has parent %q", malformed, parent)
		}
		if rest, ok := malformed.RelativeTo("a"); ok || rest != "" {
			t.Fatalf("malformed path %q is relative to a root: %q", malformed, rest)
		}
	}
	if parent, ok := Path("a").Parent(); ok || parent != "" {
		t.Fatalf("a root has parent %q", parent)
	}
}

// The alias checks run for every pair of tracked paths, so they must not
// allocate for paths of ordinary depth.
func TestTypedPathAncestryDoesNotAllocate(t *testing.T) {
	ancestor := Path("root.field.$elem")
	path := Path("root.field.$elem.inner[index.with.dot].leaf")
	other := Path("root.other.$elem.inner.leaf")
	var results [3]bool
	allocations := testing.AllocsPerRun(100, func() {
		results[0] = ancestor.IsAncestorOf(path)
		results[1] = path.IsAncestorOf(ancestor)
		results[2] = other.Aliases(path)
	})
	if results != [3]bool{true, false, false} {
		t.Fatalf("ancestry results = %v", results)
	}
	if allocations != 0 {
		t.Fatalf("the ancestry checks allocate %v times a round, want none", allocations)
	}
}
