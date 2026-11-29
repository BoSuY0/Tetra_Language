package buildruntime

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

func RequiredActorRuntimeSymbols() []string {
	return runtimeabi.RequiredActorSymbols()
}

func RequiredMemoryRuntimeV1Symbols() []string {
	return runtimeabi.RequiredMemoryBackendSymbols()
}

type MemoryRuntimeProviderProfile = memrt.MemoryRuntimeProviderProfile

const (
	MemoryRuntimeProviderProfileNone   = memrt.MemoryRuntimeProviderProfileNone
	MemoryRuntimeProviderProfileV1     = memrt.MemoryRuntimeProviderProfileV1
	MemoryRuntimeProviderProfileV2Full = memrt.MemoryRuntimeProviderProfileV2Full
)

func RequiredMemoryRuntimeV2FullProviderSymbols() []string {
	return runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols()
}

func BuildEmbeddedMemoryRuntimeV1Object(target string) (*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT1001 memory runtime v1 requires linux-x64, got %q",
			target,
		)
	}
	return memrt.BuildLinuxX64Object()
}

func BuildEmbeddedMemoryRuntimeV2FullObject(target string) (*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT1001 memory runtime v2 requires linux-x64, got %q",
			target,
		)
	}
	return memrt.BuildLinuxX64V2FullObject()
}

func BuildEmbeddedMemoryRuntimeMaintenanceObject(target string) (*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT3008 memory runtime maintenance requires linux-x64, got %q",
			target,
		)
	}
	return memrt.BuildLinuxX64MaintenanceObject()
}

func ValidateMemoryRuntimeV1Object(rt *tobj.Object) error {
	return memrt.ValidateObject(rt)
}

func ValidateMemoryRuntimeProviderObject(
	rt *tobj.Object,
) (MemoryRuntimeProviderProfile, error) {
	return memrt.ValidateProviderObject(rt)
}

func ValidateMemoryRuntimeMaintenanceProviderObject(rt *tobj.Object) error {
	return memrt.ValidateMaintenanceObject(rt)
}

func ValidateMemoryRuntimeMaintenanceSeparationV1(
	full *tobj.Object,
	maintenance *tobj.Object,
) error {
	if profile, err := memrt.ValidateProviderObject(full); err != nil {
		return err
	} else if profile != memrt.MemoryRuntimeProviderProfileV2Full {
		return fmt.Errorf("MEMRT3009 maintenance requires the exact full Memory provider")
	}
	if err := memrt.ValidateMaintenanceObject(maintenance); err != nil {
		return err
	}
	fullSymbols := make(map[string]struct{}, len(full.Symbols))
	for _, symbol := range full.Symbols {
		fullSymbols[symbol.Name] = struct{}{}
	}
	for _, symbol := range maintenance.Symbols {
		if _, duplicate := fullSymbols[symbol.Name]; duplicate {
			return fmt.Errorf(
				"MEMRT3010 maintenance symbol %q was appended to the full provider",
				symbol.Name,
			)
		}
	}
	return nil
}

func SelectMemoryRuntimeProvider(
	target string,
	objects []*tobj.Object,
) ([]*tobj.Object, error) {
	return memrt.SelectProvider(target, objects)
}

func SelectMemoryRuntimeV1Provider(
	target string,
	objects []*tobj.Object,
) ([]*tobj.Object, error) {
	return SelectMemoryRuntimeProvider(target, objects)
}

func SelectKernelMemrtBindingV1(
	target string,
	objects []*tobj.Object,
	programDispatchRegistry []byte,
) ([]*tobj.Object, error) {
	return execkernel.SelectKernelMemrtBindingV1(
		target,
		objects,
		programDispatchRegistry,
	)
}

func ValidateKernelMemrtBindingV1(objects []*tobj.Object) error {
	return execkernel.ValidateKernelMemrtBindingV1(objects)
}

func SurfaceProgramDispatchRegistryV1() []byte {
	return execkernel.SurfaceProgramDispatchRegistryV1()
}

func SurfaceTextProgramDispatchRegistryV1(
	templates []semanticsmodel.SurfacePrivacyTemplateV1,
) ([]byte, error) {
	return execkernel.SurfaceTextProgramDispatchRegistryV1(templates)
}

func BuildSurfaceDispatchObjectV1(
	target string,
	programDispatchRegistry []byte,
) (*tobj.Object, error) {
	return execkernel.BuildSurfaceDispatchObjectV1(target, programDispatchRegistry)
}

func BuildEmbeddedExecutionKernelV1Objects(
	target string,
	programDispatchRegistry []byte,
) ([]*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf(
			"execution kernel v1 requires linux-x64, got %q",
			target,
		)
	}
	return execkernel.BuildLinuxX64ObjectsV1(programDispatchRegistry)
}

