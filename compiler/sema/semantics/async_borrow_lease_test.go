package semantics

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

const asyncBorrowLeaseSetSevenPathV3 = "examples/services/microservices/" +
	"compiler_async_slice_memory_pack/lib/async_slice_memory.tetra"

const asyncBorrowLeaseSetSevenModuleV3 = "lib.async_slice_memory."

const asyncBorrowLeaseFixtureV3 = `
enum LeaseErr:
    case failed
    case lost

async func pass(bytes: borrow []u8) -> []u8
uses alloc, mem:
    return core.slice_copy_u8(bytes)

async func pass_throw(bytes: borrow []u8, fail: Int) -> []u8 throws LeaseErr
uses alloc, mem:
    if fail == 1:
        throw LeaseErr.failed
    return core.slice_copy_u8(bytes)

async func pair(a: borrow []u8, b: consume []u8) -> []u8
uses alloc, mem:
    return b

async func sink(b: consume []u8) -> Int
uses alloc, mem:
    return b[0]

async func make() -> []u8
uses alloc, mem:
    return core.make_u8(3)

async func peek(bytes: borrow []u8) -> borrow []u8
uses alloc, mem:
    return bytes

async func count(n: Int) -> Int:
    return n

async func sum_throw(bytes: borrow []u8) -> Int throws LeaseErr
uses alloc, mem:
    let out: []u8 = try await pass_throw(bytes, 0)
    return out[0]

async func relay(bytes: borrow []u8) -> []u8
uses alloc, mem:
    let out: []u8 = await pass(bytes)
    return out

async func relay_owned() -> []u8
uses alloc, mem:
    let out: []u8 = await make()
    return out

async func drop_mid() -> Int
uses alloc, mem:
    var src: []u8 = core.make_u8(3)
    let out: []u8 = await pass(src)
    drop(src)
    let again: []u8 = await pass(out)
    return again[0]

async func reassign() -> Int
uses alloc, mem:
    var src: []u8 = core.make_u8(3)
    let out: []u8 = await pass(src)
    src = core.make_u8(4)
    let more: []u8 = await pass(src)
    return out[0] + more[0] + src[0]

async func consume_after() -> Int
uses alloc, mem:
    let src: []u8 = core.make_u8(3)
    let out: []u8 = await pass(src)
    let n: Int = await sink(src)
    return n + out[0]

async func consume_in() -> Int
uses alloc, mem:
    let src: []u8 = core.make_u8(3)
    let n: Int = await sink(src)
    return n

async func scalar_only(n: Int) -> Int:
    return await count(n)

async func consume_during() -> Int
uses alloc, mem:
    var src: []u8 = core.make_u8(3)
    let out: []u8 = await pair(src, src)
    return out[0]

async func alias(bytes: borrow []u8) -> Int
uses alloc, mem:
    let view: []u8 = bytes
    let out: []u8 = await pass(view)
    return out[0]

async func use_peek(bytes: borrow []u8) -> Int
uses alloc, mem:
    let v: []u8 = await peek(bytes)
    return 1

async func looped() -> Int
uses alloc, mem:
    let src: []u8 = core.make_u8(3)
    var total: Int = 0
    var i: Int = 0
    while i < 2:
        let out: []u8 = await pass(src)
        total = total + out[0]
        i = i + 1
    return total

async func text(s: borrow String) -> Int:
    return await count(1)

func main() -> Int:
    return 0
`

func asyncBorrowLeaseSetSevenSourceV3(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, asyncBorrowLeaseSetSevenPathV3))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\nfunc main() -> Int\nuses alloc, mem:\n    return fallback()\n"
}

func asyncBorrowLeaseIDV3(t *testing.T, checked *CheckedProgram, name string) string {
	t.Helper()
	for _, fn := range checked.Funcs {
		if fn.Name == name || strings.HasSuffix(fn.Name, "."+name) {
			return fn.Name
		}
	}
	t.Fatalf("function %q not found", name)
	return ""
}

