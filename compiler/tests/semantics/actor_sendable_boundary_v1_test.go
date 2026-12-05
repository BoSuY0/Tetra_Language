package compiler_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

var actorSendableBoundarySourcePathV1 = regexp.MustCompile(
	`E_ACTOR_SENDABLE_V1 at (\$[^:\s]*): `,
)

var actorSendableBoundaryCanonicalPathV1 = regexp.MustCompile(
	`^\$(\.[A-Za-z_$][A-Za-z0-9_$]*|\[[0-9]+\])*$`,
)

const actorSendableBoundaryMainV1 = `
func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Worker.run")
    return 0
`

func actorSendableBoundaryCheckV1(source string) error {
	program, err := compiler.Parse([]byte(source))
	if err != nil {
		return err
	}
	_, err = compiler.Check(program)
	return err
}

func actorSendableBoundaryProgramV1(decls, stateType, initializer string) string {
	return decls + "\nactor Worker:\n    var state: " + stateType + " = " + initializer +
		"\n    func run() -> Int:\n        return 0\n" + actorSendableBoundaryMainV1
}

func requireActorSendableBoundaryAcceptV1(t *testing.T, source string) {
	t.Helper()
	if err := actorSendableBoundaryCheckV1(source); err != nil {
		t.Fatalf("at-cap Actor state rejected: %v", err)
	}
}

// requireActorSendableBoundarySourceV1 proves that the checker reports
// exactly one canonical E_ACTOR_SENDABLE_V1 path and that it is wantPath.
func requireActorSendableBoundarySourceV1(
	t *testing.T,
	source, wantPath, wantReason string,
) {
	t.Helper()
	err := actorSendableBoundaryCheckV1(source)
	if err == nil {
		t.Fatalf("want E_ACTOR_SENDABLE_V1 at %s, got success", wantPath)
	}
	matches := actorSendableBoundarySourcePathV1.FindAllStringSubmatch(err.Error(), -1)
	if len(matches) != 1 {
		t.Fatalf("diagnostic names %d Sendable paths, want one: %v", len(matches), err)
	}
	if got := matches[0][1]; got != wantPath ||
		!actorSendableBoundaryCanonicalPathV1.MatchString(got) {
		t.Fatalf("diagnostic path = %q, want canonical %q: %v", got, wantPath, err)
	}
	if want := "E_ACTOR_SENDABLE_V1 at " + wantPath + ": " + wantReason; !strings.Contains(
		err.Error(),
		want,
	) {
		t.Fatalf("diagnostic = %v, want %q", err, want)
	}
}

// actorSendableBoundaryChainSourceV1 declares Chain<structs> -> ... ->
// Chain1 -> Int and its nested literal.
func actorSendableBoundaryChainSourceV1(structs int) (string, string, string) {
	var decls strings.Builder
	literal := "0"
	for index := 1; index <= structs; index++ {
		field := "next"
		fieldType := fmt.Sprintf("Chain%d", index-1)
		if index == 1 {
			field, fieldType = "value", "Int"
		}
		fmt.Fprintf(&decls, "struct Chain%d:\n    %s: %s\n\n", index, field, fieldType)
		literal = fmt.Sprintf("Chain%d(%s: %s)", index, field, literal)
	}
	return decls.String(), fmt.Sprintf("Chain%d", structs), literal
}

func TestActorSendableBoundaryV1SourceDepthCap(t *testing.T) {
	t.Parallel()
	decls, root, literal := actorSendableBoundaryChainSourceV1(31)
	requireActorSendableBoundaryAcceptV1(
		t, actorSendableBoundaryProgramV1(decls, root, literal),
	)

	decls, root, literal = actorSendableBoundaryChainSourceV1(32)
	requireActorSendableBoundarySourceV1(
		t,
		actorSendableBoundaryProgramV1(decls, root, literal),
		"$.state"+strings.Repeat(".next", 31)+".value",
		"descriptor depth cap exceeded",
	)
}

