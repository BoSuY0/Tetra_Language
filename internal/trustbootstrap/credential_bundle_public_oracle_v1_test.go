package trustbootstrap

import "testing"

func TestPublicBundleDigestMatchesFrozenVector(t *testing.T) {
	fixture, err := LoadPublicFixture(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	digest, err := RecomputePublicBundleDigest(fixture.Projection)
	if err != nil {
		t.Fatal(err)
	}
	if digest != fixture.Projection.PublicBundleDigest {
		t.Fatalf("digest = %s, want %s", digest, fixture.Projection.PublicBundleDigest)
	}
}

func TestPublicBundleLayoutRejectsGapOverlapAndTrailingBytes(t *testing.T) {
	fixture, err := LoadPublicFixture(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(PublicProjection) PublicProjection{
		"gap": func(value PublicProjection) PublicProjection {
			value.SeedOffset += 8
			value.SourceTotalBytes += 8
			return value
		},
		"overlap": func(value PublicProjection) PublicProjection {
			value.SeedOffset--
			return value
		},
		"trailing": func(value PublicProjection) PublicProjection {
			value.SourceTotalBytes++
			return value
		},
		"zero-span": func(value PublicProjection) PublicProjection {
			value.SeedBytes = 31
			return value
		},
	} {
		t.Run(name, func(t *testing.T) {
			value := mutate(fixture.Projection)
			if _, err := RecomputePublicBundleDigest(value); err == nil {
				t.Fatal("invalid public bundle layout was accepted")
			}
		})
	}
}