func mustAsyncBorrowLeaseV3(
	t *testing.T,
	checked *CheckedProgram,
	functionID string,
) AsyncBorrowLeaseCertificateV3 {
	t.Helper()
	certificate, err := BuildAsyncBorrowLeaseCertificateV3(checked, functionID)
	if err != nil {
		t.Fatalf("%s: %v", functionID, err)
	}
	if err := ValidateAsyncBorrowLeaseCertificateV3(checked, certificate); err != nil {
		t.Fatalf("%s: validate: %v", functionID, err)
	}
	layout, err := runtimeabi.NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		t.Fatal(err)
	}
	if certificate.Status != "UNSELECTED_CONTRACT" || certificate.Selection != "NONE" ||
		certificate.CarrierContract != layout.Digest ||
		certificate.PredecessorSchema != AsyncNativeAdmissionSchemaV3 ||
		certificate.SourceBodyDigest == "" || certificate.FunctionContractDigest == "" ||
		certificate.LogicalCallABIDigest == "" || certificate.Digest == "" {
		t.Fatalf("%s: incomplete certificate %#v", functionID, certificate)
	}
	for _, lease := range certificate.Leases {
		if lease.Births != 0 || lease.Extension != "none" ||
			lease.ResumeCheck != "same_token_generation" ||
			strings.Join(lease.Forbids, ",") != "consume,release,overwrite,result_transfer" {
			t.Fatalf("%s: lease %#v is not a checked native lease", functionID, lease)
		}
	}
	return certificate
}

func asyncBorrowLeaseRefusalOfV3(t *testing.T, err error) *AsyncBorrowLeaseRefusalV3 {
	t.Helper()
	var refusal *AsyncBorrowLeaseRefusalV3
	if !errors.As(err, &refusal) {
		t.Fatalf("error %v is not a typed lease refusal", err)
	}
	return refusal
}

func TestAsyncBorrowLeaseV3CertifiesSetSeven(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseSetSevenSourceV3(t), false)
	pass := asyncBorrowLeaseSetSevenModuleV3 + "pass"
	local := mustAsyncBorrowLeaseV3(t, checked, asyncBorrowLeaseSetSevenModuleV3+"sum_local")
	if local.Result != AsyncBorrowLeaseResultScalarV3 || local.Throwing() ||
		local.PredecessorRefusal != "ASYNCV3P1105" || len(local.AwaitSites) != 1 ||
		len(local.Leases) != 1 {
		t.Fatalf("sum_local = %#v", local)
	}
	site, lease := local.AwaitSites[0], local.Leases[0]
	if site.Target != pass || site.Result != AsyncBorrowLeaseResultOwnedU8V3 ||
		site.Join != AsyncBorrowLeaseJoinMoveV3 || strings.Join(site.LeaseIDs, ",") != lease.ID {
		t.Fatalf("sum_local site = %#v", site)
	}
	if lease.ID != "lease:0000" || lease.Kind != AsyncBorrowLeaseKindCallerFrameV3 ||
		lease.SourceID != "param:bytes" || lease.SiteID != site.NodeID ||
		lease.TargetParam != 0 || lease.Frame != "parent" || lease.TypeName != "[]u8" {
		t.Fatalf("sum_local lease = %#v", lease)
	}

	fixture := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseFixtureV3, false)
	id := func(name string) string { return asyncBorrowLeaseIDV3(t, fixture, name) }
	throwing := mustAsyncBorrowLeaseV3(t, fixture, id("sum_throw"))
	if !throwing.Throwing() || throwing.ErrorCases != 2 || len(throwing.Leases) != 1 ||
		throwing.AwaitSites[0].ErrorCases != 2 ||
		throwing.AwaitSites[0].Join != AsyncBorrowLeaseJoinMoveV3 {
		t.Fatalf("sum_throw = %#v", throwing)
	}
	relay := mustAsyncBorrowLeaseV3(t, fixture, id("relay"))
	if relay.Result != AsyncBorrowLeaseResultOwnedU8V3 || len(relay.Leases) != 1 {
		t.Fatalf("relay = %#v", relay)
	}
	owned := mustAsyncBorrowLeaseV3(t, fixture, id("relay_owned"))
	if owned.Result != AsyncBorrowLeaseResultOwnedU8V3 || len(owned.Leases) != 0 ||
		owned.AwaitSites[0].Join != AsyncBorrowLeaseJoinMoveV3 {
		t.Fatalf("relay_owned = %#v", owned)
	}
	for name, leases := range map[string]int{"drop_mid": 2, "reassign": 2, "consume_after": 1} {
		certificate := mustAsyncBorrowLeaseV3(t, fixture, id(name))
		if len(certificate.Leases) != leases {
			t.Fatalf("%s leases = %#v", name, certificate.Leases)
		}
		first := certificate.Leases[0]
		if first.Kind != AsyncBorrowLeaseKindRetainedOwnerV3 || first.SourceID != "local:src" ||
			first.Frame != "task" {
			t.Fatalf("%s first lease = %#v", name, first)
		}
	}
	mid := mustAsyncBorrowLeaseV3(t, fixture, id("drop_mid"))
	if mid.Leases[1].SourceID != "local:out" || mid.Leases[1].SiteID != mid.AwaitSites[1].NodeID {
		t.Fatalf("drop_mid second lease = %#v", mid.Leases[1])
	}
}