func ValidateExecutionKernelV1Objects(objects []*tobj.Object) error {
	return execkernel.ValidateLinuxX64ObjectsV1(objects)
}

func SelectExecutionKernelV1Provider(
	target string,
	objects []*tobj.Object,
	programDispatchRegistry []byte,
) ([]*tobj.Object, error) {
	return execkernel.SelectProviderV1(target, objects, programDispatchRegistry)
}

func RequiredActorLifecycleRuntimeSymbols() []string {
	return runtimeabi.RequiredActorLifecycleSymbols()
}

func RequiredActorSystemReceiveRuntimeSymbols() []string {
	return runtimeabi.RequiredActorSystemReceiveSymbols()
}

func RequiredActorTelemetryRuntimeSymbols() []string {
	return runtimeabi.RequiredActorTelemetrySymbols()
}

func RequiredActorStateRuntimeSymbols() []string {
	return runtimeabi.RequiredActorStateSymbols()
}

func RequiredDistributedActorRuntimeSymbols() []string {
	return runtimeabi.RequiredDistributedActorSymbols()
}

func RequiredTaskRuntimeSymbols() []string {
	return runtimeabi.RequiredTaskSymbols()
}

func RequiredTaskGroupRuntimeSymbols() []string {
	return runtimeabi.RequiredTaskGroupSymbols()
}

func RequiredTypedTaskRuntimeSymbols(maxSlots int) []string {
	return runtimeabi.RequiredTypedTaskSymbols(maxSlots)
}

func RequiredTimeRuntimeSymbols() []string {
	return runtimeabi.RequiredTimeSymbols()
}

func RequiredFilesystemRuntimeSymbols() []string {
	return runtimeabi.RequiredFilesystemSymbols()
}

func RequiredNetRuntimeSymbols() []string {
	return runtimeabi.RequiredNetSymbols()
}

func RequiredSurfaceRuntimeSymbols() []string {
	return runtimeabi.RequiredSurfaceSymbols()
}

func RequiredSurfaceV2RuntimeSymbols() []string {
	return runtimeabi.RequiredSurfaceV2Symbols()
}

func RequiredSurfaceHostV2RuntimeSymbols() []string {
	return runtimeabi.SurfaceHostV2Symbols()
}

type RuntimeObjectSlotSignature struct {
	ParamSlots  int
	ReturnSlots int
}

func RuntimeObjectSignature(name string) (RuntimeObjectSlotSignature, bool) {
	sig, ok := runtimeabi.SignatureForSymbol(name)
	if !ok {
		return RuntimeObjectSlotSignature{}, false
	}
	return RuntimeObjectSlotSignature{
		ParamSlots:  sig.ParamSlots,
		ReturnSlots: sig.ReturnSlots,
	}, true
}

func AnnotateRuntimeObjectSignatures(rt *tobj.Object) {
	if rt == nil {
		return
	}
	for i := range rt.Symbols {
		if rt.Symbols[i].HasSignature {
			continue
		}
		sig, ok := RuntimeObjectSignature(rt.Symbols[i].Name)
		if !ok {
			continue
		}
		rt.Symbols[i].HasSignature = true
		rt.Symbols[i].ParamSlots = sig.ParamSlots
		rt.Symbols[i].ReturnSlots = sig.ReturnSlots
	}
}

func ValidateRuntimeObjectSymbols(
	rt *tobj.Object,
	missingObject string,
	required []string,
) error {
	if rt == nil {
		return fmt.Errorf("%s", missingObject)
	}
	symbols := make(map[string]tobj.Symbol, len(rt.Symbols))
	for _, sym := range rt.Symbols {
		symbols[sym.Name] = sym
	}
	for _, name := range required {
		sym, ok := symbols[name]
		if !ok {
			return fmt.Errorf("runtime object missing required symbol '%s'", name)
		}
		expected, ok := RuntimeObjectSignature(name)
		if !ok || !sym.HasSignature {
			continue
		}
		if sym.ParamSlots != expected.ParamSlots ||
			sym.ReturnSlots != expected.ReturnSlots {
			return fmt.Errorf(
				"runtime object symbol '%s' signature mismatch: params=%d want=%d returns=%d want=%d",
				name,
				sym.ParamSlots,
				expected.ParamSlots,
				sym.ReturnSlots,
				expected.ReturnSlots,
			)
		}
	}
	return nil
}

func ValidateActorRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing actors runtime object",
		RequiredActorRuntimeSymbols(),
	)
}

