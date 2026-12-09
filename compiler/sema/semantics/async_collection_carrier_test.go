package semantics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	asyncCollectionLanesModuleV4  = "lib.async_slice_lanes."
	asyncCollectionShapesModuleV4 = "lib.async_slice_shapes."
)

func asyncCollectionSourceV4(t *testing.T, rel string) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "examples/services/microservices", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\nfunc main() -> Int\nuses alloc, mem:\n    return fallback()\n"
}

func asyncCollectionSetEightSourceV4(t *testing.T) string {
	return asyncCollectionSourceV4(t,
		"compiler_async_slice_lane_memory_pack/lib/async_slice_lanes.tetra")
}

func asyncCollectionSetNineSourceV4(t *testing.T) string {
	return asyncCollectionSourceV4(t,
		"compiler_async_slice_shape_pack/lib/async_slice_shapes.tetra")
}

func mustAsyncCollectionCertificateV4(
	t *testing.T,
	checked *CheckedProgram,
	id string,
) AsyncCollectionCarrierCertificateV4 {
	t.Helper()
	certificate, err := BuildAsyncCollectionCarrierCertificateV4(checked, id)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if err := ValidateAsyncCollectionCarrierCertificateV4(checked, certificate); err != nil {
		t.Fatalf("%s validate: %v", id, err)
	}
	return certificate
}

func cloneAsyncCollectionCertificateV4(
	t *testing.T,
	value AsyncCollectionCarrierCertificateV4,
) AsyncCollectionCarrierCertificateV4 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncCollectionCarrierCertificateV4
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func asyncCollectionAwaitShapeV4(site AsyncCollectionAwaitSiteV4) string {
	transfers := []string{}
	for _, argument := range site.Arguments {
		transfers = append(transfers, argument.Transfer)
	}
	return string(site.Result.Kind) + "/" + site.ResultTransfer + "/" +
		strings.Join(transfers, ",")
}

