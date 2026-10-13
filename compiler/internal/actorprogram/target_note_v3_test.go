package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestActorProgramTargetNoteV3JoinsSuccessorPayloads(t *testing.T) {
	for _, kinds := range [][]EntryKindV1{nil, {1, 2}} {
		r, b := dispatchFixtureForTestV3(t, kinds)
		plan, err := BuildDispatchPlanV3(r, b)
		if err != nil {
			t.Fatal(err)
		}
		join := TargetNoteJoinV3{CallShapeTableDigest: testDigestV1("shape"),
			CapabilityUnionDigest: testDigestV1("union"), CallShapeRowCount: 65535,
		}
		note, err := BuildActorProgramTargetNoteV3(r, plan, b, join)
		if err != nil {
			t.Fatal(err)
		}
		raw := note.Bytes()
		parsed, err := ParseActorProgramTargetNoteV3(raw)
		if err != nil || parsed != note {
			t.Fatalf("round trip: %v", err)
		}
		if len(raw) != 224 || note.RegistryDigest != r.Header.RegistryDigest ||
			note.PlanDigest != plan.PlanDigest || note.RegistryRowCount != uint32(len(kinds)) ||
			note.CallShapeTableDigest != join.CallShapeTableDigest ||
			note.CapabilityUnionDigest != join.CapabilityUnionDigest {
			t.Fatal("joined fields differ")
		}
		preimage := append([]byte("tetra.actor-program-target-note.linux-x64.v3\x00"), raw...)
		if sha256.Sum256(preimage) != note.Digest {
			t.Fatal("independent target-note digest mismatch")
		}
		if err := ValidateActorProgramTargetNoteV3(raw, r, plan, b, join); err != nil {
			t.Fatal(err)
		}
		for at := range raw {
			bad := append([]byte(nil), raw...)
			bad[at] ^= 1
			if ValidateActorProgramTargetNoteV3(bad, r, plan, b, join) == nil {
				t.Fatalf("accepted changed join byte %d", at)
			}
		}
		badPlan := plan.Clone()
		badPlan.PlanDigest[0] ^= 1
		if _, err := BuildActorProgramTargetNoteV3(r, badPlan, b, join); err == nil {
			t.Fatal("accepted stale plan digest")
		}
		for _, version := range []uint32{0, 1, 2, 4} {
			bad := note.Bytes()
			binary.LittleEndian.PutUint32(bad, version)
			if _, err := ParseActorProgramTargetNoteV3(bad); err == nil {
				t.Fatalf("accepted note version %d", version)
			}
		}
		raw[0] ^= 1
		if bytes.Equal(raw, note.Bytes()) {
			t.Fatal("note byte access aliases stored bytes")
		}
	}
}

func TestActorProgramTargetNoteV3RejectsSchemaAndBindingErrors(t *testing.T) {
	r, b := dispatchFixtureForTestV3(t, []EntryKindV1{1})
	plan, err := BuildDispatchPlanV3(r, b)
	if err != nil {
		t.Fatal(err)
	}
	join := TargetNoteJoinV3{CallShapeTableDigest: testDigestV1("shape"),
		CapabilityUnionDigest: testDigestV1("union"), CallShapeRowCount: 1,
	}
	note, err := BuildActorProgramTargetNoteV3(r, plan, b, join)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{4, 192}, {8, 2}, {12, 1}, {208, 0}, {208, 65536}, {212, 4097}, {216, 1}, {220, 1},
	} {
		bad := note.Bytes()
		binary.LittleEndian.PutUint32(bad[field.offset:], field.value)
		if _, err := ParseActorProgramTargetNoteV3(bad); err == nil {
			t.Fatalf("accepted invalid field %d", field.offset)
		}
	}
	for at := 16; at < 80; at++ {
		bad := note.Bytes()
		bad[at] ^= 1
		if _, err := ParseActorProgramTargetNoteV3(bad); err == nil {
			t.Fatalf("accepted stale global digest byte %d", at)
		}
	}
	for at := 80; at < 208; at += 32 {
		bad := note.Bytes()
		zeroBytesV1(bad[at : at+32])
		if _, err := ParseActorProgramTargetNoteV3(bad); err == nil {
			t.Fatalf("accepted zero joined digest %d", at)
		}
	}
	for _, count := range []uint32{0, 65536} {
		bad := join
		bad.CallShapeRowCount = count
		if _, err := BuildActorProgramTargetNoteV3(r, plan, b, bad); err == nil {
			t.Fatal("builder accepted invalid shape count")
		}
	}
	for _, size := range []int{0, 4, 192, 223, 225} {
		bad := make([]byte, size)
		copy(bad, note.Bytes())
		if _, err := ParseActorProgramTargetNoteV3(bad); err == nil {
			t.Fatalf("accepted note extent %d", size)
		}
	}
	// A new nonzero shape digest is valid payload data. It does not prove a
	// real shape table. The full join must still reject it against the old input.
	bad := note.Bytes()
	bad[80] ^= 1
	if _, err := ParseActorProgramTargetNoteV3(bad); err != nil {
		t.Fatal(err)
	}
	if ValidateActorProgramTargetNoteV3(bad, r, plan, b, join) == nil {
		t.Fatal("accepted substituted shape-table join")
	}
}
