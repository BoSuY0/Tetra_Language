package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestOwnedAllocationSliceConditionalDeferClosedPathsV1(t *testing.T) {
	const cleanup = `    defer:
        if flag:
            drop(bytes)
        else:
            drop(bytes)
`
	work := func(prefix, body, suffix string) string {
		return "func work(flag: Bool) -> Int\nuses alloc, mem:\n" + prefix + body + suffix +
			"func main() -> Int:\n    return 0\n"
	}
	allocation := "    let bytes: []u8 = core.make_u8(4)\n"
	valid := work(allocation, cleanup, "    return bytes.len - 4\n")
	for _, test := range []struct {
		name       string
		source     string
		want       string
		legacy     bool
		quarantine bool
	}{
		{name: "bool_parameter", source: valid},
		{name: "literal_true", source: strings.Replace(valid, "if flag:", "if true:", 1)},
		{name: "literal_false", source: strings.Replace(valid, "if flag:", "if false:", 1)},
		{name: "bool_local_changed_after_registration", source: work(
			allocation+"    var choice: Bool = false\n",
			strings.Replace(cleanup, "if flag:", "if choice:", 1),
			"    choice = true\n    return bytes.len - 4\n",
		)},
		{name: "consume_parameter", source: `
func work(bytes: consume []u8, flag: Bool) -> Int
uses alloc, mem:
    defer:
        if flag:
            drop(bytes)
        else:
            drop(bytes)
    return bytes.len - 4
func main() -> Int:
    return 0
`},
		{name: "read_before_cleanup", source: work(allocation, cleanup,
			"    let before: Int = bytes.len\n    return before - 4\n")},
		{name: "mixed_general_defer_remains_quarantined", source: work(
			"    var choice: Bool = false\n"+allocation,
			"    defer:\n        choice = true\n"+strings.Replace(cleanup, "if flag:", "if choice:", 1),
			"    return bytes.len - 4\n"), quarantine: true},
		{name: "direct_only_cfg_keeps_prior_lane", source: work("", `    while flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            drop(bytes)
        break
`, "    return 0\n"), quarantine: true},
		{name: "missing_else", source: work(allocation,
			"    defer:\n        if flag:\n            drop(bytes)\n", "    return 0\n"),
			want: "unconditional top-level cleanup"},
		{name: "different_owner", source: work(allocation+"    let other: []u8 = core.make_u8(8)\n",
			strings.Replace(cleanup, "else:\n            drop(bytes)", "else:\n            drop(other)", 1),
			"    return 0\n"), want: "unconditional top-level cleanup"},
		{name: "duplicate_arm", source: work(allocation,
			strings.Replace(cleanup, "if flag:\n            drop(bytes)",
				"if flag:\n            drop(bytes)\n            drop(bytes)", 1),
			"    return 0\n"), want: "unconditional top-level cleanup"},
		{name: "nested_arm", source: work(allocation,
			strings.Replace(cleanup, "if flag:\n            drop(bytes)",
				"if flag:\n            if true:\n                drop(bytes)", 1),
			"    return 0\n"), want: "unconditional top-level cleanup"},
		{name: "compound_condition", source: strings.Replace(valid, "if flag:", "if flag && true:", 1),
			want: "unconditional top-level cleanup"},
		{name: "drop_after_reservation", source: work(allocation, cleanup,
			"    drop(bytes)\n    return 0\n"), want: "defer cleanup captures value 'bytes'"},
		{name: "move_after_reservation", source: `
func sink(value: consume []u8) -> Int
uses alloc, mem:
    drop(value)
    return 0
` + work(
			allocation,
			cleanup,
			"    return sink(bytes)\n",
		), want: "defer cleanup captures value 'bytes'"},
		{name: "duplicate_reservation", source: work(allocation, cleanup+cleanup,
			"    return 0\n"), want: "already scheduled for drop by defer"},
		{name: "overwrite_after_reservation", source: work(
			"    var bytes: []u8 = core.make_u8(4)\n", cleanup,
			"    bytes = core.make_u8(8)\n    return 0\n"), want: "scheduled for drop by defer"},
		{name: "alias_arm_is_not_same_closed_owner", source: work(
			allocation+"    let view: []u8 = bytes\n",
			strings.Replace(cleanup, "else:\n            drop(bytes)", "else:\n            drop(view)", 1),
			"    return 0\n"), want: "unconditional top-level cleanup"},
		{name: "return_reserved_owner", source: strings.Replace(
			strings.Replace(valid, "work(flag: Bool) -> Int", "work(flag: Bool) -> []u8", 1),
			"return bytes.len - 4", "return bytes", 1), want: "scheduled for drop by defer"},
		{
			name:   "legacy_lane",
			source: valid,
			legacy: true,
			want:   "requires cleanup-frame release lowering",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ast, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			checked, err := checkReleaseDataflowLaneV1(ast, !test.legacy)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("Check = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			found := false
			for _, fn := range checked.Funcs {
				if fn.Name != "work" {
					continue
				}
				found = true
				if test.quarantine {
					if CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) ||
						checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported == "" {
						t.Fatal("an unrelated deferred body escaped its prior authenticated quarantine")
					}
					continue
				}
				if !CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
					t.Fatal("closed conditional defer was quarantined instead of retaining the CFG proof")
				}
			}
			if !found {
				t.Fatal("work function was not checked")
			}
		})
	}
}
