package semantics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

const asyncScalarSetSixPathV4 = "examples/services/microservices/compiler_async_optional_pack/lib/" +
	"async_optionals.tetra"

const asyncScalarSetSixModuleV4 = "lib.async_optionals."

const asyncScalarGenericFixtureV4 = `
enum AsyncErr:
    case failed

struct GBox<T>:
    value: T

async func maybe_score(seed: Int) -> Int?:
    if seed == 0:
        return none
    return seed + 1

async func wrap<T>(value: T) -> GBox<T>:
    return GBox<T>(value: value)

async func ident<T>(value: T) -> T:
    return value

async func gen_wait<T>(value: T) -> T:
    let score: Int? = await maybe_score(1)
    return value

async func relay_box(value: Int) -> GBox<Int>:
    return await wrap(value)

async func relay_opt(value: Int?) -> Int?:
    return await ident(value)

async func relay_int(value: Int) -> Int throws AsyncErr:
    if value < 0:
        throw AsyncErr.failed
    return await ident(value)

async func gen_relay(value: Int?) -> Int?:
    return await gen_wait(value)

async func throwing_score(seed: Int) -> Int? throws AsyncErr:
    if seed < 0:
        throw AsyncErr.failed
    return await maybe_score(seed)

async func tried(seed: Int) -> Int throws AsyncErr:
    let score: Int? = try await throwing_score(seed)
    return 1

func main() -> Int:
    return 0
`

func asyncScalarSetSixSourceV4(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, asyncScalarSetSixPathV4))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\nfunc main() -> Int:\n    return fallback()\n"
}

func mustAsyncScalarCertificateV4(
	t *testing.T,
	checked *CheckedProgram,
	functionID string,
) AsyncScalarOutcomeCertificateV4 {
	t.Helper()
	certificate, err := BuildAsyncScalarOutcomeCertificateV4(checked, functionID)
	if err != nil {
		t.Fatalf("%s: %v", functionID, err)
	}
	if err := ValidateAsyncScalarOutcomeCertificateV4(checked, certificate); err != nil {
		t.Fatalf("%s: validate: %v", functionID, err)
	}
	if certificate.Status != "UNSELECTED_CONTRACT" || certificate.Selection != "NONE" ||
		certificate.PredecessorRefusal != "ASYNCV3P1104" ||
		certificate.CarrierContract != runtimeabi.AsyncScalarOutcomeContractDigestV4() ||
		certificate.SourceBodyDigest == "" || certificate.FunctionContractDigest == "" ||
		certificate.LogicalCallABIDigest == "" || certificate.Digest == "" {
		t.Fatalf("%s: incomplete certificate %#v", functionID, certificate)
	}
	return certificate
}

func asyncScalarShapeV4(layout runtimeabi.AsyncScalarCarrierLayoutV4) string {
	return string(layout.Kind) + "/" + layout.TypeName
}

