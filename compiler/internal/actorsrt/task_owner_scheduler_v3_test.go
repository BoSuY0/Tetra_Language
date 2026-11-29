package actorsrt

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	buildactors "tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func taskOwnerCatalogsTestV3(
	t *testing.T,
) (*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	read := func(spec runtimeabi.ActorTaskMemoryIdentitySourceSpecV2) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		tag := regexp.MustCompile(
			"<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + regexp.QuoteMeta(
				spec.SourceEntryID,
			) + "\npayload_sha256=([0-9a-f]{64})\n-->\n",
		)
		match := tag.FindAllStringSubmatchIndex(text, -1)
		if len(match) != 1 || !strings.HasSuffix(text[:match[0][0]], "```\n") {
			t.Fatal("authored identity tag is absent")
		}
		end := match[0][0] - 4
		start := strings.LastIndex(text[:end], "```text\n")
		if start < 0 {
			t.Fatal("authored identity body is absent")
		}
		body := text[start+8 : end]
		digest := sha256.Sum256([]byte(body))
		if len(body) != spec.PreimageBytes || hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 {
			t.Fatal("authored identity body changed")
		}
		return body
	}
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		sources = append(sources, runtimeabi.ActorTaskMemoryIdentitySourceV2{
			ID: spec.ID, AuthoredPreimage: read(spec),
		})
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		parents = append(parents, runtimeabi.MemoryActorChildBindingSourceV2{
			Schema: spec.Schema, AuthoredPreimage: read(spec),
		})
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func taskOwnerCheckedTestV3(t *testing.T) *semantics.CheckedProgram {
	t.Helper()
	source := "func worker() -> []u8\nuses alloc, mem:\n" +
		"    return core.make_u8(3)\n\n" +
		"func main() -> Int:\n    return 0\n"
	file, err := frontend.ParseFile([]byte(source), "task-owner-scheduler-v3.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestTaskOwnerSchedulerV3ClosedObjectSet(t *testing.T) {
	identity, bindings := taskOwnerCatalogsTestV3(t)
	checked := taskOwnerCheckedTestV3(t)
	inputs, err := buildactors.BuildTaskOwnerConstructorInputsV3(
		checked,
		"worker",
		identity,
		bindings,
	)
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := BuildTaskOwnerSchedulerV3(inputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(scheduler.Data) != runtimeabi.TaskOwnerNativeStateBytesV3 ||
		len(scheduler.RData) < 4096 || len(scheduler.Code) == 0 {
		t.Fatal("scheduler object geometry differs")
	}
	sites, err := TaskOwnerSchedulerPrivateSitesV3(scheduler)
	if err != nil {
		t.Fatal(err)
	}
	if sites.LocatorDisplacement == 0 || sites.SourceRegistryDisplacement == 0 ||
		sites.OwnerCallDisplacement == 0 ||
		sites.OwnerReturnOffset != sites.OwnerCallDisplacement+4 {
		t.Fatal("scheduler private site inventory differs")
	}
	constructor, err := buildactors.BuildTaskOwnerConstructorV3(inputs, scheduler)
	if err != nil {
		t.Fatal(err)
	}
	if err := constructor.VerifyReplayV3(checked, identity, bindings); err != nil {
		t.Fatal(err)
	}
	private := constructor.PrivateBindingSitesV3()
	if len(private) < 5 {
		t.Fatalf("private site count = %d, want complete lifecycle inventory", len(private))
	}
	locatorCount, gateCount, providerBSSCount, sourceRegistryCount := 0, 0, 0, 0
	for _, site := range private {
		switch site.Kind {
		case runtimeabi.TaskOwnerPrivateLocatorV3:
			locatorCount++
		case runtimeabi.TaskOwnerPrivateReturnGateV3:
			gateCount++
		case runtimeabi.TaskOwnerPrivateProviderBSSV3:
			providerBSSCount++
		case runtimeabi.TaskOwnerPrivateSourceRegistryV4:
			sourceRegistryCount++
		}
	}
	if locatorCount != 3 || gateCount != 1 || providerBSSCount == 0 ||
		sourceRegistryCount != 1 {
		t.Fatalf(
			"private site roles = locator:%d gate:%d provider-bss:%d source-registry:%d",
			locatorCount,
			gateCount,
			providerBSSCount,
			sourceRegistryCount,
		)
	}
	inventory, err := constructor.ClosedInventoryV3()
	if err != nil || inventory.DigestV3() == ([32]byte{}) {
		t.Fatalf("closed inventory is absent: %v", err)
	}
	set := constructor.ObjectSetV3()
	var provider buildactors.TaskOwnerClosedObjectV3
	firstRole := runtimeabi.TaskOwnerObjectMemoryProviderV3
	roleLimit := runtimeabi.TaskOwnerObjectRoleLimitV3
	for role := firstRole; role < roleLimit; role++ {
		closed, ok := inventory.ObjectV3(role)
		if !ok || closed.IdentityV3().Role != role ||
			closed.IdentityV3().Digest != set.ObjectDigestV3(role) ||
			len(closed.CanonicalBytesV3()) == 0 {
			t.Fatalf("closed role %d inventory differs", role)
		}
		wire := closed.CanonicalBytesV3()
		wire[0] ^= 1
		if closed.CanonicalBytesV3()[0] == wire[0] {
			t.Fatalf("closed role %d exposes mutable bytes", role)
		}
		if role == runtimeabi.TaskOwnerObjectMemoryProviderV3 {
			provider = closed
		}
	}
	if len(inventory.EdgesV3()) != len(constructor.EdgesV3()) ||
		len(inventory.PrivateBindingsV3()) != len(private) {
		t.Fatal("closed inventory lost an edge")
	}
	taskOwnerAssertProviderInventoryV3(t, provider)
	taskOwnerAssertRootRelocationsV3(
		t,
		inventory,
		runtimeabi.TaskOwnerObjectPrivateQueryV3,
		1,
	)
	taskOwnerAssertRootRelocationsV3(
		t,
		inventory,
		runtimeabi.TaskOwnerObjectMaintenanceV3,
		len(runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()),
	)
	taskOwnerAssertPrivateInventoryV3(t, inventory)
	taskOwnerAssertInventoryCopiesV3(t, inventory)
}

func taskOwnerAssertProviderInventoryV3(
	t *testing.T,
	provider buildactors.TaskOwnerClosedObjectV3,
) {
	t.Helper()
	identity := provider.IdentityV3()
	symbols := provider.SymbolsV3()
	relocations := provider.RelocationsV3()
	rootOffset, rootCount := uint32(0), 0
	ledgerCount := 0
	children := make(map[string]int)
	childCodeStart := ^uint32(0)
	for _, symbol := range symbols {
		switch symbol.Name {
		case runtimeabi.MemoryActorChildRootSlotV1Symbol:
			rootCount++
			rootOffset = symbol.Offset
			if symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset+8 > identity.Geometry.DataBytes {
				t.Fatal("provider root slot geometry differs")
			}
		case runtimeabi.TaskOwnerChildLedgerV3Symbol:
			ledgerCount++
			if symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset%64 != 0 ||
				symbol.Offset+runtimeabi.MemoryActorChildLedgerBytesV1 > identity.Geometry.DataBytes {
				t.Fatal("provider child ledger geometry differs")
			}
		}
		for _, contract := range runtimeabi.MemoryActorChildPrivateSymbolsV1() {
			if symbol.Name != contract.Name {
				continue
			}
			children[symbol.Name]++
			if symbol.Offset < childCodeStart {
				childCodeStart = symbol.Offset
			}
			if symbol.Section != tobj.SymbolSectionCodeV1 || !symbol.HasSignature ||
				symbol.ParamSlots != contract.ParamSlots || symbol.ReturnSlots != contract.ReturnSlots ||
				!symbol.HasContractDigest || symbol.ContractDigest != contract.Digest ||
				!symbol.HasCallABIDigest || symbol.CallABIDigest == ([32]byte{}) {
				t.Fatalf("provider child endpoint %q differs", symbol.Name)
			}
		}
	}
	if rootCount != 1 || ledgerCount != 1 ||
		len(children) != len(runtimeabi.MemoryActorChildPrivateSymbolsV1()) {
		t.Fatal("provider named storage or child endpoint cardinality differs")
	}
	for _, contract := range runtimeabi.MemoryActorChildPrivateSymbolsV1() {
		if children[contract.Name] != 1 {
			t.Fatalf("provider child endpoint %q cardinality differs", contract.Name)
		}
	}
	root, ledger, lifecycle, hash, rootPointer := 0, 0, 0, 0, 0
	for _, relocation := range relocations {
		switch {
		case relocation.Kind == tobj.RelocDataDataAbs64 && relocation.At == rootOffset &&
			relocation.Name == "" && relocation.Addend == 0:
			rootPointer++
		case relocation.At >= childCodeStart && relocation.Kind == tobj.RelocDataDisp32 &&
			relocation.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol && relocation.Addend == 0:
			root++
		case relocation.At >= childCodeStart && relocation.Kind == tobj.RelocDataDisp32 &&
			relocation.Name == runtimeabi.TaskOwnerChildLedgerV3Symbol && relocation.Addend == 0:
			ledger++
		case relocation.At >= childCodeStart && relocation.Kind == tobj.RelocBSSDisp32 &&
			relocation.Name == "" &&
			relocation.Addend == 0:
			lifecycle++
		case relocation.At >= childCodeStart && relocation.Kind == tobj.RelocCallRel32 &&
			relocation.Name == "__tetra_memrt_sha256_v1" && relocation.Addend == 0:
			hash++
		}
	}
	if rootPointer != 1 || root != 7 || ledger != 7 || lifecycle != 16 || hash != 2 {
		t.Fatalf(
			"provider relocation cardinality = pointer:%d root:%d ledger:%d bss:%d sha:%d",
			rootPointer,
			root,
			ledger,
			lifecycle,
			hash,
		)
	}
}

func taskOwnerAssertRootRelocationsV3(
	t *testing.T,
	inventory buildactors.TaskOwnerClosedInventoryV3,
	role runtimeabi.TaskOwnerObjectRoleV3,
	want int,
) {
	t.Helper()
	closed, ok := inventory.ObjectV3(role)
	if !ok {
		t.Fatalf("closed role %d is absent", role)
	}
	count := 0
	for _, relocation := range closed.RelocationsV3() {
		if relocation.Kind == tobj.RelocDataDisp32 &&
			relocation.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol &&
			relocation.Addend == 0 {
			count++
		}
	}
	if count != want {
		t.Fatalf("closed role %d root relocations = %d, want %d", role, count, want)
	}
}

func taskOwnerAssertPrivateInventoryV3(
	t *testing.T,
	inventory buildactors.TaskOwnerClosedInventoryV3,
) {
	t.Helper()
	provider, ok := inventory.ObjectV3(runtimeabi.TaskOwnerObjectMemoryProviderV3)
	if !ok {
		t.Fatal("closed provider is absent")
	}
	owner, ok := inventory.ObjectV3(runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3)
	if !ok {
		t.Fatal("closed owner extension is absent")
	}
	ownerObject, err := tobj.ParseObject(owner.CanonicalBytesV3())
	if err != nil {
		t.Fatal(err)
	}
	providerBSS := 0
	for _, site := range inventory.PrivateBindingsV3() {
		if site.Kind != runtimeabi.TaskOwnerPrivateProviderBSSV3 {
			continue
		}
		providerBSS++
		if site.SourceRole != runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3 ||
			site.TargetRole != runtimeabi.TaskOwnerObjectMemoryProviderV3 ||
			site.SourceObjectDigest != owner.IdentityV3().Digest ||
			site.TargetObjectDigest != provider.IdentityV3().Digest ||
			site.TargetOffset >= provider.IdentityV3().Geometry.BSSBytes ||
			site.SourceOffset < 3 || int(site.SourceOffset)+4 > len(ownerObject.Code) ||
			ownerObject.Code[site.SourceOffset-2] != 0x8d ||
			ownerObject.Code[site.SourceOffset-3]&0xf8 != 0x48 {
			t.Fatal("provider BSS private binding differs")
		}
		for _, relocation := range owner.RelocationsV3() {
			if relocation.At == site.SourceOffset {
				t.Fatal("provider BSS private binding became an ordinary relocation")
			}
		}
	}
	if providerBSS == 0 || owner.IdentityV3().Geometry.BSSBytes != 0 {
		t.Fatal("provider BSS private inventory is absent")
	}
}

func taskOwnerAssertInventoryCopiesV3(
	t *testing.T,
	inventory buildactors.TaskOwnerClosedInventoryV3,
) {
	t.Helper()
	provider, ok := inventory.ObjectV3(runtimeabi.TaskOwnerObjectMemoryProviderV3)
	if !ok {
		t.Fatal("closed provider is absent")
	}
	symbols := provider.SymbolsV3()
	relocations := provider.RelocationsV3()
	edges := inventory.EdgesV3()
	private := inventory.PrivateBindingsV3()
	if len(symbols) == 0 || len(relocations) == 0 || len(edges) == 0 || len(private) == 0 {
		t.Fatal("closed inventory is incomplete")
	}
	wantSymbol := symbols[0].Name
	wantRelocation := relocations[0]
	wantEdge := edges[0]
	wantPrivate := private[0]
	symbols[0].Name += "_mutated"
	relocations[0].At++
	edges[0].Target += "_mutated"
	private[0].TargetModule += "_mutated"
	if provider.SymbolsV3()[0].Name != wantSymbol ||
		provider.RelocationsV3()[0] != wantRelocation ||
		inventory.EdgesV3()[0] != wantEdge ||
		inventory.PrivateBindingsV3()[0] != wantPrivate {
		t.Fatal("closed inventory exposes mutable metadata")
	}
}

func TestTaskOwnerSchedulerV3ManifestMutationRefused(t *testing.T) {
	identity, bindings := taskOwnerCatalogsTestV3(t)
	inputs, err := buildactors.BuildTaskOwnerConstructorInputsV3(
		taskOwnerCheckedTestV3(t),
		"worker",
		identity,
		bindings,
	)
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := BuildTaskOwnerSchedulerV3(inputs)
	if err != nil {
		t.Fatal(err)
	}
	scheduler.RData[runtimeabi.TaskOwnerSchedulerManifestOffsetV3] ^= 1
	if _, err := buildactors.BuildTaskOwnerConstructorV3(inputs, scheduler); err == nil {
		t.Fatal("mutated scheduler manifest was accepted")
	}
}