func TestAsyncCollectionCarrierV4CertifiesSetsEightNine(t *testing.T) {
	sets := []struct {
		module string
		source string
		want   map[string]string
	}{
		{asyncCollectionLanesModuleV4, asyncCollectionSetEightSourceV4(t), map[string]string{
			"sum_i32_local":       "owned_slice_i32/move_token/parent_lease",
			"sum_i32_throw_local": "owned_slice_i32/move_token/parent_lease,scalar_copy",
			"score_bool_local":    "borrowed_slice_bool/parent_lease/parent_lease",
			"sum_u16_local":       "owned_slice_u16/move_token/parent_lease",
			"sum_box_i32_local":   "box_slice_i32/move_token/parent_lease",
		}},
		{asyncCollectionShapesModuleV4, asyncCollectionSetNineSourceV4(t), map[string]string{
			"sum_optional_local":       "optional_slice_i32/move_token/move_token",
			"sum_optional_throw_local": "optional_slice_i32/move_token/move_token,scalar_copy",
			"sum_generic_local":        "generic_slice_i32/move_token/move_token",
			"sum_generic_throw_local":  "generic_slice_i32/move_token/move_token,scalar_copy",
			"sum_box_local":            "box_slice_i32/move_token/move_token",
			"sum_box_throw_local":      "box_slice_i32/move_token/move_token,scalar_copy",
			"sum_route_local":          "slice_route/move_token/move_token",
			"sum_route_throw_local":    "slice_route/move_token/move_token,scalar_copy",
		}},
	}
	certified := 0
	for _, set := range sets {
		checked := checkedAsyncNativeAdmissionV3(t, set.source, false)
		ids := []string{}
		for id, sig := range checked.FuncSigs {
			if sig.Async && !sig.Generic {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		got := map[string]string{}
		for _, id := range ids {
			certificate, err := BuildAsyncCollectionCarrierCertificateV4(checked, id)
			if err != nil {
				var refusal *AsyncCollectionCarrierRefusalV4
				if !errors.As(err, &refusal) {
					t.Fatalf("%s: untyped refusal %v", id, err)
				}
				if _, ok := set.want[strings.TrimPrefix(id, set.module)]; ok {
					t.Fatalf("%s refused: %v", id, err)
				}
				continue
			}
			err = ValidateAsyncCollectionCarrierCertificateV4(checked, certificate)
			if err != nil {
				t.Fatalf("%s validate: %v", id, err)
			}
			if certificate.PredecessorRefusal != "ASYNCV3P1106" || certificate.Births != 0 ||
				certificate.ResultClass != AsyncCollectionClassScalarV4 ||
				len(certificate.AwaitSites) != 1 || certificate.AwaitSites[0].ResultBirths != 0 {
				t.Fatalf("%s = %#v", id, certificate)
			}
			throwing := strings.Contains(id, "_throw_")
			if certificate.Throwing() != throwing ||
				(certificate.AwaitSites[0].Error != nil) != throwing {
				t.Fatalf("%s throwing = %v", id, certificate.Throwing())
			}
			name := strings.TrimPrefix(id, set.module)
			got[name] = asyncCollectionAwaitShapeV4(certificate.AwaitSites[0])
			// Set 8 copies borrowed inputs into fresh results except the []bool
			// lease; set 9 returns its one consumed argument unchanged.
			wantSource := AsyncCollectionResultArgumentPrefixV4 + "0"
			if set.module == asyncCollectionLanesModuleV4 && name != "score_bool_local" {
				wantSource = AsyncCollectionResultFreshV4
			}
			if source := certificate.AwaitSites[0].ResultSource; source != wantSource {
				t.Fatalf("%s result source = %q, want %q", id, source, wantSource)
			}
			certified++
		}
		if len(got) != len(set.want) {
			t.Fatalf("certified %v, want %v", got, set.want)
		}
		for name, shape := range set.want {
			if got[name] != shape {
				t.Fatalf("%s shape = %q, want %q", name, got[name], shape)
			}
		}
	}
	if certified != 13 {
		t.Fatalf("certified %d set-8/9 consumers, want 13", certified)
	}

	nine := checkedAsyncNativeAdmissionV3(t, asyncCollectionSetNineSourceV4(t), false)
	generic := mustAsyncCollectionCertificateV4(t, nine,
		asyncCollectionShapesModuleV4+"sum_generic_local")
	if site := generic.AwaitSites[0]; len(site.GenericArgs) != 1 ||
		site.GenericArgs[0] != "[]i32" || !strings.Contains(site.Target, "id__") {
		t.Fatalf("generic await = %#v", site)
	}
	eight := checkedAsyncNativeAdmissionV3(t, asyncCollectionSetEightSourceV4(t), false)
	flags := mustAsyncCollectionCertificateV4(t, eight,
		asyncCollectionLanesModuleV4+"score_bool_local")
	for _, value := range flags.FrameValues {
		if value.TypeName == "[]bool" && value.Origin == "local" &&
			(value.Carrier == nil || value.Carrier.Ownership != "borrow" ||
				value.Carrier.OwnedLeaves != 0 || value.Carrier.ViewLeaves != 1) {
			t.Fatalf("borrowed []bool frame value = %#v", value)
		}
	}

	for _, source := range []string{
		asyncCollectionSetEightSourceV4(t), asyncCollectionSetNineSourceV4(t),
	} {
		_, err := checkAsyncNativeAdmissionSourceV3(source, true)
		if err == nil || !strings.Contains(err.Error(), "ASYNCV2001") {
			t.Fatalf("explicit-v2 selection changed: %v", err)
		}
	}
	t.Logf("certified %d set-8/9 consumer Tasks", certified)
}

func TestAsyncCollectionCarrierV4RejectsCertificateMutation(t *testing.T) {
	nine := checkedAsyncNativeAdmissionV3(t, asyncCollectionSetNineSourceV4(t), false)
	eight := checkedAsyncNativeAdmissionV3(t, asyncCollectionSetEightSourceV4(t), false)
	type mutation func(*AsyncCollectionCarrierCertificateV4)
	bases := []struct {
		checked   *CheckedProgram
		id        string
		mutations map[string]mutation
	}{
		{nine, asyncCollectionShapesModuleV4 + "sum_route_throw_local", map[string]mutation{
			"function": func(c *AsyncCollectionCarrierCertificateV4) {
				c.FunctionID = asyncCollectionShapesModuleV4 + "sum_route_local"
			},
			"generic_args": func(c *AsyncCollectionCarrierCertificateV4) {
				c.GenericArgs = []string{"[]i32"}
			},
			"result_class": func(c *AsyncCollectionCarrierCertificateV4) {
				c.ResultClass = AsyncCollectionClassCarrierV4
			},
			"result_scalar": func(c *AsyncCollectionCarrierCertificateV4) { c.ResultScalar = nil },
			"result_carrier": func(c *AsyncCollectionCarrierCertificateV4) {
				layout := c.AwaitSites[0].Result
				c.ResultCarrier = &layout
			},
			"error_dropped": func(c *AsyncCollectionCarrierCertificateV4) { c.Error = nil },
			"error_cases":   func(c *AsyncCollectionCarrierCertificateV4) { c.Error.CaseCount = 2 },
			"await_kind": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.Kind = runtimeabi.AsyncCollectionBoxSliceI32V4
			},
			"await_offset": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.Fields[1].Offset = 4
			},
			"await_guard": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.Fields[1].Guard = ""
			},
			"await_size": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.Size = 24
			},
			"await_leaf": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.LeafName = "empty"
			},
			"await_error": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Error = nil
			},
			"await_arg_transfer": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Arguments[0].Transfer = AsyncCollectionTransferLeaseV4
			},
			"await_result_fresh": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].ResultSource = AsyncCollectionResultFreshV4
			},
			"await_arg_dropped": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Arguments = c.AwaitSites[0].Arguments[:1]
			},
			"frame_dropped": func(c *AsyncCollectionCarrierCertificateV4) {
				c.FrameValues = c.FrameValues[1:]
			},
		}},
		{eight, asyncCollectionLanesModuleV4 + "score_bool_local", map[string]mutation{
			"await_result_argument": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].ResultSource = AsyncCollectionResultArgumentPrefixV4 + "1"
			},
			"await_lease_as_move": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].ResultTransfer = AsyncCollectionTransferMoveV4
			},
			"await_owned_bool": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.Ownership = "owned"
			},
			"await_view_leaves": func(c *AsyncCollectionCarrierCertificateV4) {
				c.AwaitSites[0].Result.ViewLeaves = 0
			},
			"frame_class": func(c *AsyncCollectionCarrierCertificateV4) {
				c.FrameValues[0].Class = AsyncCollectionClassCarrierV4
			},
			"frame_elem": func(c *AsyncCollectionCarrierCertificateV4) {
				c.FrameValues[0].ElemType = "i32"
			},
			"frame_ownership": func(c *AsyncCollectionCarrierCertificateV4) {
				c.FrameValues[0].Ownership = "consume"
			},
		}},
	}
	common := map[string]mutation{
		"schema":    func(c *AsyncCollectionCarrierCertificateV4) { c.Schema += "x" },
		"status":    func(c *AsyncCollectionCarrierCertificateV4) { c.Status = "SELECTED" },
		"selection": func(c *AsyncCollectionCarrierCertificateV4) { c.Selection = "V4" },
		"contract":  func(c *AsyncCollectionCarrierCertificateV4) { c.CarrierContract = "x" },
		"predecessor": func(c *AsyncCollectionCarrierCertificateV4) {
			c.PredecessorRefusal = "ASYNCV3P1003"
		},
		"body_digest": func(c *AsyncCollectionCarrierCertificateV4) { c.SourceBodyDigest = "x" },
		"contract_digest": func(c *AsyncCollectionCarrierCertificateV4) {
			c.FunctionContractDigest = "x"
		},
		"memory": func(c *AsyncCollectionCarrierCertificateV4) {
			c.RequiresMemoryDomain = !c.RequiresMemoryDomain
		},
		"logical_abi": func(c *AsyncCollectionCarrierCertificateV4) {
			c.LogicalCallABIDigest = "x"
		},
		"births": func(c *AsyncCollectionCarrierCertificateV4) { c.Births = 1 },
		"result_births": func(c *AsyncCollectionCarrierCertificateV4) {
			c.AwaitSites[0].ResultBirths = 1
		},
		"await_target": func(c *AsyncCollectionCarrierCertificateV4) {
			c.AwaitSites[0].Target += "x"
		},
		"await_node": func(c *AsyncCollectionCarrierCertificateV4) {
			c.AwaitSites[0].NodeID += "x"
		},
		"await_contract": func(c *AsyncCollectionCarrierCertificateV4) {
			c.AwaitSites[0].TargetFunctionContract = "x"
		},
		"await_digest": func(c *AsyncCollectionCarrierCertificateV4) {
			c.AwaitSites[0].Result.Digest = "x"
		},
		"await_dropped": func(c *AsyncCollectionCarrierCertificateV4) { c.AwaitSites = nil },
		"frame_carrier": func(c *AsyncCollectionCarrierCertificateV4) {
			for index := range c.FrameValues {
				if c.FrameValues[index].Carrier != nil {
					c.FrameValues[index].Carrier.Size += 8
					return
				}
			}
		},
		"frame_added": func(c *AsyncCollectionCarrierCertificateV4) {
			c.FrameValues = append(c.FrameValues, AsyncCollectionFrameValueV4{
				Name: "extra", Origin: "local", TypeName: "i32",
				Class: AsyncCollectionClassScalarV4,
			})
		},
		"digest": func(c *AsyncCollectionCarrierCertificateV4) { c.Digest = "x" },
	}
	total := 0
	for _, base := range bases {
		certificate := mustAsyncCollectionCertificateV4(t, base.checked, base.id)
		if err := ValidateAsyncCollectionCarrierCertificateV4(
			base.checked, cloneAsyncCollectionCertificateV4(t, certificate)); err != nil {
			t.Fatalf("clone rejected: %v", err)
		}
		all := map[string]mutation{}
		for name, mutate := range common {
			all[name] = mutate
		}
		for name, mutate := range base.mutations {
			all[name] = mutate
		}
		for name, mutate := range all {
			mutated := cloneAsyncCollectionCertificateV4(t, certificate)
			mutate(&mutated)
			if name != "digest" {
				var err error
				mutated.Digest, err = asyncCollectionCertificateDigestV4(mutated)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := ValidateAsyncCollectionCarrierCertificateV4(
				base.checked, mutated); err == nil {
				t.Fatalf("%s: certificate mutation %s accepted", base.id, name)
			}
			total++
		}
	}
	t.Logf("semantics certificate mutations rejected %d/%d", total, total)
}