func TestAsyncScalarOutcomeV4CertifiesSetSixShapes(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncScalarSetSixSourceV4(t), false)
	boxed := mustAsyncScalarCertificateV4(t, checked, asyncScalarSetSixModuleV4+"boxed_score")
	boxShape := "box_optional_int/" + asyncScalarSetSixModuleV4 + "Box"
	maybeScore := asyncScalarSetSixModuleV4 + "maybe_score"
	if asyncScalarShapeV4(boxed.Result) != boxShape || boxed.Result.Size != 16 ||
		boxed.Error != nil || boxed.ErrorDescriptor != strings.Repeat("0", 64) ||
		len(boxed.AwaitSites) != 1 || boxed.AwaitSites[0].Target != maybeScore ||
		asyncScalarShapeV4(boxed.AwaitSites[0].Result) != "optional_int/i32?" ||
		boxed.AwaitSites[0].Error != nil {
		t.Fatalf("boxed_score = %#v", boxed)
	}
	frame := map[string]string{}
	for _, value := range boxed.FrameValues {
		frame[value.Origin+":"+value.Name] = string(value.Kind)
	}
	if frame["param:seed"] != "int" || frame["local:value"] != "optional_int" {
		t.Fatalf("boxed_score frame = %v", frame)
	}
	throwing := mustAsyncScalarCertificateV4(t, checked, asyncScalarSetSixModuleV4+"throwing_score")
	if asyncScalarShapeV4(throwing.Result) != "optional_int/i32?" || throwing.Error == nil ||
		asyncScalarShapeV4(*throwing.Error) !=
			"error_enum/"+asyncScalarSetSixModuleV4+"AsyncErr" ||
		throwing.Error.CaseCount != 1 || throwing.Error.Size != 8 ||
		!throwing.Throwing() || len(throwing.AwaitSites) != 1 {
		t.Fatalf("throwing_score = %#v", throwing)
	}
	contract, err := throwing.CandidateContract()
	if err != nil || contract.Error == nil {
		t.Fatalf("throwing_score candidate contract = %#v, %v", contract, err)
	}
	for _, id := range []string{"maybe_score", "fallback"} {
		_, err := BuildAsyncScalarOutcomeCertificateV4(checked, asyncScalarSetSixModuleV4+id)
		var refusal *AsyncScalarOutcomeRefusalV4
		if !errors.As(err, &refusal) || refusal.Code != AsyncScalarRefusalPredecessorV4 {
			t.Fatalf("%s refusal = %v", id, err)
		}
	}

	generic := checkedAsyncNativeAdmissionV3(t, asyncScalarGenericFixtureV4, false)
	want := map[string][2]string{
		"relay_box":           {"box_int/GBox__T_i32", "box_int/GBox__T_i32"},
		"relay_opt":           {"optional_int/i32?", "generic_optional_int/i32?"},
		"relay_int":           {"int/i32", "generic_int/i32"},
		"gen_relay":           {"optional_int/i32?", "generic_optional_int/i32?"},
		"gen_wait__T_i32_3f_": {"generic_optional_int/i32?", "optional_int/i32?"},
		"tried":               {"int/i32", "optional_int/i32?"},
	}
	for id, shapes := range want {
		certificate := mustAsyncScalarCertificateV4(t, generic, id)
		if asyncScalarShapeV4(certificate.Result) != shapes[0] ||
			len(certificate.AwaitSites) != 1 ||
			asyncScalarShapeV4(certificate.AwaitSites[0].Result) != shapes[1] {
			t.Fatalf("%s = %#v", id, certificate)
		}
	}
	instance := mustAsyncScalarCertificateV4(t, generic, "gen_wait__T_i32_3f_")
	if len(instance.GenericArgs) != 1 || instance.GenericArgs[0] != "i32?" {
		t.Fatalf("generic instance args = %v", instance.GenericArgs)
	}
	tried := mustAsyncScalarCertificateV4(t, generic, "tried")
	if tried.Error == nil || tried.AwaitSites[0].Error == nil ||
		tried.AwaitSites[0].Target != "throwing_score" {
		t.Fatalf("tried = %#v", tried)
	}

	_, err = checkAsyncNativeAdmissionSourceV3(asyncScalarSetSixSourceV4(t), true)
	if err == nil ||
		!strings.Contains(err.Error(), "ASYNCV2001") {
		t.Fatalf("explicit-v2 selection changed: %v", err)
	}
}

