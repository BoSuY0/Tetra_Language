package semantics

import (
	"strings"
	"testing"
)

func TestActorStaticABIClockIntrinsics(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
func now() -> Instant uses runtime:
    return monotonic_now()
func later(delay: Int) -> Instant? uses runtime:
    return instant_after_ms(delay)
func main() -> Int uses runtime:
    let now = monotonic_now()
    let later = instant_after_ms(2147483647)
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"core.monotonic_now": "Instant", "core.instant_after_ms": "Instant?",
	} {
		sig := checked.FuncSigs[name]
		if sig.ReturnType != want || len(sig.Effects) != 1 || sig.Effects[0] != "runtime" {
			t.Fatalf("clock signature %s: %+v", name, sig)
		}
	}
	if err := ValidateActorExecutableABIV1(checked); err == nil {
		t.Fatal("clock intrinsics bypassed the full-v1 lowering boundary")
	}
}

func TestActorStaticABIClockRejectsInvalidCalls(t *testing.T) {
	for _, expr := range []string{
		"monotonic_now(1)", "monotonic_now<Int>()", "instant_after_ms()",
		"instant_after_ms(true)", "instant_after_ms(1, 2)",
		"instant_after_ms<Int>(1)",
	} {
		_, err := checkActorStaticABISource(t,
			"func main() -> Int uses runtime:\n    "+expr+"\n    return 0\n")
		if err == nil {
			t.Fatalf("invalid clock call accepted: %s", expr)
		}
	}
	_, err := checkActorStaticABISource(t, `
func main() -> Int:
    monotonic_now()
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "runtime") {
		t.Fatalf("clock read lost its runtime effect: %v", err)
	}
}

func TestActorStaticABIClockDoesNotChangeLegacyPrograms(t *testing.T) {
	checked, err := checkActorStaticABISource(t, "func main() -> Int:\n    return 0\n")
	if err != nil {
		t.Fatal(err)
	}
	if checked.Types["Instant"] != nil || checked.FuncSigs["core.monotonic_now"].ReturnType != "" {
		t.Fatal("unused full-v1 clock polluted legacy ABI planning")
	}
	if err := ValidateActorExecutableABIV1(checked); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIClockGenericInference(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func identity<T>(value: T) -> T:
    return value
func now() -> Instant uses runtime:
    return identity(monotonic_now())
func later() -> Instant? uses runtime:
    return identity(instant_after_ms(0))
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIClockCannotBeRedeclared(t *testing.T) {
	for _, name := range []string{"monotonic_now", "instant_after_ms"} {
		_, err := checkActorStaticABISource(t,
			"func "+name+"() -> Int:\n    return 0\nfunc main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "ACTV1002") {
			t.Fatalf("compiler clock redeclaration accepted: %s: %v", name, err)
		}
	}
}

func TestActorStaticABIClockLocalCallableShadow(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
func invoke(monotonic_now: fn() -> Int) -> Int:
    return monotonic_now()
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorExecutableABIV1(checked); err != nil {
		t.Fatalf("ordinary callback was incorrectly treated as clock use: %v", err)
	}
}

func TestActorStaticABIClockDelaySourceBoundaries(t *testing.T) {
	for _, delay := range []string{"-2147483648", "-1", "0", "1", "2147483647"} {
		_, err := checkActorStaticABISource(t,
			"func later() -> Instant? uses runtime:\n    return instant_after_ms("+delay+")\n"+
				"func main() -> Int:\n    return 0\n")
		if err != nil {
			t.Fatalf("valid i32 delay %s rejected: %v", delay, err)
		}
	}
}
