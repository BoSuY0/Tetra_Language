package semantics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	asyncStringViewSet10PathV4 = "examples/services/microservices/compiler_async_string_memory_pack/" +
		"lib/async_string_memory.tetra"
	asyncStringViewSet11PathV4 = "examples/services/microservices/" +
		"compiler_async_optional_generic_string_pack/lib/async_string_shapes.tetra"
	asyncStringViewMainV4 = "\nfunc main() -> Int:\n    return fallback()\n"
)

func asyncStringViewPackV4(t *testing.T, path string) *CheckedProgram {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return checkedAsyncNativeAdmissionV3(t, string(raw)+asyncStringViewMainV4, false)
}

func asyncStringViewRefusalCodeV4(t *testing.T, err error) *AsyncStringViewLifetimeRefusalV4 {
	t.Helper()
	var refusal *AsyncStringViewLifetimeRefusalV4
	if !errors.As(err, &refusal) {
		t.Fatalf("error is not a typed String-view refusal: %v", err)
	}
	return refusal
}

func TestAsyncStringViewLifetimeV4CertifiesSetsTenEleven(t *testing.T) {
	type want struct {
		id      string
		kind    runtimeabi.AsyncStringViewCarrierKindV4
		throws  bool
		readers []string
	}
	cases := []struct {
		path   string
		module string
		roots  []want
	}{
		{
			path:   asyncStringViewSet10PathV4,
			module: "lib.async_string_memory",
			roots: []want{
				{"score_local", runtimeabi.AsyncStringViewCarrierDirectV4, false,
					[]string{"out"}},
				{"score_throw_local", runtimeabi.AsyncStringViewCarrierDirectV4, true,
					[]string{"out"}},
				{"score_box_local", runtimeabi.AsyncStringViewCarrierBoxV4, false,
					[]string{"boxed"}},
			},
		},
		{
			path:   asyncStringViewSet11PathV4,
			module: "lib.async_string_shapes",
			roots: []want{
				{"score_optional_local", runtimeabi.AsyncStringViewCarrierOptionalV4, false,
					[]string{"maybe", "unwrapped"}},
				{"score_optional_throw_local", runtimeabi.AsyncStringViewCarrierOptionalV4,
					true, []string{"maybe", "unwrapped"}},
				{"score_generic_local", runtimeabi.AsyncStringViewCarrierGenericV4, false,
					[]string{"out"}},
				{"score_generic_throw_local", runtimeabi.AsyncStringViewCarrierGenericV4, true,
					[]string{"out"}},
				{"score_box_local", runtimeabi.AsyncStringViewCarrierGenericBoxV4, false,
					[]string{"boxed"}},
			},
		},
	}
	certified := 0
	for _, pack := range cases {
		checked := asyncStringViewPackV4(t, pack.path)
		for _, root := range pack.roots {
			id := pack.module + "." + root.id
			certificate, err := BuildAsyncStringViewLifetimeCertificateV4(checked, id)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			if err := ValidateAsyncStringViewLifetimeCertificateV4(checked,
				certificate); err != nil {
				t.Fatalf("%s: validate: %v", id, err)
			}
			if certificate.PredecessorRefusal != "ASYNCV3P1107" ||
				certificate.Selection != "NONE" ||
				certificate.Status != "UNSELECTED_CONTRACT" ||
				certificate.Throwing() != root.throws ||
				len(certificate.AwaitSites) != 1 {
				t.Fatalf("%s: certificate header = %+v", id, certificate)
			}
			site := certificate.AwaitSites[0]
			if site.Carrier.Kind != root.kind || site.TryAwait != root.throws ||
				(site.Error != nil) != root.throws {
				t.Fatalf("%s: site carrier = %+v", id, site)
			}
			if site.ViewKind != runtimeabi.AsyncStringViewParentRetainedV4 ||
				site.Proof.Kind != AsyncStringViewProofParentParamV4 ||
				site.Proof.Parent != "text" || site.Proof.TargetParam != 0 ||
				site.LeaseBirths != 1 || site.LeaseID != "lease:"+site.NodeID {
				t.Fatalf("%s: parent proof = %+v", id, site)
			}
			if !reflect.DeepEqual(site.RetainedChain, []string{"frame:" + id, "param:text"}) ||
				!reflect.DeepEqual(site.Readers, root.readers) {
				t.Fatalf("%s: chain %v readers %v", id, site.RetainedChain, site.Readers)
			}
			if site.Carrier.OwnedLeaves != 0 || site.Carrier.ViewLeaves != 1 {
				t.Fatalf("%s: carrier leaves = %+v", id, site.Carrier)
			}
			if (root.kind == runtimeabi.AsyncStringViewCarrierGenericV4 ||
				root.kind == runtimeabi.AsyncStringViewCarrierGenericBoxV4) !=
				reflect.DeepEqual(site.GenericArgs, []string{"str"}) {
				t.Fatalf("%s: generic args = %v", id, site.GenericArgs)
			}
			again, err := BuildAsyncStringViewLifetimeCertificateV4(checked, id)
			if err != nil || !reflect.DeepEqual(again, certificate) {
				t.Fatalf("%s: rebuild is not deterministic: %v", id, err)
			}
			certified++
		}
		_, err := BuildAsyncStringViewLifetimeCertificateV4(checked, pack.module+".relay_int")
		if refusal := asyncStringViewRefusalCodeV4(t, err); refusal.Code !=
			AsyncStringViewRefusalScalarRouteV4 {
			t.Fatalf("%s relay_int refusal = %v", pack.module, err)
		}
		for _, id := range []string{pack.module + ".fallback", pack.module + ".main"} {
			_, err := BuildAsyncStringViewLifetimeCertificateV4(checked, id)
			refusal := asyncStringViewRefusalCodeV4(t, err)
			if refusal.Code != AsyncStringViewRefusalPredecessorV4 ||
				refusal.PredecessorCode == "" {
				t.Fatalf("%s refusal = %v", id, err)
			}
		}
	}
	if certified != 8 {
		t.Fatalf("certified roots = %d, want 8", certified)
	}
	t.Logf("certified String-view roots: %d (sets 10 and 11)", certified)
}

