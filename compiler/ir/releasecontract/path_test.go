package releasecontract

import "testing"

func TestCanonicalReleasePathGrammarIsSegmentSafe(t *testing.T) {
	direct := AppendReleasePathSegmentV1("", "a/b")
	nested := AppendReleasePathSegmentV1(
		AppendReleasePathSegmentV1("", "a"),
		"b",
	)
	tilde := AppendReleasePathSegmentV1("", "til~de")
	repeated := AppendReleasePathIndexV1(
		AppendReleasePathSegmentV1("", "element"),
		3,
	)
	if direct != "a~1b" {
		t.Fatalf("direct slash segment = %q, want a~1b", direct)
	}
	if nested != "a/b" {
		t.Fatalf("nested segments = %q, want a/b", nested)
	}
	if direct == nested {
		t.Fatalf("direct and nested paths collided at %q", direct)
	}
	if tilde != "til~0de" {
		t.Fatalf("tilde segment = %q, want til~0de", tilde)
	}
	if repeated != "element/3" {
		t.Fatalf("repeat path = %q, want element/3", repeated)
	}
}