func ValidatePrivacyBrokerRuntimeObjectV1(rt *tobj.Object) error {
	if rt == nil {
		return fmt.Errorf("missing privacy broker runtime object")
	}
	required := make(map[string]runtimeabi.Signature)
	for _, name := range runtimeabi.RequiredPrivacyBrokerSymbolsV1() {
		sig, ok := runtimeabi.PrivacyBrokerSignatureV1(name)
		if !ok {
			return fmt.Errorf("privacy broker ABI missing compiler signature for %q", name)
		}
		required[name] = sig
	}
	registryBindings := runtimeabi.RequiredPrivacyBrokerRegistryBindingsV1()
	registryBySymbol := make(map[string][32]byte, len(registryBindings))
	for _, binding := range registryBindings {
		registryBySymbol[binding.Symbol] = binding.Digest
	}
	seen := make(map[string]bool, len(required))
	seenRegistry := make(map[string]bool, len(registryBindings))
	type registryExtent struct {
		name       string
		start, end uint64
		digest     [32]byte
	}
	registryExtents := make([]registryExtent, 0, len(registryBindings))
	for _, symbol := range rt.Symbols {
		expected, requiredSymbol := required[symbol.Name]
		if requiredSymbol {
			if seen[symbol.Name] {
				return fmt.Errorf(
					"privacy broker runtime object has duplicate symbol %q",
					symbol.Name,
				)
			}
			seen[symbol.Name] = true
			if symbol.Section != tobj.SymbolSectionCodeV1 || !symbol.HasSignature ||
				symbol.ParamSlots != expected.ParamSlots ||
				symbol.ReturnSlots != expected.ReturnSlots {
				return fmt.Errorf(
					"privacy broker runtime object symbol %q does not match exact ABI (%d -> %d)",
					symbol.Name,
					expected.ParamSlots,
					expected.ReturnSlots,
				)
			}
			continue
		}

		digest, requiredRegistry := registryBySymbol[symbol.Name]
		if !requiredRegistry {
			continue
		}
		if seenRegistry[symbol.Name] {
			return fmt.Errorf(
				"privacy broker runtime object has duplicate registry digest symbol %q",
				symbol.Name,
			)
		}
		seenRegistry[symbol.Name] = true
		if symbol.Section != tobj.SymbolSectionRDataV1 || symbol.HasSignature ||
			symbol.ParamSlots != 0 || symbol.ReturnSlots != 0 ||
			symbol.HasContractDigest || symbol.HasCallABIDigest {
			return fmt.Errorf(
				"privacy broker registry digest symbol %q must be unsigned RData",
				symbol.Name,
			)
		}
		start := uint64(symbol.Offset)
		end := start + uint64(len(digest))
		if end > uint64(len(rt.RData)) {
			return fmt.Errorf(
				"privacy broker registry digest extent is out of bounds for symbol %q",
				symbol.Name,
			)
		}
		registryExtents = append(registryExtents, registryExtent{
			name: symbol.Name, start: start, end: end, digest: digest,
		})
	}
	for _, name := range runtimeabi.RequiredPrivacyBrokerSymbolsV1() {
		if !seen[name] {
			return fmt.Errorf("privacy broker runtime object missing required symbol %q", name)
		}
	}
	for _, binding := range registryBindings {
		if !seenRegistry[binding.Symbol] {
			return fmt.Errorf(
				"privacy broker runtime object missing required registry digest symbol %q",
				binding.Symbol,
			)
		}
	}
	for left := 0; left < len(registryExtents); left++ {
		for right := left + 1; right < len(registryExtents); right++ {
			a := registryExtents[left]
			b := registryExtents[right]
			if a.start < b.end && b.start < a.end {
				return fmt.Errorf(
					"privacy broker registry digest extents overlap: %q and %q",
					a.name,
					b.name,
				)
			}
		}
	}
	for _, extent := range registryExtents {
		if !bytes.Equal(rt.RData[extent.start:extent.end], extent.digest[:]) {
			return fmt.Errorf("privacy broker registry digest mismatch for symbol %q", extent.name)
		}
	}
	return nil
}

func ValidateActorLifecycleRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing actor lifecycle runtime object",
		RequiredActorLifecycleRuntimeSymbols(),
	)
}

func ValidateActorSystemReceiveRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing actor system-message runtime object",
		RequiredActorSystemReceiveRuntimeSymbols(),
	)
}

func ValidateActorTelemetryRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing actors runtime telemetry object",
		RequiredActorTelemetryRuntimeSymbols(),
	)
}

func ValidateActorStateRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing actors runtime object",
		RequiredActorStateRuntimeSymbols(),
	)
}

func ValidateDistributedActorRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing distributed actors runtime object",
		RequiredDistributedActorRuntimeSymbols(),
	)
}

func ValidateTimeRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing time runtime object",
		RequiredTimeRuntimeSymbols(),
	)
}

func ValidateFilesystemRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing filesystem runtime object",
		RequiredFilesystemRuntimeSymbols(),
	)
}

func ValidateNetRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing networking runtime object",
		RequiredNetRuntimeSymbols(),
	)
}

func ValidateNetRuntimeObjectForSymbols(rt *tobj.Object, symbols []string) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing networking runtime object",
		symbols,
	)
}

func ValidateSurfaceRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing surface runtime object",
		RequiredSurfaceRuntimeSymbols(),
	)
}

func ValidateSurfaceV2RuntimeObject(rt *tobj.Object) error {
	required := RequiredSurfaceV2RuntimeSymbols()
	if err := ValidateRuntimeObjectSymbols(
		rt,
		"missing Surface v2 runtime object",
		required,
	); err != nil {
		return err
	}
	counts := make(map[string]int, len(required))
	for _, symbol := range rt.Symbols {
		for _, name := range required {
			if symbol.Name == name {
				counts[name]++
			}
		}
	}
	for _, name := range required {
		if counts[name] != 1 {
			return fmt.Errorf("Surface v2 runtime object requires exactly one symbol '%s'", name)
		}
		for _, symbol := range rt.Symbols {
			if symbol.Name != name {
				continue
			}
			expected, ok := RuntimeObjectSignature(name)
			if !ok || !symbol.HasSignature {
				return fmt.Errorf(
					"Surface v2 runtime object symbol '%s' is missing exact signature",
					name,
				)
			}
			if symbol.ParamSlots != expected.ParamSlots ||
				symbol.ReturnSlots != expected.ReturnSlots {
				return fmt.Errorf(
					"Surface v2 runtime object symbol '%s' signature mismatch: params=%d want=%d returns=%d want=%d",
					name,
					symbol.ParamSlots,
					expected.ParamSlots,
					symbol.ReturnSlots,
					expected.ReturnSlots,
				)
			}
		}
	}
	return nil
}

func ValidateSurfaceV2RuntimeObjectForTarget(rt *tobj.Object, target string) error {
	if err := ValidateSurfaceV2RuntimeObject(rt); err != nil {
		return err
	}
	if rt.Target == "" {
		return fmt.Errorf("Surface v2 runtime object has no target")
	}
	if rt.Target != target {
		return fmt.Errorf(
			"Surface v2 runtime object target mismatch: got=%s want=%s",
			rt.Target,
			target,
		)
	}
	return nil
}

func ValidateSurfaceHostV2RuntimeObject(rt *tobj.Object) error {
	required := RequiredSurfaceHostV2RuntimeSymbols()
	if err := ValidateRuntimeObjectSymbols(rt, "missing Surface Host v2 runtime object", required); err != nil {
		return err
	}
	counts := make(map[string]int, len(required))
	for _, symbol := range rt.Symbols {
		for _, name := range required {
			if symbol.Name == name {
				counts[name]++
			}
		}
	}
	for _, name := range required {
		if counts[name] != 1 {
			return fmt.Errorf(
				"Surface Host v2 runtime object requires exactly one symbol '%s'",
				name,
			)
		}
		for _, symbol := range rt.Symbols {
			if symbol.Name != name {
				continue
			}
			expected, ok := RuntimeObjectSignature(name)
			if !ok || !symbol.HasSignature {
				return fmt.Errorf(
					"Surface Host v2 runtime object symbol '%s' is missing exact signature",
					name,
				)
			}
			if symbol.ParamSlots != expected.ParamSlots ||
				symbol.ReturnSlots != expected.ReturnSlots {
				return fmt.Errorf(
					"Surface Host v2 runtime object symbol '%s' signature mismatch",
					name,
				)
			}
		}
	}
	return nil
}

func ValidateSurfaceHostV2RuntimeObjectForTarget(rt *tobj.Object, target string) error {
	if err := ValidateSurfaceHostV2RuntimeObject(rt); err != nil {
		return err
	}
	if rt.Target == "" {
		return fmt.Errorf("Surface Host v2 runtime object has no target")
	}
	if rt.Target != target {
		return fmt.Errorf(
			"Surface Host v2 runtime object target mismatch: got=%s want=%s",
			rt.Target,
			target,
		)
	}
	return nil
}

func ValidateTypedTaskRuntimeObject(rt *tobj.Object, maxSlots int) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing typed task runtime object",
		RequiredTypedTaskRuntimeSymbols(maxSlots),
	)
}

func ValidateTaskRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing task runtime object",
		RequiredTaskRuntimeSymbols(),
	)
}

func ValidateTaskGroupRuntimeObject(rt *tobj.Object) error {
	return ValidateRuntimeObjectSymbols(
		rt,
		"missing task group runtime object",
		RequiredTaskGroupRuntimeSymbols(),
	)
}