const asyncStringViewFixtureHeadV4 = `module lib.async_string_view_fixture

enum ViewErr:
    case failed

async func pass(text: String) -> String:
    return text

func make_text(text: String) -> String:
    return text

`

func asyncStringViewFixtureV4(t *testing.T, body string) *CheckedProgram {
	t.Helper()
	source := asyncStringViewFixtureHeadV4 + body +
		"\nfunc fallback() -> Int:\n    return 1\n" + asyncStringViewMainV4
	checked, err := checkAsyncNativeAdmissionSourceV3(source, false)
	if err != nil {
		t.Fatalf("check fixture: %v\n%s", err, source)
	}
	return checked
}

func TestAsyncStringViewLifetimeV4StaticLiteralNeedsNoLease(t *testing.T) {
	checked := asyncStringViewFixtureV4(t, `async func score_static() -> Int:
    let out: String = await pass("abc")
    return out.len
`)
	id := "lib.async_string_view_fixture.score_static"
	certificate, err := BuildAsyncStringViewLifetimeCertificateV4(checked, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncStringViewLifetimeCertificateV4(checked, certificate); err != nil {
		t.Fatal(err)
	}
	site := certificate.AwaitSites[0]
	if site.ViewKind != runtimeabi.AsyncStringViewStaticV4 ||
		site.Proof.Kind != AsyncStringViewProofStaticLiteralV4 || site.LeaseID != "" ||
		site.LeaseBirths != 0 || len(site.RetainedChain) != 0 {
		t.Fatalf("static site = %+v", site)
	}
}

func TestAsyncStringViewLifetimeV4RefusesInventedOwnership(t *testing.T) {
	sources := []struct {
		name string
		code string
		body string
	}{
		{"owned_sync_call", AsyncStringViewRefusalInventedOwnerV4,
			`async func made(text: String) -> String:
    return make_text(text)

async func score(text: String) -> Int:
    let out: String = await made(text)
    return out.len
`},
		{"owned_argument", AsyncStringViewRefusalInventedOwnerV4,
			`async func score(text: String) -> Int:
    let out: String = await pass(make_text(text))
    return out.len
`},
		{"caller_local", AsyncStringViewRefusalCallerLocalV4,
			`async func score(text: String) -> Int:
    let local: String = "abc"
    let out: String = await pass(local)
    return out.len
`},
		{"mixed_provenance", AsyncStringViewRefusalMixedV4,
			`async func pick(text: String, flag: Bool) -> String:
    if flag:
        return "abc"
    return text

async func score(text: String) -> Int:
    let out: String = await pick(text, false)
    return out.len
`},
		{"nearby_frame", AsyncStringViewRefusalNearbyFrameV4,
			`async func relay(text: String) -> String:
    let inner: String = await pass(text)
    return inner

async func score(text: String) -> Int:
    let out: String = await relay(text)
    return out.len
`},
		{"reader_escape", AsyncStringViewRefusalEscapeV4,
			`async func score(text: String) -> String:
    let out: String = await pass(text)
    return out
`},
		{"reader_placement", AsyncStringViewRefusalReaderV4,
			`async func score(text: String) -> Int:
    return (await pass(text)).len
`},
	}
	refused := 0
	for _, fixture := range sources {
		source := asyncStringViewFixtureHeadV4 + fixture.body +
			"\nfunc fallback() -> Int:\n    return 1\n" + asyncStringViewMainV4
		checked, err := checkAsyncNativeAdmissionSourceV3(source, false)
		if err != nil {
			t.Fatalf("%s: check fixture: %v", fixture.name, err)
		}
		_, err = BuildAsyncStringViewLifetimeCertificateV4(checked,
			"lib.async_string_view_fixture.score")
		refusal := asyncStringViewRefusalCodeV4(t, err)
		if refusal.Code != fixture.code {
			t.Fatalf("%s: refusal = %v, want %s", fixture.name, err, fixture.code)
		}
		refused++
	}

	checked := asyncStringViewPackV4(t, asyncStringViewSet10PathV4)
	id := "lib.async_string_memory.score_local"
	base, err := BuildAsyncStringViewLifetimeCertificateV4(checked, id)
	if err != nil {
		t.Fatal(err)
	}
	clone := func() AsyncStringViewLifetimeCertificateV4 {
		raw, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		var out AsyncStringViewLifetimeCertificateV4
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	restamp := func(c *AsyncStringViewLifetimeCertificateV4) {
		digest, err := asyncStringViewLifetimeDigestV4(*c)
		if err != nil {
			t.Fatal(err)
		}
		c.Digest = digest
	}
	site := func(c *AsyncStringViewLifetimeCertificateV4) *AsyncStringViewAwaitSiteV4 {
		return &c.AwaitSites[0]
	}
	claims := []struct {
		name   string
		code   string
		mutate func(*AsyncStringViewLifetimeCertificateV4)
	}{
		{"owned_string_relabel", AsyncStringViewRefusalInventedOwnerV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Kind = "owned_string" }},
		{"caller_local_proof", AsyncStringViewRefusalCallerLocalV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Kind = "caller_local" }},
		{"raw_pointer_proof", AsyncStringViewRefusalRawPointerV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Kind = "raw_pointer" }},
		{"nearby_frame_proof", AsyncStringViewRefusalNearbyFrameV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Kind = "nearby_frame" }},
		{"matching_bytes_proof", AsyncStringViewRefusalMatchingBytesV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).Proof.Kind = "matching_bytes"
			}},
		{"unknown_proof", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Kind = "trust_me" }},
		{"static_range_substitution", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).Proof.Kind = AsyncStringViewProofStaticLiteralV4
			}},
		{"static_view_kind_on_parent", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).ViewKind = runtimeabi.AsyncStringViewStaticV4
			}},
		{"no_lease_birth", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).LeaseBirths = 0 }},
		{"two_lease_births", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).LeaseBirths = 2 }},
		{"foreign_lease", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).LeaseID = "lease:other" }},
		{"no_parent", AsyncStringViewRefusalUnprovenV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Parent = "" }},
		{"early_parent_release", AsyncStringViewRefusalEarlyReleaseV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).RetainedChain = site(c).RetainedChain[:1]
			}},
		{"frame_released_first", AsyncStringViewRefusalEarlyReleaseV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).RetainedChain = []string{"param:text", "frame:" + id}
			}},
		{"stale_parent", AsyncStringViewRefusalEarlyReleaseV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.Parent = "other" }},
		{"no_reader", AsyncStringViewRefusalReaderV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Readers = nil }},
		{"owned_leaf", AsyncStringViewRefusalCarrierV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Carrier.OwnedLeaves = 1 }},
		{"carrier_size", AsyncStringViewRefusalCarrierV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Carrier.Size = 32 }},
		{"extra_reader", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				site(c).Readers = append(site(c).Readers, "alias")
			}},
		{"target_param", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { site(c).Proof.TargetParam = 1 }},
		{"body_digest", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { c.SourceBodyDigest += "0" }},
		{"selection", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { c.Selection = "SELECTED" }},
		{"status", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { c.Status = "ADMITTED" }},
		{"carrier_contract", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) { c.CarrierContract += "0" }},
		{"predecessor", AsyncStringViewRefusalCertificateV4,
			func(c *AsyncStringViewLifetimeCertificateV4) {
				c.PredecessorRefusal = "ASYNCV3P1108"
			}},
	}
	for _, claim := range claims {
		for _, stamped := range []bool{false, true} {
			certificate := clone()
			claim.mutate(&certificate)
			if stamped {
				restamp(&certificate)
			}
			err := ValidateAsyncStringViewLifetimeCertificateV4(checked, certificate)
			want := claim.code
			if !stamped && want != AsyncStringViewRefusalCertificateV4 {
				want = AsyncStringViewRefusalCertificateV4
			}
			if refusal := asyncStringViewRefusalCodeV4(t, err); refusal.Code != want {
				t.Fatalf("%s (restamped=%v): refusal = %v, want %s",
					claim.name, stamped, err, want)
			}
			refused++
		}
	}

	set11 := asyncStringViewPackV4(t, asyncStringViewSet11PathV4)
	predecessors := []struct {
		id   string
		code string
	}{
		{"lib.async_string_shapes.id", "ASYNCV3P1001"},
		{"lib.async_string_shapes.maybe_text", "ASYNCV3P1003"},
		{"lib.async_string_shapes.fallback", "ASYNCV3P1002"},
	}
	for _, predecessor := range predecessors {
		_, err := BuildAsyncStringViewLifetimeCertificateV4(set11, predecessor.id)
		refusal := asyncStringViewRefusalCodeV4(t, err)
		if refusal.PredecessorCode != predecessor.code ||
			!strings.HasPrefix(refusal.Code, "ASYNCV4P70") {
			t.Fatalf("%s: refusal = %v (%s)", predecessor.id, err, refusal.PredecessorCode)
		}
		refused++
	}
	if _, err := BuildAsyncStringViewLifetimeCertificateV4(nil, "x"); err == nil {
		t.Fatal("nil checked program is certified")
	}
	refused++
	want := len(sources) + 2*len(claims) + len(predecessors) + 1
	if refused != want {
		t.Fatalf("refused = %d, want %d", refused, want)
	}
	t.Logf("invented ownership and lifetime mutations refused: %d/%d", refused, want)
}
