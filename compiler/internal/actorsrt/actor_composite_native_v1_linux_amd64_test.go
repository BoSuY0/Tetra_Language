//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// These differential tests run the unselected native composite Code and the
// Go models of TaskJoinWaiterV1 and ActorTaskOwnedRegionV1 on the same start
// image and require byte-for-byte equal records, equal (route, value) per
// step, and no mutation on any native refusal. The 1024-byte cell stride lets
// the harness check that the 128 bytes past each 896-byte record never move.

const acndArmEpochV1 = uint64(0x1234)

func acndSetJoinGenV1(image []byte, generation uint64) { acndPutV1(image, acndJoinV1, generation) }
func acndSetCompletionV1(image []byte, word uint64)    { acndPutV1(image, acndCompV1, word) }
func acndSetOwnedV1(image []byte, word uint64)         { acndPutV1(image, acndOwnedV1, word) }

func acndJoinInitCasesV1() []acndCaseV1 {
	var cases []acndCaseV1
	for _, generation := range []uint64{0, 1, 2, math.MaxUint64} {
		for dirty := -1; dirty < 15; dirty++ {
			image := acndImageV1()
			acndSetJoinGenV1(image, generation)
			if dirty >= 0 {
				acndPutV1(image, acndJoinV1+8+dirty*8, 0xdead_beef)
			}
			cases = append(cases, acndCaseV1{
				name:  fmt.Sprintf("init g%#x dirty%d", generation, dirty),
				image: image,
				steps: []acndStepV1{{entry: acndInitV1}},
			})
		}
	}
	return cases
}

func acndJoinArmCasesV1() []acndCaseV1 {
	gens := []uint64{0, 1, 2, math.MaxUint64 - 2, math.MaxUint64 - 1, math.MaxUint64}
	flagSet := []uint64{0, 1, 2, 3, 4, 1 << 63}
	deadlines := []uint64{0, 77}
	comps := []uint64{
		acndWordV1(0, 0, acndArmEpochV1),        // EMPTY IDLE @epoch (match)
		acndWordV1(2, 0, acndArmEpochV1),        // READY IDLE @epoch (result kept)
		acndWordV1(6, 0, acndArmEpochV1),        // DROP_CLAIMED IDLE @epoch
		acndWordV1(0, 1, acndArmEpochV1),        // ARMING: not IDLE
		acndWordV1(0, 0, acndArmEpochV1+1),      // epoch mismatch
		acndWordV1(0, 0, 1),                     // epoch 1 mismatch
		acndWordV1(7, 0, acndArmEpochV1),        // result 7: invalid decode
		acndWordV1(0, 0, acndArmEpochV1) | 0x40, // reserved bit set: invalid
		acndWordV1(0, 0, 0),                     // epoch 0: invalid
	}
	payloads := []int{-1, 0, 14}
	var cases []acndCaseV1
	for _, generation := range gens {
		for _, flags := range flagSet {
			for _, deadline := range deadlines {
				for comp, word := range comps {
					for _, dirty := range payloads {
						image := acndImageV1()
						acndSetJoinGenV1(image, generation)
						acndSetCompletionV1(image, word)
						if dirty >= 0 {
							acndPutV1(image, acndJoinV1+8+dirty*8, 0xfeed)
						}
						words := acndDescWordsV1(acndArmEpochV1)
						words[3] = deadline
						words[9] = flags
						acndPutDescV1(image, words)
						cases = append(cases, acndCaseV1{
							name: fmt.Sprintf("arm g%#x f%#x d%d c%d p%d",
								generation, flags, deadline, comp, dirty),
							image: image,
							steps: []acndStepV1{{entry: acndArmV1, desc: true}},
						})
					}
				}
			}
		}
	}
	return cases
}

func acndJoinLeaseCasesV1(entry int) []acndCaseV1 {
	var cases []acndCaseV1
	for _, generation := range []uint64{0, 1, 7} {
		for wait := uint64(0); wait < 8; wait++ {
			for result := uint64(0); result < 8; result++ {
				for _, reserved := range []uint64{0, 0x40, 0x80} {
					for _, epoch := range []uint64{0, 1, acndArmEpochV1} {
						for _, same := range []bool{true, false} {
							image := acndImageV1()
							acndSetJoinGenV1(image, generation)
							word := epoch<<8 | wait<<3 | result | reserved
							acndSetCompletionV1(image, word)
							expected := word
							if !same {
								expected = word ^ 0x100
							}
							cases = append(cases, acndCaseV1{
								name: fmt.Sprintf("%s g%d w%d r%d x%#x e%#x s%v",
									acndEntryNamesV1[entry], generation, wait, result,
									reserved, epoch, same),
								image: image,
								steps: []acndStepV1{{entry: entry, args: [7]uint64{0, 0, expected}}},
							})
						}
					}
				}
			}
		}
	}
	return cases
}

