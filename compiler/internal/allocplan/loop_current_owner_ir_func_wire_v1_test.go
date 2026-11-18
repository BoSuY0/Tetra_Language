package allocplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/internal/strictjson"
)

func loopCurrentOwnerIRFuncWireForTestV1(t *testing.T, name string) []byte {
	t.Helper()
	wire, err := json.Marshal(ir.IRFunc{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

// fullLoopCurrentOwnerIRFuncWireCheckForTestV1 is the check with no memo.
func fullLoopCurrentOwnerIRFuncWireCheckForTestV1(wire []byte) (string, bool, bool) {
	var fn ir.IRFunc
	if err := strictjson.Decode(wire, &fn, strictjson.DefaultLimits()); err != nil {
		return "", false, false
	}
	canonical, err := json.Marshal(fn)
	return fn.Name, true, err == nil && bytes.Equal(canonical, wire)
}

func TestLoopCurrentOwnerIRFuncWireMemoAnswersLikeTheFullCheck(t *testing.T) {
	canonical := loopCurrentOwnerIRFuncWireForTestV1(t, "pkg.loop")
	for _, test := range []struct {
		name      string
		wire      []byte
		decoded   bool
		canonical bool
	}{
		{"canonical", canonical, true, true},
		{"leading-space", append([]byte(" "), canonical...), true, false},
		{"trailing-newline", append(bytes.Clone(canonical), '\n'), true, false},
		{"unknown-field", append([]byte(`{"unexpected":true,`), canonical[1:]...), false, false},
		{"duplicate-key", append([]byte(`{"Name":"ignored",`), canonical[1:]...), false, false},
		{"trailing-document", append(bytes.Clone(canonical), []byte(` {}`)...), false, false},
		{"cut-short", canonical[:len(canonical)-1], false, false},
		{"not-an-object", []byte(`[]`), false, false},
		{"empty", nil, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			wantName, wantDecoded, wantCanonical :=
				fullLoopCurrentOwnerIRFuncWireCheckForTestV1(test.wire)
			if wantDecoded != test.decoded || wantCanonical != test.canonical {
				t.Fatalf("the full check gives decoded %v, canonical %v; the fixture expects %v, %v",
					wantDecoded, wantCanonical, test.decoded, test.canonical)
			}
			memo := newLoopCurrentOwnerIRFuncWireMemoV1(1 << 20)
			sum := sha256.Sum256(test.wire)
			for request := 0; request < 3; request++ {
				name, decoded, canonical := memo.check(sum, test.wire)
				if name != wantName || decoded != wantDecoded || canonical != wantCanonical {
					t.Fatalf("request %d: memo = %q, %v, %v; full check = %q, %v, %v",
						request, name, decoded, canonical, wantName, wantDecoded, wantCanonical)
				}
			}
			// Only an accepted wire is remembered.
			wantFull, wantKept := 3, 0
			if test.canonical {
				wantFull, wantKept = 1, 1
			}
			if memo.full != wantFull || len(memo.kept) != wantKept {
				t.Fatalf("the memo ran %d full checks and keeps %d wires, want %d and %d",
					memo.full, len(memo.kept), wantFull, wantKept)
			}
		})
	}
}

// A kept wire is a private copy. A caller that changes its own bytes in place
// afterwards gets the full check for the new bytes, and the old bytes still
// get the kept answer.
func TestLoopCurrentOwnerIRFuncWireMemoIgnoresLaterChangesToTheWire(t *testing.T) {
	memo := newLoopCurrentOwnerIRFuncWireMemoV1(1 << 20)
	wire := loopCurrentOwnerIRFuncWireForTestV1(t, "pkg.loop")
	original := bytes.Clone(wire)
	sum := sha256.Sum256(wire)
	if _, _, canonical := memo.check(sum, wire); !canonical {
		t.Fatal("the fixture wire is not canonical")
	}

	// Same key, different bytes: the stale sum must not vouch for them.
	wire[0] ^= 1
	if name, decoded, canonical := memo.check(sum, wire); name != "" || decoded || canonical {
		t.Fatalf("changed wire under the old sum = %q, %v, %v; want a rejection",
			name, decoded, canonical)
	}
	if name, decoded, canonical := memo.check(sha256.Sum256(wire), wire); name != "" ||
		decoded || canonical {
		t.Fatalf("changed wire = %q, %v, %v; want a rejection", name, decoded, canonical)
	}
	if memo.full != 3 {
		t.Fatalf("the memo ran %d full checks, want 3", memo.full)
	}

	if name, decoded, canonical := memo.check(sum, original); name != "pkg.loop" ||
		!decoded || !canonical {
		t.Fatalf("original wire = %q, %v, %v; want the kept answer", name, decoded, canonical)
	}
	if memo.full != 3 {
		t.Fatalf("the original wire took a full check after the caller changed its copy")
	}
}

func TestLoopCurrentOwnerIRFuncWireMemoBoundsItsBytes(t *testing.T) {
	wires := make([][]byte, 4)
	sums := make([][sha256.Size]byte, len(wires))
	for index := range wires {
		wires[index] = loopCurrentOwnerIRFuncWireForTestV1(t, fmt.Sprintf("pkg.loop%d", index))
		sums[index] = sha256.Sum256(wires[index])
		if len(wires[index]) != len(wires[0]) {
			t.Fatal("the fixture wires differ in length")
		}
	}
	// Room for two wires and not for three.
	limit := 2*len(wires[0]) + 1
	memo := newLoopCurrentOwnerIRFuncWireMemoV1(limit)
	for index, wire := range wires {
		name, decoded, canonical := memo.check(sums[index], wire)
		if name != fmt.Sprintf("pkg.loop%d", index) || !decoded || !canonical {
			t.Fatalf("wire %d = %q, %v, %v", index, name, decoded, canonical)
		}
		if memo.size > limit || len(memo.kept) > 2 || len(memo.kept) != len(memo.oldest) {
			t.Fatalf("after wire %d the memo keeps %d wires, %d keys and %d bytes; the limit is %d",
				index, len(memo.kept), len(memo.oldest), memo.size, limit)
		}
	}
	if memo.full != len(wires) || len(memo.kept) != 2 || memo.size != 2*len(wires[0]) {
		t.Fatalf("the memo ran %d full checks and keeps %d wires of %d bytes",
			memo.full, len(memo.kept), memo.size)
	}
	// The two newest are kept; the oldest left and is checked in full again.
	for _, index := range []int{3, 2, 0, 0} {
		name, decoded, canonical := memo.check(sums[index], wires[index])
		if name != fmt.Sprintf("pkg.loop%d", index) || !decoded || !canonical {
			t.Fatalf("wire %d = %q, %v, %v", index, name, decoded, canonical)
		}
	}
	if memo.full != len(wires)+1 {
		t.Fatalf("the memo ran %d full checks, want %d", memo.full, len(wires)+1)
	}

	// A wire longer than the whole bound is never kept and is still answered.
	small := newLoopCurrentOwnerIRFuncWireMemoV1(len(wires[0]) - 1)
	for request := 0; request < 2; request++ {
		if name, _, canonical := small.check(sums[0], wires[0]); name != "pkg.loop0" || !canonical {
			t.Fatalf("request %d: an oversized wire = %q, %v", request, name, canonical)
		}
	}
	if small.full != 2 || len(small.kept) != 0 || small.size != 0 {
		t.Fatalf("the small memo ran %d full checks and keeps %d wires", small.full, len(small.kept))
	}
}

// The row finalizer rules on a kept wire exactly as on a new one: the name,
// the digest and the bytes are all still compared.
func TestLoopCurrentOwnerPhysicalV1RulesOnAKeptWire(t *testing.T) {
	plan, _ := loopCurrentOwnerUntrustedPhysicalRowForTestV1(t)
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	for request := 0; request < 2; request++ {
		got, err := FinalizeLoopCurrentOwnerPhysicalV1(row)
		if err != nil || !reflect.DeepEqual(got, row) {
			t.Fatalf("request %d: a finalized row changed: %v", request, err)
		}
	}
	if _, kept := loopCurrentOwnerIRFuncWiresV1.find(
		sha256.Sum256(row.PreOptIRFuncWire), row.PreOptIRFuncWire,
	); !kept {
		t.Fatal("the process memo does not keep the accepted wire")
	}
	for _, test := range []struct {
		name   string
		change func(*LoopCurrentOwnerPhysicalV1)
		want   string
	}{
		{"other-function", func(row *LoopCurrentOwnerPhysicalV1) {
			row.Function += ".other"
		}, "invalid function wire"},
		{"other-digest", func(row *LoopCurrentOwnerPhysicalV1) {
			row.PreOptIRFuncDigest = LoopCurrentOwnerIRFuncWireDigestV1([]byte(`{}`))
		}, "function digest changed"},
		{"spaced-wire", func(row *LoopCurrentOwnerPhysicalV1) {
			row.PreOptIRFuncWire = append([]byte(" "), row.PreOptIRFuncWire...)
		}, "noncanonical function wire"},
		{"changed-wire", func(row *LoopCurrentOwnerPhysicalV1) {
			row.PreOptIRFuncWire[0] ^= 1
		}, "incomplete row"},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := CloneLoopCurrentOwnerPhysicalV1(row)
			test.change(&changed)
			for request := 0; request < 2; request++ {
				_, err := FinalizeLoopCurrentOwnerPhysicalV1(changed)
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("request %d: error = %v, want %q", request, err, test.want)
				}
			}
		})
	}
	if err := VerifyLoopCurrentOwnerPhysicalRowsV1(plan); err != nil {
		t.Fatalf("the unchanged plan after the rejections: %v", err)
	}
}

