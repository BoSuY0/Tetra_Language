package lower

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
)

func TestLowerIslandCapabilityNativeAdapter(t *testing.T) {
	sources := append(append([]struct{ name, source string }{}, islandCapabilitySourcesForTest...),
		islandCapabilityStructuredSourcesForTest...)
	for _, test := range sources {
		for _, debug := range []bool{false, true} {
			for _, optimized := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s-debug-%t-opt-%t", test.name, debug, optimized), func(t *testing.T) {
					checked, _ := aggregateDataflowCheckedStateV1(t, test.source, true)
					program, err := lowerTestProgramWithOptions(checked, memoryRuntimeV2LowerOptions())
					if err != nil {
						t.Fatal(err)
					}
					options := x64.CodegenOptions{IslandsDebug: debug, ReleaseOptimize: optimized}
					object, err := linux_x64.CodegenObjectLinuxX64WithOptions(program.Funcs, options)
					if err != nil {
						t.Fatal(err)
					}
					object.Module = "fixture.lower.island"
					objects, err := memrt.SelectProvider("linux-x64", []*tobj.Object{object})
					if err != nil {
						t.Fatal(err)
					}
					objects, err = scalarrt.SelectProvider("linux-x64", objects)
					if err != nil {
						t.Fatal(err)
					}
					image, err := linker.LinkLinuxX64RuntimeTrustAutoV1(objects, program.MainName)
					if err != nil {
						t.Fatal(err)
					}
					path := t.TempDir() + "/lowered-island"
					if err := elf.WriteELF64LinuxX64(path, image); err != nil {
						t.Fatal(err)
					}
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if output, err := exec.CommandContext(ctx, path).CombinedOutput(); err != nil ||
						len(output) != 0 {
						t.Fatalf("lowered native Island: %v, output=%q", err, output)
					}
				})
			}
		}
	}
}