func cloneAsyncScalarCertificateV4(
	t *testing.T,
	value AsyncScalarOutcomeCertificateV4,
) AsyncScalarOutcomeCertificateV4 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncScalarOutcomeCertificateV4
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func TestAsyncScalarOutcomeV4RejectsCertificateMutation(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncScalarSetSixSourceV4(t), false)
	base := mustAsyncScalarCertificateV4(t, checked, asyncScalarSetSixModuleV4+"throwing_score")
	if err := ValidateAsyncScalarOutcomeCertificateV4(
		checked,
		cloneAsyncScalarCertificateV4(t, base),
	); err != nil {
		t.Fatalf("clone rejected: %v", err)
	}
	mutations := map[string]func(*AsyncScalarOutcomeCertificateV4){
		"schema":    func(c *AsyncScalarOutcomeCertificateV4) { c.Schema += "x" },
		"status":    func(c *AsyncScalarOutcomeCertificateV4) { c.Status = "SELECTED" },
		"selection": func(c *AsyncScalarOutcomeCertificateV4) { c.Selection = "V4" },
		"contract":  func(c *AsyncScalarOutcomeCertificateV4) { c.CarrierContract = "x" },
		"function": func(c *AsyncScalarOutcomeCertificateV4) {
			c.FunctionID = asyncScalarSetSixModuleV4 + "boxed_score"
		},
		"predecessor": func(c *AsyncScalarOutcomeCertificateV4) {
			c.PredecessorRefusal = "ASYNCV3P1003"
		},
		"body_digest": func(c *AsyncScalarOutcomeCertificateV4) { c.SourceBodyDigest = "x" },
		"memory":      func(c *AsyncScalarOutcomeCertificateV4) { c.RequiresMemoryDomain = true },
		"logical_abi": func(c *AsyncScalarOutcomeCertificateV4) { c.LogicalCallABIDigest = "x" },
		"result_kind": func(c *AsyncScalarOutcomeCertificateV4) {
			c.Result.Kind = runtimeabi.AsyncScalarCarrierGenericOptionalIntV4
		},
		"result_offset": func(c *AsyncScalarOutcomeCertificateV4) {
			c.Result.Fields[1].Offset = 4
		},
		"error_dropped": func(c *AsyncScalarOutcomeCertificateV4) { c.Error = nil },
		"error_cases":   func(c *AsyncScalarOutcomeCertificateV4) { c.Error.CaseCount = 2 },
		"result_descriptor": func(c *AsyncScalarOutcomeCertificateV4) {
			c.ResultDescriptor = strings.Repeat("1", 64)
		},
		"error_descriptor": func(c *AsyncScalarOutcomeCertificateV4) {
			c.ErrorDescriptor = strings.Repeat("0", 64)
		},
		"frame_kind": func(c *AsyncScalarOutcomeCertificateV4) {
			c.FrameValues[0].Kind = runtimeabi.AsyncScalarCarrierBoxIntV4
		},
		"frame_dropped": func(c *AsyncScalarOutcomeCertificateV4) { c.FrameValues = nil },
		"await_result": func(c *AsyncScalarOutcomeCertificateV4) {
			c.AwaitSites[0].Result.Kind = runtimeabi.AsyncScalarCarrierIntV4
		},
		"await_target": func(c *AsyncScalarOutcomeCertificateV4) {
			c.AwaitSites[0].Target = asyncScalarSetSixModuleV4 + "boxed_score"
		},
		"await_dropped": func(c *AsyncScalarOutcomeCertificateV4) { c.AwaitSites = nil },
		"digest":        func(c *AsyncScalarOutcomeCertificateV4) { c.Digest = "x" },
	}
	for name, mutate := range mutations {
		mutated := cloneAsyncScalarCertificateV4(t, base)
		mutate(&mutated)
		if name != "digest" {
			var err error
			mutated.Digest, err = asyncScalarOutcomeCertificateDigestV4(mutated)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := ValidateAsyncScalarOutcomeCertificateV4(checked, mutated); err == nil {
			t.Fatalf("certificate mutation %s accepted", name)
		}
	}
	t.Logf("semantics certificate mutations rejected %d/%d", len(mutations), len(mutations))
}

const asyncScalarRefusalFixtureV4 = `
enum AsyncErr:
    case failed

enum PayErr:
    case bad(Int)

struct Pair:
    left: Int
    right: Int

struct Flag:
    value: Bool

async func maybe_score(seed: Int) -> Int?:
    if seed == 0:
        return none
    return seed + 1

async func plain_target(seed: Int) -> Int:
    return seed

async func plain(seed: Int) -> Int:
    return await plain_target(seed)

async func flag(seed: Int) -> Bool:
    let score: Int? = await maybe_score(seed)
    return true

async func pair(seed: Int) -> Pair:
    let score: Int? = await maybe_score(seed)
    return Pair(left: seed, right: seed)

async func flag_box(seed: Int) -> Flag:
    let score: Int? = await maybe_score(seed)
    return Flag(value: true)

async func pick(seed: Int) -> AsyncErr:
    let score: Int? = await maybe_score(seed)
    return AsyncErr.failed

async func payload(seed: Int) -> Int? throws PayErr:
    if seed < 0:
        throw PayErr.bad(seed)
    return await maybe_score(seed)

async func text(seed: Int) -> String:
    let score: Int? = await maybe_score(seed)
    return "x"

async func inspect(bytes: borrow []u8) -> Int?:
    return none

async func borrowed(bytes: borrow []u8) -> Int?:
    return await inspect(bytes)

async func gen_wait<T>(value: T) -> T:
    let score: Int? = await maybe_score(1)
    return value

async func gen_bool(value: Bool) -> Bool:
    return await gen_wait(value)

func sync_score() -> Int:
    return 1

func main() -> Int:
    return 0
`

