package semantics

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkSurfaceLaneRawExportV1(
	t *testing.T,
	moduleName string,
	declaration string,
) (*CheckedProgram, error) {
	t.Helper()
	source := fmt.Sprintf("module %s\n\n%s\n", moduleName, declaration)
	file, err := frontend.ParseFile([]byte(source), "surface_lane_raw_export_v1.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: moduleName,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{moduleName: file},
	}
	return CheckWorldOpt(world, CheckOptions{})
}

func TestCompilerOwnedSurfaceLaneRawExportKeepsExactPhysicalSignature(
	t *testing.T,
) {
	checked, err := checkSurfaceLaneRawExportV1(t, "lib.core.surface_renderer", `
@export("tetra_surface_raster_tile_v1")
func lane(entry_id: i32, descriptor: ptr, descriptor_bytes: i32, lane: i32, worker_local: ptr) -> i32
uses capability, mem:
    return 0
`)
	if err != nil {
		t.Fatalf("CheckWorldOpt exact Surface lane raw export: %v", err)
	}
	sig, ok := checked.FuncSigs["lib.core.surface_renderer.lane"]
	if !ok {
		t.Fatalf("missing checked Surface lane signature")
	}
	wantTypes := []string{"i32", "ptr", "i32", "i32", "ptr"}
	if sig.ParamSlots != 5 || !reflect.DeepEqual(sig.ParamTypes, wantTypes) ||
		sig.ReturnType != "i32" || sig.ReturnSlots != 1 {
		t.Fatalf("Surface lane signature = %#v", sig)
	}
}

func TestCompilerOwnedSurfaceLaneRawExportRejectsSignatureSubstitution(
	t *testing.T,
) {
	_, err := checkSurfaceLaneRawExportV1(t, "lib.core.surface_renderer", `
@export("tetra_surface_raster_tile_v1")
func lane(entry_id: i32, descriptor: ptr, descriptor_bytes: i64, lane: i32, worker_local: ptr) -> i32
uses capability, mem:
    return 0
`)
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"compiler-owned Surface lane raw export must use the exact five-slot signature",
		) {
		t.Fatalf("signature substitution error = %v", err)
	}
}

func TestCompilerOwnedSurfaceLaneRawExportExceptionIsModuleAndNameClosed(
	t *testing.T,
) {
	tests := []struct {
		name       string
		moduleName string
		exportName string
	}{
		{
			name:       "alternate module",
			moduleName: "app.surface_renderer",
			exportName: "tetra_surface_raster_tile_v1",
		},
		{
			name:       "alternate export",
			moduleName: "lib.core.surface_renderer",
			exportName: "tetra_surface_raster_tile_v1_alias",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			declaration := fmt.Sprintf(`
@export(%q)
func lane(entry_id: i32, descriptor: ptr, descriptor_bytes: i32, lane: i32, worker_local: ptr) -> i32
uses capability, mem:
    return 0
`, test.exportName)
			_, err := checkSurfaceLaneRawExportV1(t, test.moduleName, declaration)
			if err == nil ||
				!strings.Contains(
					err.Error(),
					"@export function with normalized 'uses mem' is forbidden by CallABI v3",
				) {
				t.Fatalf("raw export closure error = %v", err)
			}
		})
	}
}
