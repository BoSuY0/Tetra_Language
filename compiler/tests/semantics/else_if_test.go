package compiler_test

import (
	"runtime"
	"testing"
	compiler "tetra_language/compiler"
)

func TestBuildFlowElseIfSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func main() -> Int:
    let x: Int = 2
    if x == 1:
        return 1
    else if x == 2:
        return 42
    else:
        return 0
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}

func TestBuildLegacyElseIfSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `fun main(): i32 {
  val x: i32 = 2
  if (x == 1) {
    return 1
  } else if (x == 2) {
    return 42
  } else {
    return 0
  }
}
`
	_, code := buildAndRun(t, src)
	if code != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", code)
	}
}

func TestFormatSourceElseIf(t *testing.T) {
	t.Parallel()
	src := []byte(`func main() -> Int:
    let x: Int = 2
    if x == 1:
        return 1
    else:
        if x == 2:
            return 42
        else:
            return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    let x: Int = 2
    if x == 1:
        return 1
    else if x == 2:
        return 42
    else:
        return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}