const asyncCollectionRefusalFixtureV4 = `
enum ShapeErr:
    case failed

enum TwoRoute:
    case left([]i32)
    case right([]i32)

struct Pair:
    left: []i32
    right: []i32

async func id<T>(value: consume T) -> T:
    return value

async func maybe_bytes(bytes: consume []u8) -> []u8?:
    let out: []u8? = bytes
    return out

async func use_bytes(bytes: consume []u8) -> Int:
    let got: []u8? = await maybe_bytes(bytes)
    return 0

async func make_pair(left: consume []i32, right: consume []i32) -> Pair:
    return Pair(left: left, right: right)

async func use_pair(left: consume []i32, right: consume []i32) -> Int:
    let pair: Pair = await make_pair(left, right)
    return pair.left[0]

async func make_two(values: consume []i32) -> TwoRoute:
    return TwoRoute.left(values)

async func use_two(values: consume []i32) -> Int:
    let route: TwoRoute = await make_two(values)
    return 0

async func use_u16_generic(values: consume []u16) -> Int:
    let out: []u16 = await id(values)
    return out[0]

async func own_flags(flags: consume []bool) -> []bool:
    return flags

async func use_flags(flags: consume []bool) -> Int:
    let out: []bool = await own_flags(flags)
    return 0

async func count(values: borrow []i32) -> Int:
    return values[0]

async func use_count(values: consume []i32) -> Int:
    return await count(values)

async func text_wait(values: consume []i32) -> Int:
    let out: []i32 = await id(values)
    let label: String = "x"
    return 0

async func relay(value: Int) -> Int:
    return await id(value)

async func inspect(bytes: borrow []u8) -> Int?:
    return none

async func borrowed(bytes: borrow []u8) -> Int?:
    return await inspect(bytes)

func sync_count() -> Int:
    return 1

func keep(values: consume []i32) -> []i32:
    return values

async func opaque(values: consume []i32) -> []i32:
    return keep(values)

async func use_opaque(values: consume []i32) -> Int:
    let out: []i32 = await opaque(values)
    return out[0]

func main() -> Int:
    return 0
`

