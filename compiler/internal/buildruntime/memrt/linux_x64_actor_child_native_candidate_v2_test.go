package memrt

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This helper reads exact tagged source bytes. It never imports release scripts
// or treats a catalog as native authority. Positive native tests require the
// genuine whole-image entry; denial-only tests grant no source authority.
func actorNativeCatalogsForTestV2(t *testing.T) (
	*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2,
) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path absent")
	}
	root := filepath.Dir(file)
	for depth := 0; depth < 4; depth++ {
		root = filepath.Dir(root)
	}
	read := func(spec runtimeabi.ActorTaskMemoryIdentitySourceSpecV2) string {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		tag := fmt.Sprintf("```\n<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=%s\npayload_sha256=%s\n-->\n",
			spec.SourceEntryID, spec.AuthoredSHA256)
		document := string(body)
		if strings.Count(document, tag) != 1 {
			t.Fatalf("exact source tag count differs: %s", spec.SourcePath)
		}
		end := strings.Index(document, tag)
		start := strings.LastIndex(document[:end], "```text\n")
		if start < 0 {
			t.Fatalf("tag has no exact source fence: %s", spec.SourcePath)
		}
		preimage := document[start+len("```text\n") : end]
		if len(preimage) != spec.PreimageBytes ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(preimage))) != spec.AuthoredSHA256 {
			t.Fatalf("tagged source bytes differ: %s", spec.SourcePath)
		}
		return preimage
	}
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		sources = append(sources, runtimeabi.ActorTaskMemoryIdentitySourceV2{
			ID: spec.ID, AuthoredPreimage: read(spec)})
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		parents = append(parents, runtimeabi.MemoryActorChildBindingSourceV2{
			Schema: spec.Schema, AuthoredPreimage: read(spec)})
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func actorNativeCopyObjectForTestV2(t *testing.T, source *tobj.Object) *tobj.Object {
	t.Helper()
	wire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	return copy
}

func actorNativeSymbolCodeForTestV2(t *testing.T, object *tobj.Object, name string) []byte {
	t.Helper()
	for index, symbol := range object.Symbols {
		if symbol.Name != name || symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		end := len(object.Code)
		for _, next := range object.Symbols[index+1:] {
			if next.Section == tobj.SymbolSectionCodeV1 && next.HasSignature {
				end = int(next.Offset)
				break
			}
		}
		if int(symbol.Offset) >= end {
			t.Fatal("empty native operation")
		}
		return object.Code[symbol.Offset:end]
	}
	t.Fatalf("operation absent: %s", name)
	return nil
}

func TestLinuxX64ActorChildNativeCandidateV2CompleteConstructor(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64ActorChildNativeCandidateV2(identity, bindings, object); err != nil {
		t.Fatal(err)
	}
	if len(object.Symbols) != 8 || len(object.Data) != runtimeabi.MemoryActorChildLedgerBytesV1 ||
		!bytes.Equal(object.Data, make([]byte, len(object.Data))) {
		t.Fatal("exact native service/virgin ledger differs")
	}
	want := []struct {
		name   string
		params int
	}{
		{ActorChildNativeCreateSymbolV2, 5}, {ActorChildNativeMarkSymbolV2, 1},
		{ActorChildNativeCommitSymbolV2, 3}, {ActorChildNativeAbortSymbolV2, 1},
		{ActorChildNativePrepareSymbolV2, 4}, {ActorChildNativeUnmapSymbolV2, 1},
		{ActorChildNativeReleaseSymbolV2, 3},
	}
	for index, operation := range want {
		symbol := object.Symbols[index]
		if symbol.Name != operation.name || symbol.ParamSlots != operation.params ||
			!symbol.HasSignature || symbol.ReturnSlots != 1 || !symbol.HasContractDigest {
			t.Fatal("private operation ABI differs")
		}
		actorNativeSymbolCodeForTestV2(t, object, operation.name)
	}
	ledger := object.Symbols[7]
	if ledger.Name != ActorChildNativeLedgerSymbolV2 || ledger.Section != tobj.SymbolSectionDataV1 ||
		ledger.Offset != 0 {
		t.Fatal("protected same-image child ledger origin differs")
	}
	returns := map[string]bool{}
	sources := map[string]bool{}
	for _, reloc := range object.Relocs {
		if strings.HasPrefix(reloc.Name, "__rtm_actor_child_") &&
			strings.Contains(reloc.Name, "_return_") {
			returns[reloc.Name] = true
		}
		if strings.HasPrefix(reloc.Name, "__rtm_actor_child_source_") {
			sources[reloc.Name] = true
		}
	}
	for kind := 1; kind <= 6; kind++ {
		for _, prefix := range []string{
			"create",
			"mark",
			"coordinator_abort",
			"prepare",
			"unmap",
			"release",
		} {
			if !returns[fmt.Sprintf("__rtm_actor_child_%s_return_%02d_v3", prefix, kind)] {
				t.Fatalf("fixed actual CALL return absent: %s/%d", prefix, kind)
			}
		}
		if !sources[fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind)] {
			t.Fatalf("fixed own source absent: %d", kind)
		}
	}
	// Catalog obligations stay UNPROVED. Object construction is neither
	// source constructor closure nor a native six-child completion receipt.
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, _ := bindings.BindingV2(kind)
		for _, obligation := range binding.NativeProofObligations {
			if !strings.HasPrefix(obligation, "UNPROVED: ") {
				t.Fatal("identity catalog gained native authority")
			}
		}
	}
}

