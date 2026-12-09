package semantics

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

type asyncAffineSetV4 struct {
	set    int
	path   string
	module string
}

var asyncAffineSetsV4 = []asyncAffineSetV4{
	{12, "compiler_async_resource_pack/lib/async_resources.tetra", "lib.async_resources"},
	{13, "compiler_async_resource_wrapper_pack/lib/async_wrappers.tetra", "lib.async_wrappers"},
	{14, "compiler_async_generic_resource_pack/lib/async_generics.tetra", "lib.async_generics"},
	{15, "compiler_async_throw_resource_pack/lib/async_throw_resources.tetra",
		"lib.async_throw_resources"},
	{16, "compiler_async_throw_resource_wrapper_pack/lib/async_throw_wrappers.tetra",
		"lib.async_throw_wrappers"},
	{17, "compiler_async_throw_generic_resource_pack/lib/async_throw_generics.tetra",
		"lib.async_throw_generics"},
}

func asyncAffineSetSourceV4(t *testing.T, set asyncAffineSetV4) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "examples/services/microservices", set.path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\nfunc main() -> Int\nuses alloc, capability, mem, runtime:\n" +
		"    return fallback()\n"
}

// asyncAffineOutcomesV4 builds the P8 certificate for every async function of
// the module and returns each outcome: "cert" or the refusal code.
func asyncAffineOutcomesV4(
	t *testing.T,
	checked *CheckedProgram,
	module string,
) (map[string]string, map[string]AsyncAffineHandleLifetimeCertificateV4) {
	t.Helper()
	outcomes := map[string]string{}
	certificates := map[string]AsyncAffineHandleLifetimeCertificateV4{}
	for _, fn := range checked.Funcs {
		if !fn.Async || !strings.HasPrefix(fn.Name, module+".") {
			continue
		}
		id := fn.Name
		short := strings.TrimPrefix(id, module+".")
		certificate, err := BuildAsyncAffineHandleLifetimeCertificateV4(checked, id)
		var refusal *AsyncAffineHandleLifetimeRefusalV4
		switch {
		case err == nil:
			if err := ValidateAsyncAffineHandleLifetimeCertificateV4(checked,
				certificate); err != nil {
				t.Fatalf("%s: validate: %v", id, err)
			}
			outcomes[short] = "cert"
			certificates[short] = certificate
		case errors.As(err, &refusal):
			outcomes[short] = refusal.Code + "/" + refusal.PredecessorCode
		default:
			t.Fatalf("%s: untyped error %v", id, err)
		}
	}
	return outcomes, certificates
}

func asyncAffineSortedV4(outcomes map[string]string) string {
	lines := make([]string, 0, len(outcomes))
	for name, outcome := range outcomes {
		lines = append(lines, name+"="+outcome)
	}
	sort.Strings(lines)
	return strings.Join(lines, " ")
}

