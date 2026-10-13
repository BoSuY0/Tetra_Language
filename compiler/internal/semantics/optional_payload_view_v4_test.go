package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkPayloadViewSourceV4(source string, canonical, explicit bool) error {
	file, err := frontend.ParseFile([]byte(source), "payload-view.tetra")
	if err != nil {
		return err
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	_, err = CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: canonical, ExplicitMemoryRuntimeV2: explicit,
	})
	return err
}

const payloadViewPrefixV4 = `struct Payload:
    bytes: []u8
    marker: Int
struct Holder:
    payload: []u8?
enum Choice:
    case full(Payload)
    case empty
func replace(old: consume []u8?) -> []u8? uses alloc, mem:
    return core.make_u8(8)
func identity(old: consume []u8?) -> []u8? uses mem:
    return old
`

func TestOptionalPayloadViewReplacementRefusedV4(t *testing.T) {
	for _, test := range []struct{ name, body, view, owner string }{
		{"if_let", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        o = none
        return view[0]
    return 0
`, "view", "o"},
		{"saved_alias", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        let saved: []u8 = view
        o = none
        return saved[0]
    return 0
`, "saved", "o"},
		{"match_optional", `    var o: []u8? = core.make_u8(1048576)
    match o:
    case some(view):
        o = none
        return view[0]
    case none:
        return 0
`, "view", "o"},
		{"match_sum_nested_payload", `    var o: Choice = Choice.full(
        Payload(bytes: core.make_u8(1048576), marker: 0))
    match o:
    case Choice.full(view):
        o = Choice.empty
        return view.bytes[0]
    case Choice.empty:
        return 0
`, "view", "o"},
		{"if_let_sum", `    var o: Choice = Choice.full(
        Payload(bytes: core.make_u8(1048576), marker: 0))
    if let Choice.full(view) = o:
        o = Choice.empty
        return view.bytes[0]
    return 0
`, "view", "o"},
		{"nested_optional_payload", `    var o: Payload? = Payload(
        bytes: core.make_u8(1048576), marker: 0)
    if let view = o:
        o = none
        return view.bytes[0]
    return 0
`, "view", "o"},
		{"field_owner", `    var box: Holder = Holder(payload: core.make_u8(1048576))
    if let view = box.payload:
        box.payload = none
        return view[0]
    return 0
`, "view", "box.payload"},
		{"parent_owner", `    var box: Holder = Holder(payload: core.make_u8(1048576))
    if let view = box.payload:
        box = Holder(payload: core.make_u8(8))
        return view[0]
    return 0
`, "view", "box.payload"},
		{"loop_body", `    var o: []u8? = core.make_u8(1048576)
    var i: Int = 0
    while i < 2:
        if let view = o:
            o = none
            return view[0]
        i = i + 1
    return 0
`, "view", "o"},
		{"loop_back_edge", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        var i: Int = 0
        while i < 2:
            let before: Int = view[0]
            o = core.make_u8(8)
            i = i + 1
    return 0
`, "view", "o"},
		{"continue_back_edge", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        var i: Int = 0
        while i < 2:
            let before: Int = view[0]
            o = core.make_u8(8)
            i = i + 1
            continue
    return 0
`, "view", "o"},
		{"consume_return_replacement", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        o = replace(o)
        return view[0]
    return 0
`, "view", "o"},
		{"consume_return_identity", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        o = identity(o)
        return view[0]
    return 0
`, "view", "o"},
		{"deferred_read", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        defer:
            let later: Int = view[0]
        o = none
    return 0
`, "view", "o"},
		{"index_expression", `    var o: []u8? = core.make_u8(1048576)
    var other: []u8 = core.make_u8(8)
    if let view = o:
        o = none
        return other[view[0]]
    return 0
`, "view", "o"},
	} {
		for _, lane := range []struct {
			name                string
			canonical, explicit bool
		}{{"default", false, false}, {"auto", true, false}, {"v2", true, true}} {
			t.Run(test.name+"/"+lane.name, func(t *testing.T) {
				err := checkPayloadViewSourceV4(payloadViewPrefixV4+
					"func main() -> Int uses alloc, mem:\n"+test.body, lane.canonical, lane.explicit)
				for _, want := range []string{
					"payload view '" + test.view + "' is used after replacement",
					"owner '" + test.owner + "'", "at payload-view.tetra:", "later use at",
				} {
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("checker error = %v, want %q", err, want)
					}
				}
			})
		}
	}
}

func TestOptionalPayloadViewFlowReplacementV4(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`func main() -> Int uses alloc, mem:
    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        o = none
        return view[0]
    return 0
`), "payload-flow.tetra")
	if err != nil {
		t.Fatal(err)
	}
	locals := map[string]LocalInfo{"o": {TypeName: "[]u8?"}, "view": {TypeName: "[]u8"}}
	types := map[string]*TypeInfo{"[]u8?": {Kind: TypeOptional, ElemType: "[]u8"}}
	err = rejectStalePayloadReplacementV4(file.Funcs[0].Body, locals, nil, nil, types, "", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "payload view 'view'") {
		t.Fatalf("replacement flow error = %v", err)
	}
}

func TestOptionalPayloadViewLastUseProofBoundV4(t *testing.T) {
	value := &frontend.NoneLitExpr{}
	pos := frontend.Position{File: "proof.tetra", Line: 10, Col: 5}
	proof := &payloadViewProofV4{lastUses: map[frontend.Expr]payloadViewLastUsesV4{
		value: {at: pos, names: map[string]bool{"view": true}},
	}}
	for _, test := range []struct {
		name  string
		proof *payloadViewProofV4
		value frontend.Expr
		pos   frontend.Position
		view  string
		want  bool
	}{
		{"exact", proof, value, pos, "view", true},
		{"nested_field", proof, value, pos, "view.bytes", true},
		{"other_view", proof, value, pos, "other", false},
		{"other_rhs", proof, &frontend.NoneLitExpr{}, pos, "view", false},
		{"other_site", proof, value, frontend.Position{Line: 11}, "view", false},
		{"missing_proof", nil, value, pos, "view", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := test.proof.provesLastUse(test.value, test.pos, test.view)
			if got != test.want {
				t.Fatalf("last-use proof = %t, want %t", got, test.want)
			}
		})
	}
}

func TestOptionalPayloadViewReplacementLastUseV4(t *testing.T) {
	for _, test := range []struct{ name, body string }{
		{"last_use", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        let before: Int = view[0]
        o = none
        return before
    return 0
`},
		{"scalar_copy", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        let length: Int = view.len
        o = none
        return length - 1048576
    return 0
`},
		{"scope_end", `    var o: []u8? = core.make_u8(1048576)
    var before: Int = 0
    if let view = o:
        before = view[0]
    o = none
    return before
`},
		{"alias_rebinding", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        var saved: []u8 = view
        o = none
        saved = core.make_u8(8)
        return saved[0]
    return 0
`},
		{"early_return", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        let before: Int = view[0]
        o = none
        return before
        return view[0]
    return 0
`},
		{"returning_branch", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        if view.len > 2:
            o = none
            return 0
        return view[0]
    return 0
`},
		{"zero_iterations", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        while false:
            o = none
        return view[0]
    return 0
`},
		{"loop_local_view", `    var o: []u8? = core.make_u8(1048576)
    var i: Int = 0
    while i < 2:
        if let view = o:
            let before: Int = view[0]
            o = core.make_u8(8)
        i = i + 1
    return 0
`},
		{"loop_break", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        while true:
            let before: Int = view[0]
            o = none
            break
    return 0
`},
		{"consume_return_last_use", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        let before: Int = view[0]
        o = identity(o)
        return before
    return 0
`},
		{"scalar_payload", `    var o: Int? = 1
    if let copied = o:
        o = none
        return copied - 1
    return 0
`},
		{"sibling_rebinding", `    var o: []u8? = core.make_u8(1048576)
    var before: Int = 0
    if let view = o:
        before = view[0]
    o = core.make_u8(8)
    if let view = o:
        return before + view[0]
    return 0
`},
		{"false_branch", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        if false:
            o = none
        return view[0]
    return 0
`},
		{"one_iteration", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        for i in 0..<1:
            let before: Int = view[0]
            o = none
    return 0
`},
		{"zero_range", `    var o: []u8? = core.make_u8(1048576)
    if let view = o:
        for i in 0..<0:
            o = none
        return view[0]
    return 0
`},
		{"nested_payload_last_use", `    var o: Payload? = Payload(
        bytes: core.make_u8(1048576), marker: 0)
    if let view = o:
        let before: Int = view.bytes[0]
        o = none
        return before
    return 0
`},
		{"match_sum_last_use", `    var o: Choice = Choice.full(
        Payload(bytes: core.make_u8(1048576), marker: 0))
    match o:
    case Choice.full(view):
        let before: Int = view.bytes[0]
        o = Choice.empty
        return before
    case Choice.empty:
        return 0
`},
		{"field_owner_last_use", `    var box: Holder = Holder(payload: core.make_u8(1048576))
    if let view = box.payload:
        let before: Int = view[0]
        box.payload = none
        return before
    return 0
`},
	} {
		for _, lane := range []struct {
			name                string
			canonical, explicit bool
		}{{"default", false, false}, {"auto", true, false}, {"v2", true, true}} {
			t.Run(test.name+"/"+lane.name, func(t *testing.T) {
				err := checkPayloadViewSourceV4(payloadViewPrefixV4+
					"func main() -> Int uses alloc, mem:\n"+test.body, lane.canonical, lane.explicit)
				if err != nil {
					t.Fatalf("check: %v", err)
				}
			})
		}
	}
}

func TestOptionalBorrowedCarrierReinjectionV5(t *testing.T) {
	const prefix = `struct Box:
    value: []u8
func wrap(value: []u8) -> Box:
    return Box(value: value)
func take(value: consume []u8) -> Box uses mem:
    return Box(value: value)
`
	for _, test := range []struct {
		name, setup, write string
		wantStale          bool
	}{
		{
			name: "borrowed_header_same_allocation",
			setup: `    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    var maybe: Box? = box
`,
			write: "        maybe = returned\n",
		},
		{
			name: "owned_constructor",
			setup: `    var maybe: Box? = Box(value: core.make_u8(4))
`,
			write:     "        maybe = returned\n",
			wantStale: true,
		},
		{
			name: "consuming_packer",
			setup: `    let xs: []u8 = core.make_u8(4)
    let box: Box = take(xs)
    var maybe: Box? = box
`,
			write:     "        maybe = returned\n",
			wantStale: true,
		},
		{
			name: "different_payload",
			setup: `    var maybe: Box? = Box(value: core.make_u8(4))
`,
			write:     "        maybe = Box(value: core.make_u8(8))\n",
			wantStale: true,
		},
	} {
		for _, lane := range []struct {
			name                string
			canonical, explicit bool
		}{{"default", false, false}, {"auto", true, false}, {"v2", true, true}} {
			t.Run(test.name+"/"+lane.name, func(t *testing.T) {
				source := prefix + "func main() -> Int uses alloc, mem:\n" + test.setup +
					"    if let returned = maybe:\n" + test.write +
					"        return returned.value[0] - 7\n    return 99\n"
				err := checkPayloadViewSourceV4(source, lane.canonical, lane.explicit)
				if !test.wantStale {
					if err != nil {
						t.Fatalf("borrowed header reinjection: %v", err)
					}
					return
				}
				want := "payload view 'returned' is used after replacement of owner 'maybe'"
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("check = %v, want %q", err, want)
				}
			})
		}
	}
}

func TestOptionalBorrowedCarrierOwnerReleaseRefusedV5(t *testing.T) {
	const source = `struct Box:
    value: []u8
func wrap(value: []u8) -> Box:
    return Box(value: value)
func main() -> Int uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    var maybe: Box? = box
    if let returned = maybe:
        maybe = returned
        drop(xs)
        return returned.value[0] - 7
    return 99
`
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "auto", true: "v2"}[explicit], func(t *testing.T) {
			err := checkPayloadViewSourceV4(source, true, explicit)
			want := "payload view 'returned' is used after replacement of owner 'maybe'"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("owner release check = %v, want %q", err, want)
			}
		})
	}
}