func TestLinuxX64ActorChildNativeCandidateV2CloneLifetimePrecedesUnmap(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	body := actorNativeSymbolCodeForTestV2(t, object, ActorChildNativeAbortSymbolV2)
	var start uint32
	for _, symbol := range object.Symbols {
		if symbol.Name == ActorChildNativeAbortSymbolV2 {
			start = symbol.Offset
		}
	}
	end := start + uint32(len(body))
	var lifetimeOrigin, joinedOrigin, readerOrigin uint32
	for _, reloc := range object.Relocs {
		if reloc.At < start || reloc.At >= end {
			continue
		}
		switch reloc.Name {
		case KernelNormalStackCloneOwnerLedgerSymbolV2:
			lifetimeOrigin = reloc.At - start
		case KernelNormalStackCloneOwnerStartupJoinedSymbolV2:
			joinedOrigin = reloc.At - start
		case KernelNormalStackCloneOwnerReaderSymbolV2:
			readerOrigin = reloc.At - start
		}
	}
	unmap := bytes.Index(body, []byte{0xb8, 11, 0, 0, 0, 0x0f, 0x05})
	if unmap < 0 || lifetimeOrigin == 0 || joinedOrigin == 0 || readerOrigin == 0 ||
		int(lifetimeOrigin) >= unmap || int(joinedOrigin) >= unmap || int(readerOrigin) >= unmap {
		t.Fatal("possible-clone lifetime guard does not precede the sole unmap")
	}
	if bytes.Count(body, []byte{0xb8, 11, 0, 0, 0, 0x0f, 0x05}) != 1 {
		t.Fatal("unpublished abort is not one owned unmap")
	}
	if !bytes.Contains(
		body[:unmap],
		[]byte{0xb8, byte(runtimeabi.MemoryRuntimeV2StatusBusy), 0, 0, 0},
	) {
		t.Fatal("possible clone has no charge-preserving refusal")
	}
}

func TestLinuxX64ActorChildNativeCandidateV2RejectsWireSubstitution(t *testing.T) {
	t.Run("data-addend-positive", func(t *testing.T) {
		for _, test := range []struct {
			value int32
			want  uint32
		}{
			{0, 0}, {128, 128}, {256, 256}, {2147483647, 2147483647},
		} {
			if got := actorNativeRelocDataAddendV2(test.value); got != test.want {
				t.Fatalf("Data addend %d became %d, want %d", test.value, got, test.want)
			}
		}
	})
	t.Run("data-addend-negative", func(t *testing.T) {
		for _, value := range []int32{-1, -2147483648} {
			func() {
				defer func() {
					if recover() == nil {
						t.Fatalf("negative Data addend %d accepted", value)
					}
				}()
				actorNativeRelocDataAddendV2(value)
			}()
		}
	})

	identity, bindings := actorNativeCatalogsForTestV2(t)
	original, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"code-origin", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"ledger-origin", func(o *tobj.Object) { o.Data[0] = 1 }},
		{
			"call-origin",
			func(o *tobj.Object) { o.Relocs[0].Name = "__rtm_actor_child_create_return_06_v3" },
		},
		{"source-origin", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == "__rtm_actor_child_source_01_v3" {
					o.Relocs[index].Name = "__rtm_actor_child_source_02_v3"
					return
				}
			}
			t.Fatal("source relocation absent")
		}},
		{"operation-signature", func(o *tobj.Object) { o.Symbols[0].ParamSlots = 4 }},
		{"operation-identity", func(o *tobj.Object) { o.Symbols[0].ContractDigest[0] ^= 1 }},
		{
			"operation-order",
			func(o *tobj.Object) { o.Symbols[0], o.Symbols[1] = o.Symbols[1], o.Symbols[0] },
		},
		{"lifecycle-origin", func(o *tobj.Object) { o.BSSBytes++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := actorNativeCopyObjectForTestV2(t, original)
			test.mutate(candidate)
			if err := ValidateLinuxX64ActorChildNativeCandidateV2(
				identity,
				bindings,
				candidate,
			); err == nil {
				t.Fatal("substituted actual constructor accepted")
			}
		})
	}
	for _, input := range []struct {
		identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2
		bindings *runtimeabi.MemoryActorChildBindingCatalogV2
	}{
		{nil, bindings}, {identity, nil}, {nil, nil},
	} {
		if _, err := BuildLinuxX64ActorChildNativeCandidateV2(
			input.identity,
			input.bindings,
		); err == nil {
			t.Fatal("missing exact catalog accepted")
		}
	}
}

func TestLinuxX64ActorChildNativeCandidateV2TerminalRemainsClosed(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		ActorChildNativePrepareSymbolV2, ActorChildNativeUnmapSymbolV2, ActorChildNativeReleaseSymbolV2,
	} {
		body := actorNativeSymbolCodeForTestV2(t, object, name)
		for _, number := range []byte{9, 10, 11} {
			// Terminal may read main TID in the shared entry guard. It cannot
			// mmap, mprotect, or munmap a mapping without join/drain authority.
			syscall := []byte{0xb8, number, 0, 0, 0, 0x0f, 0x05}
			if bytes.Contains(body, syscall) {
				t.Fatalf("unproved terminal mapping syscall emitted: %s", name)
			}
		}
		if !bytes.Contains(body, []byte{0xb8, byte(runtimeabi.MemoryRuntimeV2StatusBusy), 0, 0, 0}) {
			t.Fatalf("missing explicit terminal refusal: %s", name)
		}
	}
	if _, err := BuildLinuxX64ActorChildExternalObjectV1(); err == nil {
		t.Fatal("public V1 constructor was enabled by an unselected candidate")
	}
}