func acndJoinSequenceCasesV1() []acndCaseV1 {
	epoch := acndArmEpochV1
	armStep := acndStepV1{entry: acndArmV1, desc: true}
	fullImage := func(generation uint64, flags uint64, deadline uint64) []byte {
		image := acndImageV1()
		acndSetJoinGenV1(image, generation)
		acndSetCompletionV1(image, acndWordV1(0, 0, epoch))
		words := acndDescWordsV1(epoch)
		words[3] = deadline
		words[9] = flags
		acndPutDescV1(image, words)
		return image
	}
	claim := func(wait uint64) acndStepV1 {
		return acndStepV1{entry: acndClaimV1, args: [7]uint64{0, 0, acndWordV1(0, wait, epoch)}}
	}
	finish := acndStepV1{entry: acndFinishV1, args: [7]uint64{0, 0, acndWordV1(0, 7, epoch)}}
	var cases []acndCaseV1
	// Arm, claim the ARMING lease, finish from CLEARING.
	cases = append(cases, acndCaseV1{
		name:  "seq arm-claim-finish",
		image: fullImage(1, uint64(execkernel.KernelActorJoinArmRecoverableV1), 77),
		steps: []acndStepV1{armStep, claim(1), finish},
	})
	// The one terminal non-recoverable arm admitted at MAX-1.
	cases = append(cases, acndCaseV1{
		name:  "seq terminal max-1",
		image: fullImage(math.MaxUint64-1, uint64(execkernel.KernelActorJoinArmTerminalV1), 0),
		steps: []acndStepV1{armStep},
	})
	// Re-arm is refused until the lease is finished (payload no longer zero).
	cases = append(cases, acndCaseV1{
		name:  "seq double arm",
		image: fullImage(1, uint64(execkernel.KernelActorJoinArmRecoverableV1), 77),
		steps: []acndStepV1{armStep, armStep},
	})
	return cases
}

func TestActorCompositeNativeV1JoinWaiterMatchesGoModel(t *testing.T) {
	var cases []acndCaseV1
	cases = append(cases, acndJoinInitCasesV1()...)
	cases = append(cases, acndJoinArmCasesV1()...)
	cases = append(cases, acndJoinLeaseCasesV1(acndClaimV1)...)
	cases = append(cases, acndJoinLeaseCasesV1(acndFinishV1)...)
	cases = append(cases, acndJoinSequenceCasesV1()...)
	cases = append(cases, acndAddressCasesV1(acndJoinInitCasesV1()[14])...)
	_, counts := acndDiffV1(t, cases)
	t.Logf("join waiter: %d cases, %s", len(cases), counts)
}

func TestActorCompositeNativeV1JoinWaiterFlipsMatchGoModel(t *testing.T) {
	initBase := acndJoinInitCasesV1()[0]
	armBase := acndCaseV1{
		name:  "arm base",
		image: acndImageV1(),
		steps: []acndStepV1{{entry: acndArmV1, desc: true}},
	}
	acndSetJoinGenV1(armBase.image, 1)
	acndSetCompletionV1(armBase.image, acndWordV1(0, 0, acndArmEpochV1))
	acndPutDescV1(armBase.image, acndDescWordsV1(acndArmEpochV1))
	var cases []acndCaseV1
	cases = append(cases, acndFlipCasesV1(initBase)...)
	cases = append(cases, acndFlipCasesV1(armBase, acndRangeV1(acndDescV1, acndDescV1+80)...)...)
	_, counts := acndDiffV1(t, cases)
	t.Logf("join flips: %d cases, %s", len(cases), counts)
}

