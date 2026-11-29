package semantics

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const asyncNativeAdmissionFixtureV3 = `
async func step(value: Int) -> Int:
    return value

async func sink(bytes: consume []u8) -> Int
uses mem:
    return bytes.len

async func work(flag: Int) -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    if flag == 0:
        return await sink(bytes)
    drop(bytes)
    return await step(flag)

func main() -> Int:
    return 0
`

func TestAsyncNativeAdmissionCertificateV3(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncNativeAdmissionFixtureV3, false)
	certificate, err := BuildAsyncNativeAdmissionCertificateV3(checked, "work")
	if err != nil {
		t.Fatalf("BuildAsyncNativeAdmissionCertificateV3: %v", err)
	}
	if certificate.Schema != AsyncNativeAdmissionSchemaV3 ||
		certificate.SourceBodyDigest == "" ||
		certificate.FunctionContractDigest == "" ||
		certificate.LogicalCallABIDigest == "" ||
		len(certificate.AwaitSites) != 2 ||
		len(certificate.ConditionalLifecycleFacts) < 3 ||
		len(certificate.ReleaseDescriptors) == 0 {
		t.Fatalf("incomplete checked-source certificate: %#v", certificate)
	}
	for _, site := range certificate.AwaitSites {
		if site.NodeID == "" || site.Source == "" || site.CallSource == "" ||
			site.Target == "" || site.TargetSourceBodyDigest == "" ||
			site.TargetFunctionContract == "" || site.TargetLogicalCallABIDigest == "" {
			t.Fatalf("incomplete await-site fact: %#v", site)
		}
	}
	conditional := false
	for _, fact := range certificate.ConditionalLifecycleFacts {
		if fact.ID == "" || fact.SourceNodeID == "" || fact.Source == "" ||
			fact.ValueID == "" || fact.TypeName == "" || fact.DescriptorID == "" ||
			fact.Phase == "" {
			t.Fatalf("incomplete source lifecycle fact: %#v", fact)
		}
		if len(fact.GuardIDs) != 0 &&
			(fact.Kind == "birth" || fact.Kind == "consume") {
			conditional = true
		}
	}
	if !conditional {
		t.Fatalf(
			"certificate has no conditional birth/consume facts: %#v",
			certificate.ConditionalLifecycleFacts,
		)
	}
	if err := ValidateAsyncNativeAdmissionCertificateV3(checked, certificate); err != nil {
		t.Fatalf("ValidateAsyncNativeAdmissionCertificateV3: %v", err)
	}

	mutatedSource := strings.Replace(
		asyncNativeAdmissionFixtureV3,
		"core.make_u8(2)",
		"core.make_u8(3)",
		1,
	)
	mutatedChecked := checkedAsyncNativeAdmissionV3(t, mutatedSource, false)
	if err := ValidateAsyncNativeAdmissionCertificateV3(
		mutatedChecked,
		certificate,
	); err == nil || !strings.Contains(err.Error(), "checked source") {
		t.Fatalf("source-body mutation error = %v", err)
	}
}

func TestAsyncNativeAdmissionCertificateMutationMatrixV3(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncNativeAdmissionFixtureV3, false)
	original, err := BuildAsyncNativeAdmissionCertificateV3(checked, "work")
	if err != nil {
		t.Fatalf("BuildAsyncNativeAdmissionCertificateV3: %v", err)
	}
	for _, test := range []struct {
		name      string
		recompute bool
		mutate    func(*AsyncNativeAdmissionCertificateV3)
	}{
		{
			name:      "source_identity",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.SourceBodyDigest = "source-body:sha256:missing"
			},
		},
		{
			name:      "await_fact",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.AwaitSites = value.AwaitSites[1:]
			},
		},
		{
			name:      "await_fact_altered",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.AwaitSites[0].TargetSourceBodyDigest = "source-body:sha256:altered"
			},
		},
		{
			name:      "conditional_lifecycle_fact",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.ConditionalLifecycleFacts = value.ConditionalLifecycleFacts[1:]
			},
		},
		{
			name:      "conditional_lifecycle_fact_altered",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.ConditionalLifecycleFacts[0].Phase = "altered"
			},
		},
		{
			name:      "release_descriptor",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.ReleaseDescriptors = value.ReleaseDescriptors[1:]
			},
		},
		{
			name:      "release_descriptor_altered",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.ReleaseDescriptors[0].ID = "release:sha256:altered"
			},
		},
		{
			name:      "function_contract",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.FunctionContractDigest = "function-contract:sha256:altered"
			},
		},
		{
			name:      "call_abi",
			recompute: true,
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.LogicalCallABIDigest = "sha256:altered"
			},
		},
		{
			name: "digest",
			mutate: func(value *AsyncNativeAdmissionCertificateV3) {
				value.Digest = "async-admission:sha256:altered"
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			mutated := cloneAsyncNativeAdmissionV3(t, original)
			test.mutate(&mutated)
			if test.recompute {
				mutated.Digest, err = asyncNativeAdmissionDigestV3(mutated)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := ValidateAsyncNativeAdmissionCertificateV3(
				checked,
				mutated,
			); err == nil {
				t.Fatal("mutated checked-source certificate was accepted")
			}
		})
	}
}

func TestAsyncNativeAdmissionCertificateKeepsSelectionClosedV3(t *testing.T) {
	checked := checkedAsyncNativeAdmissionV3(t, asyncNativeAdmissionFixtureV3, false)
	if _, err := BuildAsyncNativeAdmissionCertificateV3(checked, "work"); err != nil {
		t.Fatalf("unselected certificate: %v", err)
	}
	_, err := checkAsyncNativeAdmissionSourceV3(
		asyncNativeAdmissionFixtureV3,
		true,
	)
	if err == nil || !strings.Contains(err.Error(), "ASYNCV2001") {
		t.Fatalf("explicit-v2 selection changed: %v", err)
	}

	borrowed := `
async func inspect(bytes: borrow []u8) -> Int:
    return bytes.len
async func work(bytes: borrow []u8) -> Int:
    return await inspect(bytes)
func main() -> Int:
    return 0
`
	borrowedChecked := checkedAsyncNativeAdmissionV3(t, borrowed, false)
	_, err = BuildAsyncNativeAdmissionCertificateV3(borrowedChecked, "work")
	var refusal *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &refusal) || refusal.Reason != AsyncNativeRefusalBorrowedU8V3 {
		t.Fatalf("borrowed []u8 refusal = %v", err)
	}
}

func checkedAsyncNativeAdmissionV3(
	t *testing.T,
	source string,
	explicit bool,
) *CheckedProgram {
	t.Helper()
	checked, err := checkAsyncNativeAdmissionSourceV3(source, explicit)
	if err != nil {
		t.Fatalf("check async native source: %v", err)
	}
	return checked
}

func checkAsyncNativeAdmissionSourceV3(
	source string,
	explicit bool,
) (*CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "async-native-v3.tetra")
	if err != nil {
		return nil, err
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
}

func cloneAsyncNativeAdmissionV3(
	t *testing.T,
	value AsyncNativeAdmissionCertificateV3,
) AsyncNativeAdmissionCertificateV3 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncNativeAdmissionCertificateV3
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}
