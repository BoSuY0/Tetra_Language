package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// Lowering keys a release by the local that owns the allocation, so a drop
// written through an aggregate field must report that local rather than the
// field path. Reporting the field would leave the release unplanned.
func TestAggregateFieldDropReportsCanonicalOwner(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Pair:
    first: []u8
    second: []u8

func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair: Pair = Pair(first: first, second: second)
    drop(pair.first)
    drop(pair.second)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check aggregate field drop: %v", err)
	}
	var owners []string
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			if drop, ok := stmt.(*frontend.DropStmt); ok {
				owners = append(owners, drop.OwnerPath)
			}
		}
	}
	want := []string{"first", "second"}
	if len(owners) != len(want) {
		t.Fatalf("drop owners = %v, want %v", owners, want)
	}
	for index, owner := range owners {
		if owner != want[index] {
			t.Fatalf("drop owner %d = %q, want %q", index, owner, want[index])
		}
	}
}

// A slice that was never moved into an aggregate keeps its own name, so the
// resolution must not rewrite an owner that has no alias.
func TestOwnedSliceDropWithoutAliasKeepsItsOwnName(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(19)
    drop(bytes)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check plain owned slice drop: %v", err)
	}
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			drop, ok := stmt.(*frontend.DropStmt)
			if !ok {
				continue
			}
			if drop.OwnerPath != "bytes" {
				t.Fatalf("drop owner = %q, want \"bytes\"", drop.OwnerPath)
			}
		}
	}
}