func TestAsyncBorrowLeaseV3RefusesOtherShapes(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseSetSevenSourceV3(t), false)
	setSeven := map[string][2]string{
		"pass":            {AsyncBorrowLeaseRefusalPredecessorV3, "ASYNCV3P1003"},
		"pass_throw":      {AsyncBorrowLeaseRefusalPredecessorV3, "ASYNCV3P1003"},
		"relay_int":       {AsyncBorrowLeaseRefusalPredecessorV3, "ASYNCV3P1003"},
		"box":             {AsyncBorrowLeaseRefusalPredecessorV3, "ASYNCV3P1003"},
		"fallback":        {AsyncBorrowLeaseRefusalPredecessorV3, ""},
		"sum_throw_local": {AsyncBorrowLeaseRefusalTypedV3, "ASYNCV3P1104"},
	}
	for name, want := range setSeven {
		id := asyncBorrowLeaseSetSevenModuleV3 + name
		_, err := BuildAsyncBorrowLeaseCertificateV3(checked, id)
		refusal := asyncBorrowLeaseRefusalOfV3(t, err)
		if refusal.Code != want[0] || (want[1] != "" && refusal.PredecessorCode != want[1]) ||
			refusal.FunctionID != id {
			t.Fatalf("%s refusal = %#v, want %v", name, refusal, want)
		}
	}

	fixture := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseFixtureV3, false)
	want := map[string]string{
		"consume_during": AsyncBorrowLeaseRefusalConsumeV3,
		"alias":          AsyncBorrowLeaseRefusalInexactSourceV3,
		"use_peek":       AsyncBorrowLeaseRefusalEscapedV3,
		"looped":         AsyncBorrowLeaseRefusalFrameV3,
		"text":           AsyncBorrowLeaseRefusalViewV3,
		"consume_in":     AsyncBorrowLeaseRefusalNoCarrierV3,
		"scalar_only":    AsyncBorrowLeaseRefusalNoCarrierV3,
		"peek":           AsyncBorrowLeaseRefusalPredecessorV3,
	}
	for name, code := range want {
		id := asyncBorrowLeaseIDV3(t, fixture, name)
		_, err := BuildAsyncBorrowLeaseCertificateV3(fixture, id)
		refusal := asyncBorrowLeaseRefusalOfV3(t, err)
		if refusal.Code != code || refusal.FunctionID != id || refusal.Error() == "" {
			t.Fatalf("%s refusal = %#v, want %s", name, refusal, code)
		}
	}

	// View, affine, pointer, collection and typed leaves of the P1 shape scan.
	leaves := map[string][2]string{
		"String":   {"borrow", AsyncBorrowLeaseRefusalViewV3},
		"str":      {"", AsyncBorrowLeaseRefusalViewV3},
		"actor":    {"", AsyncBorrowLeaseRefusalAffineV3},
		"task.i32": {"", AsyncBorrowLeaseRefusalAffineV3},
		"ptr":      {"", AsyncBorrowLeaseRefusalPointerV3},
		"Int":      {"inout", AsyncBorrowLeaseRefusalPointerV3},
		"[]Int":    {"", AsyncBorrowLeaseRefusalCollectionV3},
		"Bool":     {"", AsyncBorrowLeaseRefusalTypedV3},
	}
	for typeName, item := range leaves {
		builder := asyncBorrowLeaseBuilderV3{
			checked:    fixture,
			functionID: "leaf",
			sig: FuncSig{
				ParamNames:     []string{"bytes", "leaf"},
				ParamTypes:     []string{"[]u8", typeName},
				ParamOwnership: []string{"borrow", item[0]},
				ReturnType:     "Int",
			},
		}
		refusal := builder.scanTypes(nil)
		if refusal == nil || refusal.Code != item[1] || refusal.Subject != "function:param:1" {
			t.Fatalf("leaf %s refusal = %#v, want %s", typeName, refusal, item[1])
		}
	}
	clean := asyncBorrowLeaseBuilderV3{checked: fixture, sig: FuncSig{
		ParamTypes:     []string{"[]u8", "[]u8", "Int"},
		ParamOwnership: []string{"borrow", "consume", ""},
		ReturnType:     "[]u8",
	}}
	if refusal := clean.scanTypes(nil); refusal != nil {
		t.Fatalf("set-7 leaves refused: %#v", refusal)
	}
	generic := clean
	generic.sig.Generic = true
	if refusal := generic.scanTypes(nil); refusal == nil ||
		refusal.Code != AsyncBorrowLeaseRefusalTypedV3 {
		t.Fatalf("generic refusal = %#v", refusal)
	}
	borrowed := asyncBorrowLeaseBuilderV3{checked: fixture}
	if _, refusal := borrowed.resultKind("result", FuncSig{
		ReturnType: "[]u8", ReturnOwnership: "borrow",
	}); refusal == nil || refusal.Code != AsyncBorrowLeaseRefusalEscapedV3 {
		t.Fatalf("borrowed result refusal = %#v", refusal)
	}

	// Error types: only a checked no-payload ordinal enum is a set-7 error.
	errorTypes := &CheckedProgram{Types: map[string]*TypeInfo{
		"Ok": {Kind: TypeEnum, EnumCases: []EnumCaseInfo{
			{Name: "a"}, {Name: "b", Ordinal: 1},
		}},
		"Payload": {Kind: TypeEnum, EnumCases: []EnumCaseInfo{
			{Name: "a", PayloadTypes: []string{"Int"}},
		}},
		"Gap":   {Kind: TypeEnum, EnumCases: []EnumCaseInfo{{Name: "a", Ordinal: 2}}},
		"Empty": {Kind: TypeEnum},
		"Box":   {Kind: TypeStruct},
	}}
	errorBuilder := asyncBorrowLeaseBuilderV3{checked: errorTypes}
	if cases, refusal := errorBuilder.errorCases("throws", "Ok"); refusal != nil || cases != 2 {
		t.Fatalf("Ok error cases = %d, %#v", cases, refusal)
	}
	for _, name := range []string{"Payload", "Gap", "Empty", "Box", "Missing"} {
		if _, refusal := errorBuilder.errorCases("throws", name); refusal == nil ||
			refusal.Code != AsyncBorrowLeaseRefusalErrorTypeV3 {
			t.Fatalf("%s error refusal = %#v", name, refusal)
		}
	}
}