func TestAsyncCollectionCarrierV4RefusesOtherShapes(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncCollectionRefusalFixtureV4, false)
	want := map[string][2]string{
		"missing":         {AsyncCollectionRefusalPredecessorV4, "ASYNCV3P1001"},
		"sync_count":      {AsyncCollectionRefusalPredecessorV4, "ASYNCV3P1002"},
		"maybe_bytes":     {AsyncCollectionRefusalPredecessorV4, "ASYNCV3P1003"},
		"relay":           {AsyncCollectionRefusalScalarRouteV4, ""},
		"use_bytes":       {AsyncCollectionRefusalShapeV4, ""},
		"use_pair":        {AsyncCollectionRefusalShapeV4, ""},
		"use_two":         {AsyncCollectionRefusalShapeV4, ""},
		"use_u16_generic": {AsyncCollectionRefusalGenericArgV4, ""},
		"use_flags":       {AsyncCollectionRefusalOwnershipV4, ""},
		"use_opaque":      {AsyncCollectionRefusalOwnershipV4, ""},
		"use_count":       {AsyncCollectionRefusalAwaitV4, ""},
		"text_wait":       {AsyncCollectionRefusalViewV4, "ASYNCV3P1107"},
		"borrowed":        {AsyncCollectionRefusalBorrowedU8V4, "ASYNCV3P1105"},
	}
	for id, expected := range want {
		_, err := BuildAsyncCollectionCarrierCertificateV4(checked, id)
		var refusal *AsyncCollectionCarrierRefusalV4
		if !errors.As(err, &refusal) || refusal.Code != expected[0] ||
			refusal.PredecessorCode != expected[1] || refusal.FunctionID != id {
			t.Fatalf("%s refusal = %#v (%v), want %v", id, refusal, err, expected)
		}
		if id == "use_opaque" && (!strings.HasSuffix(refusal.Subject, ":return") ||
			!strings.Contains(refusal.Reason, "one result source")) {
			t.Fatalf("use_opaque is not refused by the result-source proof: %#v", refusal)
		}
	}
	mapped := map[string]string{
		"ASYNCV3P1001": AsyncCollectionRefusalPredecessorV4,
		"ASYNCV3P1003": AsyncCollectionRefusalPredecessorV4,
		"ASYNCV3P1104": AsyncCollectionRefusalScalarRouteV4,
		"ASYNCV3P1105": AsyncCollectionRefusalBorrowedU8V4,
		"ASYNCV3P1107": AsyncCollectionRefusalViewV4,
		"ASYNCV3P1108": AsyncCollectionRefusalAffineV4,
		"ASYNCV3P1109": AsyncCollectionRefusalPointerV4,
		"ASYNCV3P1110": AsyncCollectionRefusalPointerV4,
	}
	for code, expected := range mapped {
		refusal := asyncCollectionPredecessorRefusalV4(&AsyncNativeAdmissionRefusalV3{
			Code: code, FunctionID: "f", Reason: "r",
		})
		if refusal.Code != expected || refusal.PredecessorCode != code {
			t.Fatalf("%s maps to %#v", code, refusal)
		}
	}
	classifier := asyncCollectionClassifierV4{checked: checked, functionID: "use_two"}
	for _, row := range []struct {
		typeName, ownership, code string
	}{
		{"[]u8?", "owned", AsyncCollectionRefusalShapeV4},
		{"Pair", "owned", AsyncCollectionRefusalShapeV4},
		{"TwoRoute", "owned", AsyncCollectionRefusalShapeV4},
		{"ShapeErr", "owned", AsyncCollectionRefusalShapeV4},
		{"String", "owned", AsyncCollectionRefusalShapeV4},
		{"[]bool", "owned", AsyncCollectionRefusalOwnershipV4},
		{"[]i32", "borrow", AsyncCollectionRefusalOwnershipV4},
		{"Pair", "borrow", AsyncCollectionRefusalOwnershipV4},
	} {
		_, refusal := classifier.carrier("probe", row.typeName, row.ownership, nil)
		if refusal == nil || refusal.Code != row.code {
			t.Fatalf("%s/%s refusal = %#v, want %s", row.typeName, row.ownership, refusal,
				row.code)
		}
	}
	for typeName, code := range map[string]string{
		"[]u8":  AsyncCollectionRefusalBorrowedU8V4,
		"Pair":  AsyncCollectionRefusalShapeV4,
		"[]u8?": AsyncCollectionRefusalShapeV4,
	} {
		if _, refusal := classifier.borrowedInput("probe", typeName); refusal == nil ||
			refusal.Code != code {
			t.Fatalf("borrowed %s refusal = %#v, want %s", typeName, refusal, code)
		}
	}
	t.Logf("refused %d functions, %d mapped codes, 11 classifier shapes", len(want), len(mapped))
}
