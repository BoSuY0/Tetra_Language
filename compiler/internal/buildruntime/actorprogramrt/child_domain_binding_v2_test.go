package actorprogramrt

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
)

func TestChildDomainBindingV2Constructor(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{
		actorprogram.EntryKindActorV1, actorprogram.EntryKindTaskV1,
	} {
		body, err := BuildChildDomainBindingV2(kind)
		if err != nil {
			t.Fatal(err)
		}
		again, err := BuildChildDomainBindingV2(kind)
		if err != nil || !bytes.Equal(body.Code, again.Code) ||
			childDomainFieldsV2(body) != childDomainFieldsV2(again) {
			t.Fatalf("child domain binding is not deterministic: %v", err)
		}
		if err := ValidateChildDomainBindingCodeV2(kind, again); err != nil {
			t.Fatal(err)
		}
		if body.OpenOffset != 0 || body.RollbackOffset <= body.OpenOffset ||
			body.CloseOffset <= body.RollbackOffset || body.RollbackOffset%16 != 0 ||
			body.CloseOffset%16 != 0 || int(body.CloseOffset) >= len(body.Code) {
			t.Fatalf("entries are not ordered and aligned: %v", childDomainFieldsV2(body))
		}
		sites := []struct {
			offset uint32
			opcode []byte
		}{
			{body.DomainOpenRel32, []byte{0xe8}}, {body.QueryRel32, []byte{0xe8}},
			{body.DomainCloseRel32, []byte{0xe9}}, {body.FatalRel32, []byte{0xfc, 0xe9}},
		}
		for _, site := range sites {
			at := int(site.offset)
			if at < len(site.opcode) || at+4 > len(body.Code) ||
				!bytes.Equal(body.Code[at-len(site.opcode):at], site.opcode) ||
				binary.LittleEndian.Uint32(body.Code[at:at+4]) != 0 {
				t.Fatalf("invalid unresolved constructor field: %#v", site)
			}
		}
		if body.DomainOpenRel32 >= body.QueryRel32 || body.QueryRel32 >= body.RollbackOffset ||
			body.DomainCloseRel32 <= body.CloseOffset ||
			body.FatalRel32 != uint32(len(body.Code)-4) {
			t.Fatal("external edges are not in the required open/query/close/fatal order")
		}
		for _, mutate := range []func(*ChildDomainBindingCodeV2){
			func(c *ChildDomainBindingCodeV2) { c.Code[len(c.Code)/2] ^= 1 },
			func(c *ChildDomainBindingCodeV2) { c.Code = c.Code[:len(c.Code)-1] },
			func(c *ChildDomainBindingCodeV2) { c.OpenOffset++ },
			func(c *ChildDomainBindingCodeV2) { c.RollbackOffset++ },
			func(c *ChildDomainBindingCodeV2) { c.CloseOffset++ },
			func(c *ChildDomainBindingCodeV2) { c.DomainOpenRel32++ },
			func(c *ChildDomainBindingCodeV2) { c.QueryRel32++ },
			func(c *ChildDomainBindingCodeV2) { c.DomainCloseRel32++ },
			func(c *ChildDomainBindingCodeV2) { c.FatalRel32++ },
		} {
			candidate, _ := BuildChildDomainBindingV2(kind)
			mutate(&candidate)
			if ValidateChildDomainBindingCodeV2(kind, candidate) == nil {
				t.Fatal("validator accepted a changed constructor output")
			}
		}
		body.Code[0] ^= 1
		if bytes.Equal(body.Code, again.Code) {
			t.Fatal("constructor results share mutable code storage")
		}
	}
	actor, _ := BuildChildDomainBindingV2(actorprogram.EntryKindActorV1)
	task, _ := BuildChildDomainBindingV2(actorprogram.EntryKindTaskV1)
	if bytes.Equal(actor.Code, task.Code) ||
		ValidateChildDomainBindingCodeV2(actorprogram.EntryKindTaskV1, actor) == nil {
		t.Fatal("Actor and Task variants are interchangeable")
	}
	for _, kind := range []actorprogram.EntryKindV1{0, 3} {
		if body, err := BuildChildDomainBindingV2(kind); err == nil || body.Code != nil {
			t.Fatalf("child domain binding accepted unknown kind %d", kind)
		}
		if ValidateChildDomainBindingCodeV2(kind, actor) == nil {
			t.Fatalf("validator accepted unknown kind %d", kind)
		}
	}
}

func childDomainFieldsV2(c ChildDomainBindingCodeV2) [7]uint32 {
	return [7]uint32{
		c.OpenOffset, c.RollbackOffset, c.CloseOffset, c.DomainOpenRel32,
		c.QueryRel32, c.DomainCloseRel32, c.FatalRel32,
	}
}