func TestActorCompositeNativeV1JoinWaiterExhaustionRejectsBeforeMutation(t *testing.T) {
	var cases []acndCaseV1
	for _, generation := range []uint64{0, math.MaxUint64 - 1, math.MaxUint64} {
		for _, flags := range []uint64{0, 1, 2, 3} {
			for _, deadline := range []uint64{0, 77} {
				image := acndImageV1()
				acndSetJoinGenV1(image, generation)
				acndSetCompletionV1(image, acndWordV1(0, 0, acndArmEpochV1))
				words := acndDescWordsV1(acndArmEpochV1)
				words[3] = deadline
				words[9] = flags
				acndPutDescV1(image, words)
				cases = append(cases, acndCaseV1{
					name:  fmt.Sprintf("exhaust g%#x f%#x d%d", generation, flags, deadline),
					image: image,
					steps: []acndStepV1{{entry: acndArmV1, desc: true}},
				})
			}
		}
	}
	got, counts := acndDiffV1(t, cases)
	// MAX-1 with the exact terminal non-recoverable non-deadline arm is the one
	// admitted case; every other exhaustion must refuse with the IDLE word and
	// the generation unchanged (acndDiffV1 already proved the cell is intact).
	done := 0
	for index, item := range cases {
		route := got[index].results[0][0]
		if route == acndDoneV1 {
			done++
			if acndGetV1(item.image, acndJoinV1) != math.MaxUint64-1 {
				t.Fatalf("%s: admitted a non MAX-1 generation", item.name)
			}
			continue
		}
		if route != acndRefusedV1 {
			t.Fatalf("%s: route %d, want refused", item.name, route)
		}
		if acndGetV1(got[index].image, acndCompV1) != acndWordV1(0, 0, acndArmEpochV1) {
			t.Fatalf("%s: refusal moved the completion word", item.name)
		}
	}
	if done != 1 {
		t.Fatalf("exhaustion admitted %d arms, want exactly the one MAX-1 terminal", done)
	}
	t.Logf("exhaustion: %d cases, %s", len(cases), counts)
}

func TestActorCompositeNativeV1CleanupLeaseIsExclusive(t *testing.T) {
	epoch := acndArmEpochV1
	arming := acndWordV1(0, 1, epoch)
	clearing := acndWordV1(0, 7, epoch)
	image := acndImageV1()
	acndSetJoinGenV1(image, 1)
	acndSetCompletionV1(image, arming)
	cases := []acndCaseV1{{
		name:  "lease exclusive",
		image: image,
		steps: []acndStepV1{
			{entry: acndClaimV1, args: [7]uint64{0, 0, arming}},   // wins CLEARING
			{entry: acndClaimV1, args: [7]uint64{0, 0, arming}},   // stale expected
			{entry: acndClaimV1, args: [7]uint64{0, 0, clearing}}, // CLEARING not claimable
		},
	}}
	got, counts := acndDiffV1(t, cases)
	results := got[0].results
	if results[0][0] != acndDoneV1 || results[1][0] != acndRefusedV1 ||
		results[2][0] != acndRefusedV1 {
		t.Fatalf("cleanup lease routes = %v, want one winner", results)
	}
	if results[0][1] != clearing {
		t.Fatalf("claim winner published %#x, want CLEARING %#x", results[0][1], clearing)
	}
	t.Logf("cleanup lease: %s", counts)
}

func acndOwnedReserveCasesV1() []acndCaseV1 {
	kinds := []uint64{0, 1, 2, 1 << 32}
	gens := []uint64{0, 1, math.MaxUint64}
	epochs := []uint64{0, 1, acndOwnedMaxV1 - 1, acndOwnedMaxV1}
	payloads := []int{-1, 8, 248}
	var cases []acndCaseV1
	for _, kind := range kinds {
		for _, generation := range gens {
			for _, epoch := range epochs {
				for state := uint64(0); state <= 0xff; state++ {
					if state > 16 && state != 0xff {
						continue
					}
					for _, dirty := range payloads {
						image := acndImageV1()
						acndSetOwnedV1(image, epoch<<8|state)
						if dirty >= 0 {
							acndPutV1(image, acndOwnedV1+dirty, 0xcafe)
						}
						cases = append(cases, acndCaseV1{
							name: fmt.Sprintf("reserve k%#x g%#x e%#x s%#x p%d",
								kind, generation, epoch, state, dirty),
							image: image,
							steps: []acndStepV1{{entry: acndReserveV1,
								args: [7]uint64{0, 0, kind, generation}}},
						})
					}
				}
			}
		}
	}
	return cases
}