func TestAsyncBorrowLeaseV3ResumeRefusesStaleGeneration(t *testing.T) {
	fixture := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseFixtureV3, false)
	certificate := mustAsyncBorrowLeaseV3(t, fixture, asyncBorrowLeaseIDV3(t, fixture, "relay"))
	lease := certificate.Leases[0]
	acquired := AsyncBorrowLeaseObservationV3{
		LeaseID: lease.ID, SiteID: lease.SiteID, Token: 0x51, Generation: 7, FrameLive: true,
	}
	if err := CheckAsyncBorrowLeaseResumeV3(lease, acquired, acquired); err != nil {
		t.Fatalf("exact resume refused: %v", err)
	}
	cases := map[string]struct {
		mutate func(*AsyncBorrowLeaseV3, *AsyncBorrowLeaseObservationV3)
		code   string
	}{
		"stale_generation": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.Generation++
		}, AsyncBorrowLeaseRefusalStaleV3},
		"zero_generation": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.Generation = 0
		}, AsyncBorrowLeaseRefusalStaleV3},
		"token_changed": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.Token++
		}, AsyncBorrowLeaseRefusalTokenV3},
		"zero_token": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.Token = 0
		}, AsyncBorrowLeaseRefusalTokenV3},
		"frame_dead": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.FrameLive = false
		}, AsyncBorrowLeaseRefusalFrameV3},
		"other_site": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.SiteID = "await:9999:x"
		}, AsyncBorrowLeaseRefusalFrameV3},
		"other_lease": {func(_ *AsyncBorrowLeaseV3, o *AsyncBorrowLeaseObservationV3) {
			o.LeaseID = "lease:0001"
		}, AsyncBorrowLeaseRefusalFrameV3},
		"extended": {func(l *AsyncBorrowLeaseV3, _ *AsyncBorrowLeaseObservationV3) {
			l.Extension = "owner"
		}, AsyncBorrowLeaseRefusalFrameV3},
		"birth": {func(l *AsyncBorrowLeaseV3, _ *AsyncBorrowLeaseObservationV3) {
			l.Births = 1
		}, AsyncBorrowLeaseRefusalFrameV3},
	}
	for name, item := range cases {
		mutated, resumed := lease, acquired
		item.mutate(&mutated, &resumed)
		refusal := asyncBorrowLeaseRefusalOfV3(t,
			CheckAsyncBorrowLeaseResumeV3(mutated, acquired, resumed))
		if refusal.Code != item.code {
			t.Fatalf("%s refusal = %#v, want %s", name, refusal, item.code)
		}
	}
}