func TestAsyncAffineHandleLifetimeV4CertifiesSetsTwelveToSeventeen(t *testing.T) {
	certified, awaited := 0, 0
	shapes := map[string]int{}
	for _, set := range asyncAffineSetsV4 {
		checked := checkedAsyncNativeAdmissionV3(t, asyncAffineSetSourceV4(t, set), false)
		outcomes, certificates := asyncAffineOutcomesV4(t, checked, set.module)
		t.Logf("set %d: %s", set.set, asyncAffineSortedV4(outcomes))
		throwing := set.set >= 15
		for name, certificate := range certificates {
			certified++
			if certificate.Status != "UNSELECTED_CONTRACT" || certificate.Selection != "NONE" ||
				certificate.PredecessorRefusal != "ASYNCV3P1108" ||
				certificate.CarrierContract != runtimeabi.AsyncAffineHandleContractDigestV4() ||
				certificate.SourceBodyDigest == "" || certificate.LogicalCallABIDigest == "" ||
				certificate.Throwing() != throwing {
				t.Fatalf("set %d %s: incomplete certificate %#v", set.set, name, certificate)
			}
			if throwing && (runtimeabi.ValidateAsyncAffineErrorLayoutV4(
				*certificate.Error) != nil || certificate.Error.CaseCount != 1 ||
				certificate.Error.Size != 8) {
				t.Fatalf("set %d %s: error carrier %#v", set.set, name, certificate.Error)
			}
			shapes[string(certificate.Result.Wrapper)+"/"+
				runtimeabi.AsyncAffineKindNameV4(certificate.Result.Kind)]++
			affine := certificate.AffineFrameValues()
			if len(affine) == 0 {
				t.Fatalf("set %d %s: no affine frame value", set.set, name)
			}
			for _, value := range affine {
				if value.Uses != 1 || value.Layout.Kind != certificate.Result.Kind {
					t.Fatalf("set %d %s: frame value %#v", set.set, name, value)
				}
			}
			asyncAffineCheckResultImageV4(t, certificate)
			for _, site := range certificate.AwaitSites {
				if site.Result.Kind != certificate.Result.Kind ||
					(site.Error == nil) != !throwing {
					t.Fatalf("set %d %s: await site %#v", set.set, name, site)
				}
				awaited++
			}
		}
		for name, outcome := range outcomes {
			if outcome == "cert" {
				continue
			}
			if !strings.HasPrefix(outcome, AsyncAffineRefusalPredecessorV4+"/") ||
				outcome == AsyncAffineRefusalPredecessorV4+"/ASYNCV3P1108" {
				t.Fatalf("set %d %s refused with %s, not a predecessor scalar route",
					set.set, name, outcome)
			}
		}
	}
	t.Logf("certified=%d awaited=%d shapes=%v", certified, awaited, shapes)
	if certified != 24 || awaited != 24 {
		t.Fatalf("certified = %d, awaited = %d, want 24 and 24", certified, awaited)
	}
	for _, shape := range []string{
		"optional/legacy_task_i32", "optional/actor", "optional/legacy_task_group",
		"box/legacy_task_i32", "box/actor", "box/legacy_task_group",
		"enum/legacy_task_i32", "enum/actor", "enum/legacy_task_group",
		"generic/legacy_task_i32", "generic/actor", "generic/legacy_task_group",
	} {
		if shapes[shape] == 0 {
			t.Fatalf("no certified %s carrier: %v", shape, shapes)
		}
	}
}

// asyncAffineCheckResultImageV4 encodes one live result image of the
// certificate and shows that the semantics boundary refuses kind
// substitution, a stale row, a foreign claim, and a live task spawn error.
func asyncAffineCheckResultImageV4(
	t *testing.T,
	certificate AsyncAffineHandleLifetimeCertificateV4,
) {
	t.Helper()
	layout := certificate.Result
	bits := runtimeabi.AsyncAffineHandleBitsV4{Handle: 9}
	if layout.Kind == runtimeabi.AsyncAffineKindActorV4 {
		bits = runtimeabi.AsyncAffineHandleBitsV4{SlotRoute: 1<<32 | 4, ActorGeneration: 3}
	}
	value := runtimeabi.AsyncAffineCarrierValueV4{
		Present: true,
		Ordinal: layout.PayloadOrdinal,
		Handle:  bits,
		Proof: runtimeabi.AsyncAffineProofV4{
			Kind: layout.Kind, Claim: 0x1234_5600, ClaimGeneration: 2,
		},
	}
	row := runtimeabi.AsyncAffineLegacyRowV4{
		Kind: layout.Kind, Live: true, Handle: bits, Claim: 0x1234_5600, ClaimGeneration: 2,
	}
	raw, err := runtimeabi.EncodeAsyncAffineCarrierV4(layout, value)
	if err != nil {
		t.Fatalf("%s: encode: %v", certificate.FunctionID, err)
	}
	if got, err := CheckAsyncAffineHandleResultV4(certificate, raw, &row); err != nil ||
		got != value {
		t.Fatalf("%s: result image = %+v, %v", certificate.FunctionID, got, err)
	}
	stale, foreign, substituted := row, row, row
	stale.Live = false
	foreign.Claim++
	substituted.Kind = layout.Kind%3 + 1
	for _, bad := range []*runtimeabi.AsyncAffineLegacyRowV4{nil, &stale, &foreign, &substituted} {
		if _, err := CheckAsyncAffineHandleResultV4(certificate, raw, bad); err == nil {
			t.Fatalf("%s: accepted row %+v", certificate.FunctionID, bad)
		}
	}
	kind := append([]byte(nil), raw...)
	kind[layout.ProofOffset] = byte(layout.Kind%3 + 1)
	if _, err := CheckAsyncAffineHandleResultV4(certificate, kind, &row); err == nil {
		t.Fatalf("%s: accepted proof kind substitution", certificate.FunctionID)
	}
	if layout.Kind == runtimeabi.AsyncAffineKindLegacyTaskI32V4 {
		spawnError := append([]byte(nil), raw...)
		for _, field := range layout.Fields {
			if field.Role == runtimeabi.AsyncAffineFieldTaskErrorV4 {
				spawnError[field.Offset] = 1
			}
		}
		if _, err := CheckAsyncAffineHandleResultV4(certificate, spawnError, &row); err == nil {
			t.Fatalf("%s: accepted a live task with a spawn error", certificate.FunctionID)
		}
	}
	tampered := certificate
	tampered.Result.Size += 8
	tampered.Digest, _ = asyncAffineHandleCertificateDigestV4(tampered)
	if _, err := CheckAsyncAffineHandleResultV4(tampered, raw, &row); err == nil {
		t.Fatalf("%s: accepted a tampered result layout", certificate.FunctionID)
	}
}

