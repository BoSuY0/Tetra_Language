package lower

import (
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

func TestTryPreservesErrorTagWhenDiscardingSuccessWords(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native throwing transport requires linux/amd64")
	}
	checked := checkCallableProgram(t, `
struct Pair:
    first: Int
    second: Int
enum Failure:
    case absent
    case detail(Int)
func fail() -> Pair throws Failure:
    throw Failure.detail(37)
func forward() -> Pair throws Failure:
    return try fail()
func main() -> Int:
    let value: Pair = catch forward():
    case Failure.absent:
        Pair(first: 0, second: 0)
    case Failure.detail(code):
        Pair(first: code, second: 0)
    return value.first
`)
	program, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	for _, optimized := range []bool{false, true} {
		assertNativeAggregateResultV1(t, program.Funcs,
			x64.CodegenOptions{ReleaseOptimize: optimized}, 37)
	}
}
