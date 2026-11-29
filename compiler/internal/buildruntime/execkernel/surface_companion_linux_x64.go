package execkernel

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

//go:embed native/surface_companion_linux_x64.c
var embeddedExecutionKernelSurfaceV1Source []byte

var executionKernelSurfaceContractsV1 = map[string]struct {
	params  int
	returns int
}{
	executionKernelSurfaceInitSymbolV1:         {params: 5, returns: 1},
	executionKernelSurfaceDomainOpenSymbolV1:   {params: 4, returns: 1},
	executionKernelSurfacePrepareBatchSymbolV1: {params: 4, returns: 1},
	executionKernelSurfaceSubmitSymbolV1:       {params: 1, returns: 1},
	executionKernelSurfaceJoinSymbolV1:         {params: 3, returns: 1},
	executionKernelSurfaceCancelSymbolV1:       {params: 2, returns: 1},
	executionKernelSurfaceDomainCloseSymbolV1:  {params: 1, returns: 1},
	executionKernelSurfaceShutdownSymbolV1:     {params: 0, returns: 1},
	executionKernelThreadEntrySymbolV1:         {params: 0, returns: 0},
	runtimeabi.SurfacePrivacyResolverSymbolV1:  {params: 6, returns: 1},
	runtimeabi.SurfacePrivacyContextSymbolV1:   {params: 3, returns: 1},
	runtimeabi.SurfaceTextPrivateCallSymbolV1:  {params: 4, returns: 1},
	runtimeabi.SurfaceTextResultAbortSymbolV1:  {params: 2, returns: 1},
	runtimeabi.SurfaceTextProviderAdapterSymbolV1: {
		params: 6, returns: 1,
	},
}

func buildLinuxX64SurfaceObjectV1(programRegistry []byte) (*tobj.Object, error) {
	sourceDigest := sha256.Sum256(embeddedExecutionKernelSurfaceV1Source)
	if hex.EncodeToString(sourceDigest[:]) != executionKernelSurfaceV1SourceSHA256 {
		return nil, fmt.Errorf("EXECSURFACE1001 compiler-owned Surface source sha256 mismatch")
	}
	wireDigest := sha256.Sum256(embeddedExecutionKernelSurfaceV1TOBJ)
	if hex.EncodeToString(wireDigest[:]) != executionKernelSurfaceV1TOBJSHA256 {
		return nil, fmt.Errorf("EXECSURFACE1002 compiler-owned Surface TOBJ sha256 mismatch")
	}
	object, err := tobj.ParseObject(embeddedExecutionKernelSurfaceV1TOBJ)
	if err != nil {
		return nil, fmt.Errorf("EXECSURFACE1003 parse compiler-owned Surface TOBJ: %w", err)
	}
	note, err := buildExecutionKernelNoteV1(programRegistry)
	if err != nil {
		return nil, err
	}
	object.RData = append([]byte(nil), note...)
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name:    ExecutionKernelSurfaceNoteSymbolV1,
		Section: tobj.SymbolSectionRDataV1,
		Offset:  0,
	})
	if err := validateLinuxX64SurfaceObjectV1(object, note); err != nil {
		return nil, err
	}
	return object, nil
}

func validateLinuxX64SurfaceObjectV1(object *tobj.Object, note []byte) error {
	if object == nil || object.Target != "linux-x64" ||
		object.Module != ExecutionKernelSurfaceModuleV1 || len(object.Code) == 0 ||
		len(note) != ExecutionKernelNoteBytesV1 || !bytes.Equal(object.RData, note) {
		return fmt.Errorf("EXECSURFACE1004 Surface target, module, code, or note mismatch")
	}
	wantProfile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle2V1|
			tobj.ObjectRequirementOwnerSurfaceRenderV1|
			tobj.ObjectRequirementOwnerSurfaceTextV1,
	)
	if err != nil {
		return err
	}
	wantProfileBytes, err := tobj.ObjectContractTableBytesV1(wantProfile)
	if err != nil {
		return err
	}
	if object.RequirementProfile == nil {
		return fmt.Errorf("EXECSURFACE1005 Surface requirement profile is missing")
	}
	gotProfileBytes, err := tobj.ObjectContractTableBytesV1(*object.RequirementProfile)
	if err != nil || !bytes.Equal(gotProfileBytes, wantProfileBytes) {
		return fmt.Errorf("EXECSURFACE1005 Surface owner/runtime requirement closure mismatch")
	}
	byName := make(map[string]tobj.Symbol, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if _, duplicate := byName[symbol.Name]; duplicate {
			return fmt.Errorf("EXECSURFACE1006 duplicate Surface symbol %q", symbol.Name)
		}
		byName[symbol.Name] = symbol
	}
	for name, contract := range executionKernelSurfaceContractsV1 {
		symbol, ok := byName[name]
		if !ok || symbol.Section != tobj.SymbolSectionCodeV1 || !symbol.HasSignature ||
			symbol.ParamSlots != contract.params || symbol.ReturnSlots != contract.returns ||
			int(symbol.Offset) >= len(object.Code) {
			return fmt.Errorf("EXECSURFACE1007 Surface symbol contract mismatch for %q", name)
		}
	}
	noteSymbol, ok := byName[ExecutionKernelSurfaceNoteSymbolV1]
	if !ok || noteSymbol.Section != tobj.SymbolSectionRDataV1 || noteSymbol.Offset != 0 {
		return fmt.Errorf("EXECSURFACE1008 Surface note symbol is missing")
	}
	requiredLinks := map[string]bool{
		ExecutionKernelSurfaceFirstChildV1:  false,
		"__tetra_exec_v1_dispatch":          false,
		"__tetra_memory_worker_attach_v2":   false,
		"__tetra_memory_worker_detach_v2":   false,
		"__tetra_memory_domain_open_v2":     false,
		"__tetra_memory_domain_close_v2":    false,
		"__tetra_memory_allocate_v2":        false,
		"__tetra_memory_drop_begin_v2":      false,
		"__tetra_memory_drop_finish_v2":     false,
		"__tetra_memrt_typed_owner_bind_v1": false,
	}
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocImportCallRel32 {
			return fmt.Errorf("EXECSURFACE1009 Surface companion contains a dynamic import")
		}
		if _, required := requiredLinks[relocation.Name]; required {
			if relocation.Kind != tobj.RelocCallRel32 {
				return fmt.Errorf("EXECSURFACE1010 Surface internal link %q is not static", relocation.Name)
			}
			requiredLinks[relocation.Name] = true
		}
	}
	for name, found := range requiredLinks {
		if !found {
			return fmt.Errorf("EXECSURFACE1011 Surface internal link %q is missing", name)
		}
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return fmt.Errorf("EXECSURFACE1012 invalid Surface companion TOBJ: %w", err)
	}
	return nil
}
