package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const throwingOwnedErrorFrameSourceV13 = `enum Fault:
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.text("abc".copy())
    return "xyz".copy()
func step0(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(fail))
    return 0
`

func checkThrowingOwnedErrorSourceV13(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v13.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func throwingOwnedErrorSummariesV13(
	checked *semantics.CheckedProgram,
) map[string]ownedThrowSummary {
	options := Options{
		Target: "linux-x64", AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI: true, CanonicalReleaseLowering: true,
		OwnedAllocDropLowering: true,
	}
	returns := collectOwnedReturnSummaries(checked, options)
	return collectOwnedThrowSummaries(checked, options, returns)
}

func TestThrowingOwnedErrorRelaySummariesV13(t *testing.T) {
	checked := checkThrowingOwnedErrorSourceV13(t, throwingOwnedErrorFrameSourceV13+
		`func step1(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(fail)
    return n
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step1(fail)
    return n
func main() -> Int uses alloc, mem:
    return catch step(true):
    case Fault.text(text):
        text.len - 3
`)
	summaries := throwingOwnedErrorSummariesV13(checked)
	for _, name := range []string{"make", "step0", "step1", "step"} {
		summary, found := summaries[name]
		if !found {
			t.Fatalf("owned throw summary for %s is absent: %#v", name, summaries)
		}
		if summary.errorSlot < 0 || summary.layoutID == "" {
			t.Fatalf("summary for %s is incomplete: %#v", name, summary)
		}
	}
}

func TestThrowingOwnedErrorRelayRefusesOwnerLocalV13(t *testing.T) {
	checked := checkThrowingOwnedErrorSourceV13(t, throwingOwnedErrorFrameSourceV13+
		`func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let keep: String = "k".copy()
    let n: Int = try step0(fail)
    return n + keep.len
func main() -> Int:
    return 0
`)
	summaries := throwingOwnedErrorSummariesV13(checked)
	if _, found := summaries["step0"]; !found {
		t.Fatalf("frame summary is absent: %#v", summaries)
	}
	if _, found := summaries["step"]; found {
		t.Fatalf("relay with an owner local gained a summary: %#v", summaries["step"])
	}
}