func TestAsyncScalarOutcomeV4RefusesOtherFamilies(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncScalarRefusalFixtureV4, false)
	want := map[string][2]string{
		"missing":          {AsyncScalarRefusalPredecessorV4, "ASYNCV3P1001"},
		"sync_score":       {AsyncScalarRefusalPredecessorV4, "ASYNCV3P1002"},
		"maybe_score":      {AsyncScalarRefusalPredecessorV4, "ASYNCV3P1003"},
		"plain":            {AsyncScalarRefusalScalarRouteV4, ""},
		"flag":             {AsyncScalarRefusalShapeV4, ""},
		"pair":             {AsyncScalarRefusalShapeV4, ""},
		"flag_box":         {AsyncScalarRefusalShapeV4, ""},
		"pick":             {AsyncScalarRefusalShapeV4, ""},
		"payload":          {AsyncScalarRefusalErrorTypeV4, ""},
		"text":             {AsyncScalarRefusalViewV4, "ASYNCV3P1107"},
		"borrowed":         {AsyncScalarRefusalViewV4, "ASYNCV3P1105"},
		"gen_wait__T_bool": {AsyncScalarRefusalGenericArgV4, ""},
		"gen_bool":         {AsyncScalarRefusalShapeV4, ""},
	}
	for id, expected := range want {
		_, err := BuildAsyncScalarOutcomeCertificateV4(checked, id)
		var refusal *AsyncScalarOutcomeRefusalV4
		if !errors.As(err, &refusal) || refusal.Code != expected[0] ||
			refusal.PredecessorCode != expected[1] || refusal.FunctionID != id {
			t.Fatalf("%s refusal = %#v (%v), want %v", id, refusal, err, expected)
		}
	}
	mapped := map[string]string{
		"ASYNCV3P1003": AsyncScalarRefusalPredecessorV4,
		"ASYNCV3P1105": AsyncScalarRefusalViewV4,
		"ASYNCV3P1106": AsyncScalarRefusalOwnedV4,
		"ASYNCV3P1107": AsyncScalarRefusalViewV4,
		"ASYNCV3P1108": AsyncScalarRefusalAffineV4,
		"ASYNCV3P1109": AsyncScalarRefusalPointerV4,
		"ASYNCV3P1110": AsyncScalarRefusalPointerV4,
	}
	for code, expected := range mapped {
		refusal := asyncScalarPredecessorRefusalV4(&AsyncNativeAdmissionRefusalV3{
			Code: code, FunctionID: "f", Reason: "r",
		})
		if refusal.Code != expected || refusal.PredecessorCode != code {
			t.Fatalf("%s maps to %#v", code, refusal)
		}
	}
	classifier := asyncScalarClassifierV4{checked: checked, functionID: "f"}
	for typeName, code := range map[string]string{
		"[]u8": AsyncScalarRefusalOwnedV4,
		"Pair": AsyncScalarRefusalShapeV4,
		"bool": AsyncScalarRefusalShapeV4,
	} {
		if _, refusal := classifier.carrier("x", typeName, nil); refusal == nil ||
			refusal.Code != code {
			t.Fatalf("carrier %s refusal = %#v", typeName, refusal)
		}
	}
	if _, refusal := classifier.errorCarrier("x", "PayErr"); refusal == nil ||
		refusal.Code != AsyncScalarRefusalErrorTypeV4 {
		t.Fatalf("payload error refusal = %#v", refusal)
	}
	t.Logf("semantics refusals %d/%d, predecessor mappings %d/%d", len(want), len(want),
		len(mapped), len(mapped))
}
