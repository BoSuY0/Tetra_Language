package linkcore

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

// This reproduces the verifier's caller-owned backing-array replacement.
// It constructs only private consumption state, never production authority.
func TestP68PermitV2RejectsEqualBytesLeafPointerReplacement(t *testing.T) {
	for _, test := range []struct {
		name   string
		count  int
		mutate func([]*tobj.Object)
	}{
		{"replacement", 1, func(leaves []*tobj.Object) {
			replacement := *leaves[0]
			leaves[0] = &replacement
		}},
		{"reordered equal-byte leaves", 2, func(leaves []*tobj.Object) {
			leaves[0], leaves[1] = leaves[1], leaves[0]
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := p68PermitStateInputForTestV2(t)
			first, second := *input.query, *input.query
			input.leaves = []*tobj.Object{&first, &second}
			input.leaves = input.leaves[:test.count]
			digest, err := p68PermitInputDigestV2(input)
			if err != nil {
				t.Fatal(err)
			}
			permit := &p68PermitV2{
				state: p68PermitReadyV2, input: retainP68PermitInputV2(input), digest: digest,
			}
			test.mutate(input.leaves)
			current, err := p68PermitInputDigestV2(input)
			if err != nil || current != digest {
				t.Fatalf("reproducer changed wire bytes: digest=%x error=%v", current, err)
			}
			if err := permit.consumeV2(input); err == nil ||
				!strings.Contains(err.Error(), "image or object identity changed") {
				t.Fatalf("equal-byte replacement leaf pointer was accepted: error=%v", err)
			}
			if permit.input.image != nil || permit.input.leaves != nil || permit.digest != ([32]byte{}) {
				t.Fatal("failed consumption retained image or leaf references")
			}
			if err := permit.consumeV2(input); err == nil {
				t.Fatal("failed identity check did not burn the permit")
			}
		})
	}
}

func TestP68PermitV2AcceptsUnchangedLeafIdentities(t *testing.T) {
	for _, test := range []struct {
		name string
		copy bool
	}{
		{"original pointer list", false},
		{"independent pointer list", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := p68PermitStateInputForTestV2(t)
			first, second := *input.query, *input.query
			input.leaves = []*tobj.Object{&first, &second}
			digest, err := p68PermitInputDigestV2(input)
			if err != nil {
				t.Fatal(err)
			}
			permit := &p68PermitV2{
				state: p68PermitReadyV2, input: retainP68PermitInputV2(input), digest: digest,
			}
			if test.copy {
				input.leaves = append([]*tobj.Object(nil), input.leaves...)
			}
			if err := permit.consumeV2(input); err != nil {
				t.Fatal(err)
			}
			if permit.input.leaves != nil {
				t.Fatal("consumed permit retained leaf references")
			}
		})
	}
}
