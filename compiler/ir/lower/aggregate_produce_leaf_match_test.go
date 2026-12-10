package lower

import (
	"testing"

	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/plir"
)

func TestCanonicalProduceLeafBindingsDisambiguatesNestedSuffixes(t *testing.T) {
	source := "test.t4:10:5"
	paths := []string{
		"shadow_cache.words",
		"shadow_cache.pixels",
		"headless_surface.shadow_cache.words",
		"headless_surface.shadow_cache.pixels",
	}
	f := &canonicalReleaseFunction{
		bindings: map[string]canonicalReleaseBinding{
			"b1": {
				localName:    "app.shadow_cache.words",
				storage:      canonicalReleaseStorageAllocation,
				tokenValueID: "t1",
			},
			"b2": {
				localName:    "app.shadow_cache.pixels",
				storage:      canonicalReleaseStorageAllocation,
				tokenValueID: "t2",
			},
			"b3": {
				localName:    "app.headless_surface.shadow_cache.words",
				storage:      canonicalReleaseStorageAllocation,
				tokenValueID: "t3",
			},
			"b4": {
				localName:    "app.headless_surface.shadow_cache.pixels",
				storage:      canonicalReleaseStorageAllocation,
				tokenValueID: "t4",
			},
		},
		expected: map[string]allocplan.ReleasePlanV1{
			"p1": {ID: "p1", Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "b1"},
			"p2": {ID: "p2", Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "b2"},
			"p3": {ID: "p3", Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "b3"},
			"p4": {ID: "p4", Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "b4"},
		},
	}

	for round := 0; round < 32; round++ {
		got := canonicalProduceLeafBindingsV1(f, source, paths)
		if got["shadow_cache.words"].tokenValueID != "t1" {
			t.Fatalf("shadow_cache.words got %q, want t1", got["shadow_cache.words"].tokenValueID)
		}
		if got["shadow_cache.pixels"].tokenValueID != "t2" {
			t.Fatalf("shadow_cache.pixels got %q, want t2", got["shadow_cache.pixels"].tokenValueID)
		}
		if got["headless_surface.shadow_cache.words"].tokenValueID != "t3" {
			t.Fatalf(
				"headless_surface.shadow_cache.words got %q, want t3",
				got["headless_surface.shadow_cache.words"].tokenValueID,
			)
		}
		if got["headless_surface.shadow_cache.pixels"].tokenValueID != "t4" {
			t.Fatalf(
				"headless_surface.shadow_cache.pixels got %q, want t4",
				got["headless_surface.shadow_cache.pixels"].tokenValueID,
			)
		}
	}
}