func acndOwnedRollbackCasesV1() []acndCaseV1 {
	var cases []acndCaseV1
	for _, kind := range []uint64{0, 1, 2} {
		for state := uint64(0); state <= 17; state++ {
			for _, epoch := range []uint64{0, 1, acndOwnedMaxV1 - 1, acndOwnedMaxV1} {
				for _, dirty := range []bool{false, true} {
					image := acndImageV1()
					acndSetOwnedV1(image, epoch<<8|state)
					if dirty {
						acndPutV1(image, acndOwnedV1+8, 0x1234)
						acndPutV1(image, acndOwnedV1+248, 0x5678)
					}
					cases = append(cases, acndCaseV1{
						name:  fmt.Sprintf("rollback k%#x s%#x e%#x d%v", kind, state, epoch, dirty),
						image: image,
						steps: []acndStepV1{{entry: acndRollbackV1, args: [7]uint64{0, 0, kind}}},
					})
				}
			}
		}
	}
	return cases
}

func acndOwnedStateCasesV1() []acndCaseV1 {
	epochs := []uint64{0, 1, acndOwnedMaxV1 - 1, acndOwnedMaxV1, acndOwnedMaxV1 + 1}
	var cases []acndCaseV1
	for from := uint64(0); from <= 16; from++ {
		for to := uint64(0); to <= 16; to++ {
			for _, epoch := range epochs {
				for _, match := range []bool{true, false} {
					image := acndImageV1()
					control := epoch<<8 | from
					if !match {
						control ^= 0x100
					}
					acndSetOwnedV1(image, control)
					cases = append(cases, acndCaseV1{
						name:  fmt.Sprintf("state %d->%d e%#x m%v", from, to, epoch, match),
						image: image,
						steps: []acndStepV1{{entry: acndStateV1, args: [7]uint64{0, 0, from, to, epoch}}},
					})
				}
			}
		}
	}
	return cases
}

func acndOwnedSequenceCasesV1() []acndCaseV1 {
	state := func(from, to, epoch uint64) acndStepV1 {
		return acndStepV1{entry: acndStateV1, args: [7]uint64{0, 0, from, to, epoch}}
	}
	reserve := func(kind, generation uint64) acndStepV1 {
		return acndStepV1{entry: acndReserveV1, args: [7]uint64{0, 0, kind, generation}}
	}
	rollback := func(kind uint64) acndStepV1 {
		return acndStepV1{entry: acndRollbackV1, args: [7]uint64{0, 0, kind}}
	}
	empty := func(epoch uint64) []byte {
		image := acndImageV1()
		acndSetOwnedV1(image, epoch<<8)
		return image
	}
	var cases []acndCaseV1
	// Full Actor chain to DROPPING and the close handshake back to EMPTY.
	cases = append(cases, acndCaseV1{
		name:  "seq actor chain",
		image: empty(1),
		steps: []acndStepV1{reserve(0, 9), state(1, 2, 2), state(2, 3, 2), state(3, 4, 2),
			state(4, 5, 2), state(5, 11, 2), state(11, 13, 2), state(13, 14, 2), state(14, 0, 2)},
	})
	// Full Task chain through finalize to RESULT_OWNED and drop.
	cases = append(cases, acndCaseV1{
		name:  "seq task chain",
		image: empty(1),
		steps: []acndStepV1{reserve(1, 9), state(6, 7, 2), state(7, 8, 2), state(8, 9, 2),
			state(9, 10, 2), state(10, 11, 2), state(11, 13, 2), state(13, 14, 2), state(14, 0, 2)},
	})
	// Reserve, roll back to EMPTY at the same epoch, reserve again at the next.
	cases = append(cases, acndCaseV1{
		name:  "seq reserve-rollback-reserve",
		image: empty(1),
		steps: []acndStepV1{reserve(0, 9), rollback(0), reserve(1, 9)},
	})
	// Reserve at the max epoch retires the region.
	retire := empty(acndOwnedMaxV1)
	cases = append(cases, acndCaseV1{
		name: "seq retire at max", image: retire,
		steps: []acndStepV1{reserve(0, 9)},
	})
	return cases
}