func TestActorSendableBoundaryV1SourceItemCap(t *testing.T) {
	t.Parallel()
	var decls, leaf strings.Builder
	decls.WriteString("struct Leaf:\n")
	leaf.WriteString("Leaf(")
	for index := 0; index < 64; index++ {
		fmt.Fprintf(&decls, "    f%d: Int\n", index)
		if index > 0 {
			leaf.WriteString(", ")
		}
		fmt.Fprintf(&leaf, "f%d: %d", index, index)
	}
	leaf.WriteString(")")
	var group, literal strings.Builder
	literal.WriteString("Group(")
	for index := 0; index < 63; index++ {
		fmt.Fprintf(&group, "    a%d: Leaf\n", index)
		if index > 0 {
			literal.WriteString(", ")
		}
		fmt.Fprintf(&literal, "a%d: %s", index, leaf.String())
	}
	// 1 + 63 * (1 + 64) = 4,096 visited items: exactly the cap.
	atCap := decls.String() + "\nstruct Group:\n" + group.String()
	requireActorSendableBoundaryAcceptV1(
		t, actorSendableBoundaryProgramV1(atCap, "Group", literal.String()+")"),
	)
	// One more scalar field is item 4,097.
	over := atCap + "    extra: Int\n"
	requireActorSendableBoundarySourceV1(
		t,
		actorSendableBoundaryProgramV1(over, "Group", literal.String()+", extra: 0)"),
		"$.state.extra",
		"descriptor item cap exceeded",
	)

	requireActorSendableBoundarySourceV1(
		t,
		actorSendableBoundaryProgramV1("", "[4096]Int", "0"),
		"$.state.item[4095]",
		"descriptor item cap exceeded",
	)
	// A fixed array at the cap passes the Sendable boundary. It still fails
	// later because Actor state initializers do not accept array values.
	err := actorSendableBoundaryCheckV1(actorSendableBoundaryProgramV1("", "[4095]Int", "0"))
	if err == nil || strings.Contains(err.Error(), "E_ACTOR_SENDABLE_V1") {
		t.Fatalf("[4095]Int at the item cap = %v, want a non-Sendable refusal", err)
	}
	// Nested fixed arrays never reach the Sendable registry at source: the
	// type builder refuses an array element type first. The model and
	// registry boundary tests cover the nested 63x64 and 64x63 walks.
	for shape, elem := range map[string]string{"[63][64]Int": "[64]i32", "[64][63]Int": "[63]i32"} {
		requireActorSendableBoundaryTypeRefusalV1(
			t,
			actorSendableBoundaryProgramV1("", shape, "0"),
			"array element type '"+elem+"' is not supported",
		)
	}
}

// requireActorSendableBoundaryTypeRefusalV1 proves that the checker refuses
// the state type before the Sendable registry runs, so no
// E_ACTOR_SENDABLE_V1 path is reported.
func requireActorSendableBoundaryTypeRefusalV1(t *testing.T, source, want string) {
	t.Helper()
	err := actorSendableBoundaryCheckV1(source)
	if err == nil || !strings.Contains(err.Error(), want) ||
		strings.Contains(err.Error(), "E_ACTOR_SENDABLE_V1") {
		t.Fatalf("diagnostic = %v, want only the type refusal %q", err, want)
	}
}

func TestActorSendableBoundaryV1SourceDiagnostics(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, decls, stateType, path, reason string
	}{
		{
			name: "pointer in struct", decls: "struct Holder:\n    raw: ptr\n",
			stateType: "Holder", path: "$.state.raw", reason: "forbidden Actor state",
		},
		{
			name: "pointer in optional", stateType: "ptr?", path: "$.state.some",
			reason: "forbidden Actor state",
		},
		{
			name: "pointer in enum payload", decls: "enum Carrier:\n    case held(ptr)\n",
			stateType: "Carrier", path: "$.state.$case0.payload0",
			reason: "forbidden Actor state",
		},
		{
			name: "pointer under nested struct",
			decls: "struct Inner:\n    raw: ptr\n\n" +
				"struct Outer:\n    ok: Int\n    inner: Inner\n",
			stateType: "Outer", path: "$.state.inner.raw", reason: "forbidden Actor state",
		},
		{
			name:      "array over the item cap in struct",
			decls:     "struct Holder:\n    head: Int\n    values: [4095]Int\n",
			stateType: "Holder", path: "$.state.values.item[4093]",
			reason: "descriptor item cap exceeded",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requireActorSendableBoundarySourceV1(
				t,
				actorSendableBoundaryProgramV1(test.decls, test.stateType, "0"),
				test.path,
				test.reason,
			)
		})
	}
	// A pointer array is refused by the type builder before the Sendable
	// registry, so it has no E_ACTOR_SENDABLE_V1 path at source.
	t.Run("pointer in array", func(t *testing.T) {
		requireActorSendableBoundaryTypeRefusalV1(
			t,
			actorSendableBoundaryProgramV1("", "[2]ptr", "0"),
			"array element type 'ptr' is not supported",
		)
	})
}