func asyncAffineRefusalCodeV4(t *testing.T, checked *CheckedProgram, id string) string {
	t.Helper()
	_, err := BuildAsyncAffineHandleLifetimeCertificateV4(checked, id)
	var refusal *AsyncAffineHandleLifetimeRefusalV4
	if !errors.As(err, &refusal) {
		t.Fatalf("%s: not a typed refusal: %v", id, err)
	}
	return refusal.Code
}

func TestAsyncAffineHandleLifetimeV4RefusesFullV1Substitution(t *testing.T) {
	set := asyncAffineSetsV4[0]
	source := asyncAffineSetSourceV4(t, set)
	id := func(name string) string { return set.module + "." + name }
	substitutions := []struct {
		name   string
		target string
		mutate func(*CheckedProgram)
	}{
		{"task.i32 as full-v1 Task", "relay_task", func(checked *CheckedProgram) {
			checked.Types["task.i32"] = opaqueActorTaskTypeInfoV1("task.i32", "Task",
				[]string{"i32"})
		}},
		{"actor as typed ActorRef", "relay_actor", func(checked *CheckedProgram) {
			checked.Types["actor"] = opaqueActorTaskTypeInfoV1("actor", "ActorRef",
				[]string{"i32"})
		}},
		{"task.group as TaskScope", "relay_group", func(checked *CheckedProgram) {
			checked.Types["task.group"] = opaqueActorTaskTypeInfoV1("task.group", "TaskScope",
				nil)
		}},
		{"Task<i32> result", "relay_task", func(checked *CheckedProgram) {
			checked.Types["Task<i32>"] = opaqueActorTaskTypeInfoV1("Task<i32>", "Task",
				[]string{"i32"})
			sig := checked.FuncSigs[id("relay_task")]
			sig.ReturnType = "Task<i32>"
			checked.FuncSigs[id("relay_task")] = sig
		}},
		{"TaskScope parameter", "relay_group", func(checked *CheckedProgram) {
			checked.Types["TaskScope"] = opaqueActorTaskTypeInfoV1("TaskScope", "TaskScope",
				nil)
			sig := checked.FuncSigs[id("relay_group")]
			sig.ParamTypes = append([]string(nil), sig.ParamTypes...)
			sig.ParamTypes[0] = "TaskScope"
			checked.FuncSigs[id("relay_group")] = sig
		}},
		{"scope-subordinate legacy task", "relay_task", func(checked *CheckedProgram) {
			info := *checked.Types["task.i32"]
			info.ScopeSubordinate = true
			checked.Types["task.i32"] = &info
		}},
	}
	for _, substitution := range substitutions {
		checked := checkedAsyncNativeAdmissionV3(t, source, false)
		if _, err := BuildAsyncAffineHandleLifetimeCertificateV4(checked,
			id(substitution.target)); err != nil {
			t.Fatalf("%s: unmutated source refused: %v", substitution.name, err)
		}
		substitution.mutate(checked)
		code := asyncAffineRefusalCodeV4(t, checked, id(substitution.target))
		if code != AsyncAffineRefusalFullV1V4 {
			t.Fatalf("%s: refusal %s, want %s", substitution.name, code,
				AsyncAffineRefusalFullV1V4)
		}
	}
	layout := []struct {
		name   string
		mutate func(*CheckedProgram)
	}{
		{"affine-marked task.i32", func(checked *CheckedProgram) {
			info := *checked.Types["task.i32"]
			info.Affine = true
			checked.Types["task.i32"] = &info
		}},
		{"three-slot task.i32", func(checked *CheckedProgram) {
			info := *checked.Types["task.i32"]
			info.SlotCount = 3
			checked.Types["task.i32"] = &info
		}},
		{"two-slot optional", func(checked *CheckedProgram) {
			info := *checked.Types["task.i32?"]
			info.SlotCount = 2
			checked.Types["task.i32?"] = &info
		}},
	}
	for _, mutation := range layout {
		checked := checkedAsyncNativeAdmissionV3(t, source, false)
		mutation.mutate(checked)
		if code := asyncAffineRefusalCodeV4(t, checked, id("relay_task")); code !=
			AsyncAffineRefusalLayoutV4 {
			t.Fatalf("%s: refusal %s, want %s", mutation.name, code, AsyncAffineRefusalLayoutV4)
		}
	}
	copied := `
async func leaf(handle: task.i32) -> task.i32?:
    let out: task.i32? = handle
    return out

async func duplicate(handle: task.i32) -> task.i32?:
    let first: task.i32? = await leaf(handle)
    let second: task.i32? = await leaf(handle)
    return first

async func scalar(seed: Int) -> Int:
    return seed

func main() -> Int:
    return 0
`
	checked := checkedAsyncNativeAdmissionV3(t, copied, false)
	module := ""
	for _, fn := range checked.Funcs {
		if strings.HasSuffix(fn.Name, "duplicate") {
			module = strings.TrimSuffix(fn.Name, "duplicate")
		}
	}
	if code := asyncAffineRefusalCodeV4(t, checked, module+"duplicate"); code !=
		AsyncAffineRefusalCopiedClaimV4 {
		t.Fatalf("duplicate: refusal %s, want %s", code, AsyncAffineRefusalCopiedClaimV4)
	}
	if code := asyncAffineRefusalCodeV4(t, checked, module+"scalar"); code !=
		AsyncAffineRefusalPredecessorV4 {
		t.Fatalf("scalar: refusal %s, want %s", code, AsyncAffineRefusalPredecessorV4)
	}
	original := checkedAsyncNativeAdmissionV3(t, source, false)
	certificate, err := BuildAsyncAffineHandleLifetimeCertificateV4(original, id("relay_task"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tamper := range []func(*AsyncAffineHandleLifetimeCertificateV4){
		func(c *AsyncAffineHandleLifetimeCertificateV4) { c.Selection = "SELECTED" },
		func(c *AsyncAffineHandleLifetimeCertificateV4) { c.PredecessorRefusal = "ASYNCV3P1104" },
		func(c *AsyncAffineHandleLifetimeCertificateV4) { c.FrameValues[0].Uses = 2 },
		func(c *AsyncAffineHandleLifetimeCertificateV4) {
			c.Result.Kind = runtimeabi.AsyncAffineKindActorV4
		},
		func(c *AsyncAffineHandleLifetimeCertificateV4) { c.ResultDescriptor = "00" },
	} {
		mutated := certificate
		mutated.FrameValues = append([]AsyncAffineFrameValueV4(nil), certificate.FrameValues...)
		tamper(&mutated)
		for _, restamp := range []bool{false, true} {
			if restamp {
				mutated.Digest, _ = asyncAffineHandleCertificateDigestV4(mutated)
			}
			if ValidateAsyncAffineHandleLifetimeCertificateV4(original, mutated) == nil {
				t.Fatalf("validated tampered certificate %#v", mutated)
			}
		}
	}
}