func TestAsyncBorrowLeaseV3RejectsCertificateMutation(t *testing.T) {
	fixture := checkedAsyncNativeAdmissionV3(t, asyncBorrowLeaseFixtureV3, false)
	base := mustAsyncBorrowLeaseV3(t, fixture, asyncBorrowLeaseIDV3(t, fixture, "sum_throw"))
	clone := func() AsyncBorrowLeaseCertificateV3 {
		next := base
		next.AwaitSites = append([]AsyncBorrowLeaseAwaitSiteV3(nil), base.AwaitSites...)
		next.AwaitSites[0].LeaseIDs = append([]string(nil), base.AwaitSites[0].LeaseIDs...)
		next.Leases = append([]AsyncBorrowLeaseV3(nil), base.Leases...)
		next.Leases[0].Forbids = append([]string(nil), base.Leases[0].Forbids...)
		return next
	}
	mutations := map[string]func(*AsyncBorrowLeaseCertificateV3){
		"schema":      func(c *AsyncBorrowLeaseCertificateV3) { c.Schema += "x" },
		"status":      func(c *AsyncBorrowLeaseCertificateV3) { c.Status = "SELECTED" },
		"selection":   func(c *AsyncBorrowLeaseCertificateV3) { c.Selection = "DEFAULT" },
		"carrier":     func(c *AsyncBorrowLeaseCertificateV3) { c.CarrierContract += "0" },
		"predecessor": func(c *AsyncBorrowLeaseCertificateV3) { c.PredecessorRefusal = "" },
		"body":        func(c *AsyncBorrowLeaseCertificateV3) { c.SourceBodyDigest += "0" },
		"contract":    func(c *AsyncBorrowLeaseCertificateV3) { c.FunctionContractDigest += "0" },
		"memory":      func(c *AsyncBorrowLeaseCertificateV3) { c.RequiresMemoryDomain = false },
		"abi":         func(c *AsyncBorrowLeaseCertificateV3) { c.LogicalCallABIDigest += "0" },
		"result": func(c *AsyncBorrowLeaseCertificateV3) {
			c.Result = AsyncBorrowLeaseResultOwnedU8V3
		},
		"throws":     func(c *AsyncBorrowLeaseCertificateV3) { c.Throws = "" },
		"cases":      func(c *AsyncBorrowLeaseCertificateV3) { c.ErrorCases = 1 },
		"join":       func(c *AsyncBorrowLeaseCertificateV3) { c.AwaitSites[0].Join = "copy" },
		"site_cases": func(c *AsyncBorrowLeaseCertificateV3) { c.AwaitSites[0].ErrorCases = 3 },
		"site_lease": func(c *AsyncBorrowLeaseCertificateV3) { c.AwaitSites[0].LeaseIDs = nil },
		"no_leases":  func(c *AsyncBorrowLeaseCertificateV3) { c.Leases = nil },
		"kind": func(c *AsyncBorrowLeaseCertificateV3) {
			c.Leases[0].Kind = AsyncBorrowLeaseKindRetainedOwnerV3
		},
		"frame": func(c *AsyncBorrowLeaseCertificateV3) { c.Leases[0].Frame = "task" },
		"source": func(c *AsyncBorrowLeaseCertificateV3) {
			c.Leases[0].SourceID = "local:bytes"
		},
		"param":     func(c *AsyncBorrowLeaseCertificateV3) { c.Leases[0].TargetParam = 1 },
		"extension": func(c *AsyncBorrowLeaseCertificateV3) { c.Leases[0].Extension = "owner" },
		"births":    func(c *AsyncBorrowLeaseCertificateV3) { c.Leases[0].Births = 1 },
		"forbids": func(c *AsyncBorrowLeaseCertificateV3) {
			c.Leases[0].Forbids = c.Leases[0].Forbids[:3]
		},
	}
	rejected := 0
	for name, mutate := range mutations {
		for _, restamp := range []bool{false, true} {
			mutated := clone()
			mutate(&mutated)
			if restamp {
				digest, err := asyncBorrowLeaseCertificateDigestV3(mutated)
				if err != nil {
					t.Fatal(err)
				}
				mutated.Digest = digest
			}
			if err := ValidateAsyncBorrowLeaseCertificateV3(fixture, mutated); err == nil {
				t.Fatalf("%s (restamp %v) mutation accepted", name, restamp)
			}
			rejected++
		}
	}
	digest := clone()
	digest.Digest = strings.Repeat("0", len(digest.Digest))
	if ValidateAsyncBorrowLeaseCertificateV3(fixture, digest) == nil {
		t.Fatal("digest mutation accepted")
	}
	rejected++
	if err := ValidateAsyncBorrowLeaseCertificateV3(fixture, clone()); err != nil {
		t.Fatalf("clone rejected: %v", err)
	}
	t.Logf("certificate mutations rejected=%d", rejected)
}