func TestActorCompositeNativeV1OwnedRegionMatchesGoModel(t *testing.T) {
	var cases []acndCaseV1
	cases = append(cases, acndOwnedReserveCasesV1()...)
	cases = append(cases, acndOwnedRollbackCasesV1()...)
	cases = append(cases, acndOwnedStateCasesV1()...)
	cases = append(cases, acndOwnedSequenceCasesV1()...)
	_, counts := acndDiffV1(t, cases)
	t.Logf("owned region: %d cases, %s", len(cases), counts)
}

func TestActorCompositeNativeV1OwnedRegionFlipsMatchGoModel(t *testing.T) {
	reserveBase := acndCaseV1{
		name:  "reserve base",
		image: acndImageV1(),
		steps: []acndStepV1{{entry: acndReserveV1, args: [7]uint64{0, 0, 0, 9}}},
	}
	acndSetOwnedV1(reserveBase.image, 1<<8)
	rollbackBase := acndCaseV1{
		name:  "rollback base",
		image: acndImageV1(),
		steps: []acndStepV1{{entry: acndRollbackV1, args: [7]uint64{0, 0, 0}}},
	}
	acndSetOwnedV1(rollbackBase.image, 1<<8|1)
	acndPutV1(rollbackBase.image, acndOwnedV1+8, 7)
	stateBase := acndCaseV1{
		name:  "state base",
		image: acndImageV1(),
		steps: []acndStepV1{{entry: acndStateV1, args: [7]uint64{0, 0, 1, 2, 3}}},
	}
	acndSetOwnedV1(stateBase.image, 3<<8|1)
	var cases []acndCaseV1
	cases = append(cases, acndFlipCasesV1(reserveBase)...)
	cases = append(cases, acndFlipCasesV1(rollbackBase)...)
	cases = append(cases, acndFlipCasesV1(stateBase)...)
	cases = append(cases, acndAddressCasesV1(reserveBase)...)
	cases = append(cases, acndAddressCasesV1(stateBase)...)
	_, counts := acndDiffV1(t, cases)
	t.Logf("owned flips: %d cases, %s", len(cases), counts)
}

func TestActorCompositeNativeV1OwnedRegionCannotPublishDirtyEmpty(t *testing.T) {
	// Reserve writes the owner generation into the payload; rollback must scrub
	// bytes 8..255 before it republishes EMPTY, and OWNED_STATE must never
	// publish EMPTY itself (that is the only way a dirty EMPTY could appear).
	reserveRollback := acndCaseV1{
		name:  "reserve then rollback",
		image: acndImageV1(),
		steps: []acndStepV1{
			{entry: acndReserveV1, args: [7]uint64{0, 0, 0, 0xabc}},
			{entry: acndRollbackV1, args: [7]uint64{0, 0, 0}},
		},
	}
	acndSetOwnedV1(reserveRollback.image, 1<<8)
	stateToEmpty := acndCaseV1{
		name:  "state to empty refused",
		image: acndImageV1(),
		steps: []acndStepV1{
			{entry: acndStateV1, args: [7]uint64{0, 0, 14, 0, 2}},
			{entry: acndStateV1, args: [7]uint64{0, 0, 1, 0, 2}},
		},
	}
	acndSetOwnedV1(stateToEmpty.image, 2<<8|14)
	got, counts := acndDiffV1(t, []acndCaseV1{reserveRollback, stateToEmpty})
	image := got[0].image
	if image[acndOwnedV1]&0xff != 0 {
		t.Fatalf("rollback left control state %#x, want EMPTY", image[acndOwnedV1]&0xff)
	}
	for offset := acndOwnedV1 + 8; offset < acndOwnedV1+256; offset++ {
		if image[offset] != 0 {
			t.Fatalf("rollback left byte %d = %#x in the EMPTY payload", offset, image[offset])
		}
	}
	for step, result := range got[1].results {
		if result[0] != acndRefusedV1 {
			t.Fatalf("OWNED_STATE to EMPTY step %d route %d, want refused", step, result[0])
		}
	}
	if !bytes.Equal(stateToEmpty.image, got[1].image) {
		t.Fatal("refused OWNED_STATE to EMPTY changed the control word")
	}
	t.Logf("dirty empty: %s", counts)
}

// acndRangeV1 lists the integers in [from, to) for flip coverage of the tail.
func acndRangeV1(from, to int) []int {
	out := make([]int, 0, to-from)
	for offset := from; offset < to; offset++ {
		out = append(out, offset)
	}
	return out
}
