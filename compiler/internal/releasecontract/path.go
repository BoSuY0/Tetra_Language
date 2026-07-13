package releasecontract

import (
	"strconv"
	"strings"
)

// EscapeReleasePathSegmentV1 applies the JSON Pointer escaping rules to one
// raw aggregate child name. Release paths omit a leading slash; an empty path
// denotes the root allocation leaf.
func EscapeReleasePathSegmentV1(segment string) string {
	escaped := strings.ReplaceAll(strings.TrimSpace(segment), "~", "~0")
	return strings.ReplaceAll(escaped, "/", "~1")
}

// AppendReleasePathSegmentV1 appends one escaped aggregate child segment.
func AppendReleasePathSegmentV1(base, segment string) string {
	return appendCanonicalReleasePathSegment(
		base,
		EscapeReleasePathSegmentV1(segment),
	)
}

// AppendReleasePathIndexV1 appends a repeated-element index as its own path
// segment. Callers traverse repeats in their declared release order.
func AppendReleasePathIndexV1(base string, index uint32) string {
	return appendCanonicalReleasePathSegment(
		base,
		strconv.FormatUint(uint64(index), 10),
	)
}

func appendCanonicalReleasePathSegment(base, segment string) string {
	if base == "" {
		return segment
	}
	return base + "/" + segment
}
