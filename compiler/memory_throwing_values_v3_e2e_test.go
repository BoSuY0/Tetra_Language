package compiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func inheritedThrowingValueSourceV3(width int, raw bool, variant int) string {
	errorType, throwing, handlers := "Failure", "Failure.bad", ""
	var source strings.Builder
	if raw {
		errorType = "raw.AllocateError"
		throwing = []string{
			"raw.AllocateError.invalid_layout", "raw.AllocateError.resource_exhausted",
			"raw.AllocateError.os_error(37)",
		}[variant]
	} else {
		source.WriteString("enum Failure:\n    case absent\n    case bad\n")
	}
	valueType := "Int"
	value := func(base string) string {
		if width == 1 {
			return base
		}
		var out []string
		for i := 0; i < width; i++ {
			out = append(out, fmt.Sprintf("field%d: %s + %d", i, base, i))
		}
		return "Value(" + strings.Join(out, ", ") + ")"
	}
	if width > 1 {
		valueType = "Value"
		source.WriteString("struct Value:\n")
		for i := 0; i < width; i++ {
			fmt.Fprintf(&source, "    field%d: Int\n", i)
		}
	}
	if raw {
		handlers = "    case raw.AllocateError.invalid_layout:\n        " + value("11") +
			"\n    case raw.AllocateError.resource_exhausted:\n        " + value("22") +
			"\n    case raw.AllocateError.os_error(code):\n        " + value("code") + "\n"
	} else {
		handlers = "    case Failure.absent:\n        " + value("0") +
			"\n    case Failure.bad:\n        " + value("37") + "\n"
	}
	fmt.Fprintf(&source, "func leaf(fail: Bool) -> %s throws %s uses mem:\n", valueType, errorType)
	fmt.Fprintf(&source, "    if fail:\n        throw %s\n    return %s\n", throwing, value("100"))
	fmt.Fprintf(&source, "func forward(fail: Bool) -> %s throws %s uses mem:\n", valueType, errorType)
	source.WriteString("    return try leaf(fail)\n")
	fmt.Fprintf(&source, "func exercise(fail: Bool) -> Int uses mem:\n"+
		"    let result: %s = catch forward(fail):\n",
		valueType)
	source.WriteString(handlers)
	wantFailure := 37
	if raw {
		wantFailure = []int{11, 22, 37}[variant]
	}
	fmt.Fprintf(&source, "    var expected = 100\n    if fail:\n        expected = %d\n", wantFailure)
	for i := 0; i < width; i++ {
		field := "result"
		if width > 1 {
			field = fmt.Sprintf("result.field%d", i)
		}
		fmt.Fprintf(&source, "    if %s != expected + %d:\n        return 1\n", field, i)
	}
	source.WriteString("    return 0\nfunc main() -> Int uses mem:\n" +
		"    let success = exercise(false)\n    return success + exercise(true)\n")
	return source.String()
}

func TestLinuxX64InheritedThrowingValuesV3(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, raw := range []bool{false, true} {
		for _, width := range []int{1, 2, 8, 12} {
			variants := 1
			if raw {
				variants = 3
			}
			for variant := 0; variant < variants; variant++ {
				t.Run(fmt.Sprintf("raw%t/width%d/variant%d", raw, width, variant), func(t *testing.T) {
					dir := t.TempDir()
					path := filepath.Join(dir, "main.tetra")
					if err := os.WriteFile(path,
						[]byte(inheritedThrowingValueSourceV3(width, raw, variant)), 0o644); err != nil {
						t.Fatal(err)
					}
					for _, optimized := range []bool{false, true} {
						outputPath := filepath.Join(dir, fmt.Sprintf("main-%t", optimized))
						_, err := BuildFileWithStatsOpt(path, outputPath, "linux-x64", BuildOptions{
							Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true,
							ReleaseOptimize: optimized,
						})
						if err != nil {
							t.Fatalf("build optimized=%t: %v", optimized, err)
						}
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						output, err := exec.CommandContext(ctx, outputPath).CombinedOutput()
						cancel()
						if err != nil || len(output) != 0 {
							t.Fatalf("throwing values optimized=%t: %v\n%s", optimized, err, output)
						}
					}
				})
			}
		}
	}
}