// Builds run side by side in one process over the same memo. Run with -race.
func TestLoopCurrentOwnerIRFuncWireMemoConcurrentChecks(t *testing.T) {
	const (
		distinct = 12
		workers  = 16
	)
	wires := make([][]byte, distinct)
	sums := make([][sha256.Size]byte, distinct)
	for index := range wires {
		wires[index] = loopCurrentOwnerIRFuncWireForTestV1(t, fmt.Sprintf("pkg.loop%d", index))
		sums[index] = sha256.Sum256(wires[index])
	}
	// Room for about five wires, so workers also push each other's wires out.
	memo := newLoopCurrentOwnerIRFuncWireMemoV1(5*len(wires[0]) + 1)
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for step := 0; step < 400; step++ {
				index := (step*7 + worker) % distinct
				// Each build owns its bytes, as a cloned row does.
				wire := bytes.Clone(wires[index])
				name, decoded, canonical := memo.check(sums[index], wire)
				if name != fmt.Sprintf("pkg.loop%d", index) || !decoded || !canonical {
					failures <- fmt.Sprintf("worker %d, wire %d = %q, %v, %v",
						worker, index, name, decoded, canonical)
					return
				}
			}
		}(worker)
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	if memo.size > memo.limit || len(memo.kept) != len(memo.oldest) {
		t.Fatalf("the memo keeps %d wires, %d keys and %d bytes; the limit is %d",
			len(memo.kept), len(memo.oldest), memo.size, memo.limit)
	}
}
