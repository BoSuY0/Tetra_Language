package compiler_test

import (
	"runtime"
	"testing"
)

func TestBuildWhileBreakContinueSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 10:
        i = i + 1
        if i == 3:
            continue
        if i == 6:
            break
        total = total + i
    return total
`
	_, code := buildAndRun(t, src)
	if code != 12 {
		t.Fatalf("exit code mismatch: got %d, want 12", code)
	}
}

func TestBuildRangeForBreakContinueSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func main() -> Int:
    var total: Int = 0
    for i in 0..<10:
        if i == 2:
            continue
        if i == 5:
            break
        total = total + i
    return total
`
	_, code := buildAndRun(t, src)
	if code != 8 {
		t.Fatalf("exit code mismatch: got %d, want 8", code)
	}
}

func TestBuildCollectionForBreakContinueSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func main() -> Int:
    var total: Int = 0
    let text: String = "*!+"
    for ch in text:
        if ch == 33:
            continue
        if ch == 43:
            break
        total = total + ch
    return total
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}

func TestBuildUnaryBangSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func main() -> Int:
    let off: Bool = false
    if !off && !0:
        return 42
    return 1
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}

func TestBuildLogicalShortCircuitSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func mark() -> Bool:
    return true

func main() -> Int:
    let left: Bool = false
    if left && mark():
        return 1
    if left || mark():
        return 42
    return 2
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}

func TestBuildNestedControlFlowSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `enum Mode:
    case fast
    case slow

func classify(x: Int) -> Int:
    if x > 10:
        return 10
    return x

func main() -> Int:
    var total: Int = 0
    for i in 0..<6:
        var j: Int = 0
        while j < 4:
            j += 1
            if i == 1:
                continue
            else if i == 4 && j == 2:
                break
            else:
                total += classify(i + j)
        if total > 35:
            break

    match Mode.fast:
    case Mode.fast:
        total += 1
    case Mode.slow:
        total += 2
    case _:
        total += 3

    if total == 51:
        return 42
    return total
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}
