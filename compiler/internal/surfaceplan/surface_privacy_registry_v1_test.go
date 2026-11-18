package surfaceplan

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics/policy"
)

func TestSurfacePrivacyRegistryMaterializesExactDescriptorsAndContextV1(t *testing.T) {
	registry, err := NewSurfacePrivacyRegistryWithEntropyV1(
		1,
		surfacePrivacyTemplatesForTestV1(2),
		func(out []byte) error {
			copy(out, []byte("0123456789abcdef"))
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if registry.EntryCountV1() != 2 ||
		registry.TemplateTableDigestV1() == ([32]byte{}) {
		t.Fatalf("registry header = %#v", registry)
	}
	seen := map[[32]byte]bool{}
	for ordinal := uint32(0); ordinal < registry.EntryCountV1(); ordinal++ {
		entry, ok := registry.EntryV1(ordinal)
		if !ok || entry.Ordinal != ordinal ||
			entry.DescriptorHandle != uint64(1)<<32|uint64(ordinal+1) ||
			entry.Template.Ordinal != ordinal ||
			entry.TemplateDigest != entry.Template.TemplateDigest ||
			entry.ProvenanceDigest == ([32]byte{}) ||
			entry.DescriptorDigest == ([32]byte{}) || seen[entry.DescriptorDigest] {
			t.Fatalf("registry entry %d = %#v", ordinal, entry)
		}
		seen[entry.DescriptorDigest] = true
		descriptor, parseErr := policy.ParsePrivacyDescriptorV1(entry.DescriptorBytes[:])
		if parseErr != nil || string(descriptor.SubjectID[:]) != "0123456789abcdef" ||
			descriptor.ProvenanceDigest != entry.ProvenanceDigest {
			t.Fatalf("descriptor %d = %#v, %v", ordinal, descriptor, parseErr)
		}
		hash := sha256.New()
		hash.Write([]byte("tetra.privacy.descriptor.v1\x00"))
		hash.Write(entry.DescriptorBytes[:])
		var want [32]byte
		copy(want[:], hash.Sum(nil))
		if entry.DescriptorDigest != want {
			t.Fatalf("descriptor digest %d mismatch", ordinal)
		}
		context, contextErr := registry.CallContextV1(ordinal)
		if contextErr != nil || callabi.ValidatePrivacyCallContextV1(context) != nil ||
			digestFromPrivacyContextV1(context) != entry.DescriptorDigest {
			t.Fatalf("context %d = %#v, %v", ordinal, context, contextErr)
		}
	}
	if _, ok := registry.EntryV1(2); ok {
		t.Fatal("unassigned registry row resolved")
	}
}

func TestSurfacePrivacyRegistryRejectsEntropyAndTemplateLimitV1(t *testing.T) {
	tests := []struct {
		name    string
		count   int
		entropy SurfacePrivacyEntropyV1
		want    string
	}{
		{"missing entropy", 1, nil, "PRIVACY_ENTROPY"},
		{"entropy failure", 1, func([]byte) error { return errors.New("offline") }, "PRIVACY_ENTROPY"},
		{"zero entropy", 1, func([]byte) error { return nil }, "PRIVACY_ENTROPY"},
		{"fifteenth template", 15, func(out []byte) error { out[0] = 1; return nil }, "TETRA2705"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewSurfacePrivacyRegistryWithEntropyV1(
				1,
				surfacePrivacyTemplatesForTestV1(test.count),
				test.entropy,
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSurfaceTextPrivacyResolverAuthenticatesBindingAndLeavesFailuresZeroV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	root, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	context0, err := registry.CallContextV1(0)
	if err != nil {
		t.Fatal(err)
	}
	context1, err := registry.CallContextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	const surfaceHandle = uint64(0x100000001)
	if err := root.BindSurfacePrivacyV1(surfaceHandle, 1, context0); err != nil {
		t.Fatal(err)
	}
	digest0 := digestFromPrivacyContextV1(context0)
	out, status := root.ResolveSurfaceTextPrivacyV1(
		digest0,
		surfaceHandle,
		runtimeabi.SurfacePrivacyResolveOpenV1,
	)
	if status != runtimeabi.SurfacePrivacyResolveOKV1 ||
		out.Version != 1 || out.Bytes != runtimeabi.SurfacePrivacyResolverOutputBytesV1 ||
		out.DescriptorHandle != context0.DescriptorHandle ||
		out.RegistryHandle != SurfaceRegistryHandleV1 ||
		out.RegistryGeneration != 1 || out.Ordinal != 0 || out.OwnerHandle != 1 ||
		out.OwnerGeneration == 0 || out.RootGeneration != 1 ||
		out.TextDomain == 0 || out.TextAuthority == 0 || out.DescriptorDigest != digest0 ||
		out.Reserved0 != 0 || out.Reserved1 != ([16]byte{}) {
		t.Fatalf("OPEN resolve = %#v status=%d", out, status)
	}
	if use, useStatus := root.ResolveSurfaceTextPrivacyV1(
		digest0,
		0,
		runtimeabi.SurfacePrivacyResolveUseV1,
	); useStatus != runtimeabi.SurfacePrivacyResolveOKV1 || use != out {
		t.Fatalf("USE resolve = %#v status=%d", use, useStatus)
	}
	const (
		open    = runtimeabi.SurfacePrivacyResolveOpenV1
		use     = runtimeabi.SurfacePrivacyResolveUseV1
		invalid = runtimeabi.SurfacePrivacyResolveInvalidArgumentV1
	)
	failures := []struct {
		digest [32]byte
		handle uint64
		kind   runtimeabi.SurfacePrivacyResolveKindV1
		status runtimeabi.SurfacePrivacyResolveStatusV1
	}{
		{
			[32]byte{}, surfaceHandle,
			open, invalid,
		},
		{digest0, 0, open, invalid},
		{digest0, surfaceHandle, use, invalid},
		{
			digest0, surfaceHandle + 1,
			open, runtimeabi.SurfacePrivacyResolveStaleIdentityV1,
		},
		{
			digestFromPrivacyContextV1(context1), surfaceHandle,
			open, runtimeabi.SurfacePrivacyResolveDeniedV1,
		},
		{digest0, 0, runtimeabi.SurfacePrivacyResolveKindV1(99), invalid},
	}
	for index, failure := range failures {
		failed, got := root.ResolveSurfaceTextPrivacyV1(
			failure.digest,
			failure.handle,
			failure.kind,
		)
		if got != failure.status || failed != (runtimeabi.SurfacePrivacyResolverOutputV1{}) {
			t.Fatalf("failure %d = %#v status=%d, want zero/%d", index, failed, got, failure.status)
		}
	}
	if err := root.UnbindSurfacePrivacyV1(surfaceHandle, 2); err == nil {
		t.Fatal("accepted stale Surface generation")
	}
	if err := root.UnbindSurfacePrivacyV1(surfaceHandle, 1); err != nil {
		t.Fatal(err)
	}
	if err := root.BindSurfacePrivacyV1(surfaceHandle, 2, context1); err != nil {
		t.Fatal(err)
	}
	if err := root.ShutdownV1(); err != nil {
		t.Fatal(err)
	}
	failed, got := root.ResolveSurfaceTextPrivacyV1(
		digest0,
		0,
		runtimeabi.SurfacePrivacyResolveUseV1,
	)
	if got != runtimeabi.SurfacePrivacyResolveNotActiveV1 ||
		failed != (runtimeabi.SurfacePrivacyResolverOutputV1{}) {
		t.Fatalf("post-shutdown resolve = %#v status=%d", failed, got)
	}
}

func TestSurfacePrivacyBindingRejectsEveryContextSubstitutionV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	context, err := registry.CallContextV1(0)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edit func(*callabi.PrivacyCallContextV1)
	}{
		{"descriptor handle", func(value *callabi.PrivacyCallContextV1) { value.DescriptorHandle++ }},
		{"registry handle", func(value *callabi.PrivacyCallContextV1) { value.RegistryHandle++ }},
		{"registry generation", func(value *callabi.PrivacyCallContextV1) { value.RegistryGeneration++ }},
		{"ordinal", func(value *callabi.PrivacyCallContextV1) { value.Ordinal++ }},
		{"digest", func(value *callabi.PrivacyCallContextV1) { value.DescriptorDigestQwords[0] ^= 1 }},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root, rootErr := NewSurfaceMemoryDomainV1(1, registry)
			if rootErr != nil {
				t.Fatal(rootErr)
			}
			tampered := context
			test.edit(&tampered)
			if err := root.BindSurfacePrivacyV1(uint64(index+1), 1, tampered); err == nil {
				t.Fatal("accepted substituted privacy context")
			}
		})
	}
}
