package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The fixture reads each exact tagged authored preimage. It never substitutes
// a current digest into an immutable parent block. The catalog separately
// checks the closed parent-to-successor transformation.
func actorKernelScopeIdentityFixtureV3(t *testing.T) (
	*runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	*runtimeabi.MemoryActorChildBindingCatalogV2,
) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source location is absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	documents := make(map[string]string)
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		document, found := documents[spec.SourcePath]
		if !found {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
			if err != nil {
				t.Fatal(err)
			}
			document = string(raw)
			documents[spec.SourcePath] = document
		}
		tag := "<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + spec.SourceEntryID +
			"\npayload_sha256=" + spec.AuthoredSHA256 + "\n-->\n"
		if strings.Count(document, tag) != 1 ||
			strings.Count(document, "entry_id="+spec.SourceEntryID+"\n") != 1 {
			t.Fatalf("exact authored tag %s is absent or repeated", spec.SourceEntryID)
		}
		at := strings.Index(document, tag)
		prefix := document[:at]
		if !strings.HasSuffix(prefix, "```\n") {
			t.Fatalf("tag %s is detached from its preimage", spec.SourceEntryID)
		}
		prefix = strings.TrimSuffix(prefix, "```\n")
		start := strings.LastIndex(prefix, "```text\n")
		if start < 0 {
			t.Fatalf("authored preimage %s is absent", spec.SourceEntryID)
		}
		preimage := prefix[start+len("```text\n"):]
		digest := sha256.Sum256([]byte(preimage))
		if len(preimage) != spec.PreimageBytes ||
			!strings.HasPrefix(preimage, "schema="+spec.Schema+"\n") ||
			hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 {
			t.Fatalf("authored preimage %s changed", spec.SourceEntryID)
		}
		sources = append(sources, runtimeabi.ActorTaskMemoryIdentitySourceV2{
			ID: spec.ID, AuthoredPreimage: preimage,
		})
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}

	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		document, found := documents[spec.SourcePath]
		if !found {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
			if err != nil {
				t.Fatal(err)
			}
			document = string(raw)
			documents[spec.SourcePath] = document
		}
		tag := "<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + spec.SourceEntryID +
			"\npayload_sha256=" + spec.AuthoredSHA256 + "\n-->\n"
		if strings.Count(document, tag) != 1 ||
			strings.Count(document, "entry_id="+spec.SourceEntryID+"\n") != 1 {
			t.Fatalf("exact parent tag %s is absent or repeated", spec.SourceEntryID)
		}
		prefix := document[:strings.Index(document, tag)]
		if !strings.HasSuffix(prefix, "```\n") {
			t.Fatal("parent tag detached from preimage")
		}
		prefix = strings.TrimSuffix(prefix, "```\n")
		start := strings.LastIndex(prefix, "```text\n")
		if start < 0 {
			t.Fatal("parent authored preimage absent")
		}
		preimage := prefix[start+len("```text\n"):]
		digest := sha256.Sum256([]byte(preimage))
		// The immutable Kernel parent uses its bare schema as the first line.
		// Keep its exact570-byte preimage; do not restamp it with "schema=".
		schemaPrefix := "schema=" + spec.Schema + "\n"
		if spec.Schema == "tetra.exec.contract.v1" {
			schemaPrefix = spec.Schema + "\n"
		}
		if len(preimage) != spec.PreimageBytes || !strings.HasPrefix(preimage, schemaPrefix) ||
			hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 {
			t.Fatal("parent authored preimage changed")
		}
		parents = append(
			parents,
			runtimeabi.MemoryActorChildBindingSourceV2{Schema: spec.Schema, AuthoredPreimage: preimage},
		)
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func TestActorKernelScopeSourceSuccessorV3FullIdentityAndSplitProtocol(t *testing.T) {
	identity, bindings := actorKernelScopeIdentityFixtureV3(t)
	// Both retained parent headers are exact authored bytes. This regression
	// covers their intentionally different forms without a permissive parser.
	for _, parent := range []struct {
		kind                  runtimeabi.MemoryActorChildKindV1
		prefix, refusedPrefix string
	}{
		{
			runtimeabi.MemoryActorChildSidecarV1,
			"schema=tetra.actor.shadow-context-sidecar.v1\n",
			"tetra.actor.shadow-context-sidecar.v1\n",
		},
		{
			runtimeabi.MemoryActorChildKernelScopeV1,
			"tetra.exec.contract.v1\n",
			"schema=tetra.exec.contract.v1\n",
		},
	} {
		binding, ok := bindings.BindingV2(parent.kind)
		if !ok || !strings.HasPrefix(binding.Source.AuthoredPreimage, parent.prefix) ||
			strings.HasPrefix(binding.Source.AuthoredPreimage, parent.refusedPrefix) {
			t.Fatal("retained parent header was restamped or substituted")
		}
	}
	object, err := BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorKernelScopeSourceSuccessorV3(object, identity, bindings); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 128 || !bytes.Equal(object.Data, make([]byte, 128)) ||
		object.BSSBytes != 0 || object.RequirementProfile == nil {
		t.Fatal("source does not own one complete virgin record")
	}
	positions := make(map[string]uint32)
	for _, symbol := range object.Symbols {
		positions[symbol.Name] = symbol.Offset
	}
	for _, name := range []string{ActorKernelScopeSourceCreateSymbolV3,
		ActorKernelScopeSourceInitializeSymbolV3, ActorKernelScopeSourceDataSymbolV3,
		ActorKernelScopeSourceCreateReturnV3, ActorKernelScopeSourceMarkReturnV3} {
		if _, ok := positions[name]; !ok {
			t.Fatalf("closed source symbol %s is absent", name)
		}
	}
	if positions[ActorKernelScopeSourceCreateSymbolV3] >=
		positions[ActorKernelScopeSourceInitializeSymbolV3] {
		t.Fatal("create and initializer are not distinct native entries")
	}
	createCalls, markCalls := 0, 0
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocCallRel32 {
			switch relocation.Name {
			case actorKernelScopeSourceMemoryCreateV3:
				createCalls++
				if relocation.At+4 != positions[ActorKernelScopeSourceCreateReturnV3] {
					t.Fatal("create return is not the actual E8 continuation")
				}
			case actorKernelScopeSourceMemoryMarkV3:
				markCalls++
				if relocation.At+4 != positions[ActorKernelScopeSourceMarkReturnV3] {
					t.Fatal("mark return is not the actual E8 continuation")
				}
			default:
				t.Fatalf("unexpected local abort or service %s", relocation.Name)
			}
		}
		if strings.Contains(relocation.Name, "_v2") && relocation.Kind != tobj.RelocCallRel32 {
			t.Fatalf("source uses a predecessor Data/Code origin: %s", relocation.Name)
		}
	}
	if createCalls != 1 || markCalls != 1 {
		t.Fatal("source does not contain exactly one create and mark")
	}
	initializer := object.Code[positions[ActorKernelScopeSourceInitializeSymbolV3]:]
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], 2_113_536/8)
	if !bytes.Contains(initializer, append([]byte{0xb9}, count[:]...)) ||
		!bytes.Contains(initializer, []byte{0xf3, 0x48, 0xaf}) {
		t.Fatal("initializer does not scan the complete virgin VMA")
	}
	binary.LittleEndian.PutUint32(count[:], 33_024)
	if bytes.Count(initializer, append([]byte{0xb9}, count[:]...)) != 2 {
		t.Fatal("initializer does not initialize and recheck all33,024 rows")
	}
	if actorKernelScopeSourceInitialControlV3 != 1<<16 {
		t.Fatal("FREE controls do not have the required initial full generation")
	}
	// The predecessor still refuses the raw377b/current6051 mismatch. A new
	// unselected source does not change the old contract or selected gate.
	if predecessor, err := BuildActorKernelScopeSourceObjectV2(); err == nil || predecessor != nil {
		t.Fatal("V2 constructor stopped failing closed")
	}
}

func TestActorKernelScopeSourceSuccessorV3RejectsSourceSubstitution(t *testing.T) {
	identity, bindings := actorKernelScopeIdentityFixtureV3(t)
	object, err := BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"native-body", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"publication", func(o *tobj.Object) { o.Data[64] = 3 }},
		{"generation", func(o *tobj.Object) { o.Data[72] = 1 }},
		{"layout", func(o *tobj.Object) { o.Data[80] = 1 }},
		{"reserved", func(o *tobj.Object) { o.Data[112] = 1 }},
		{"origin", func(o *tobj.Object) { o.Relocs[0].Name = "caller_supplied_origin" }},
		{"source-offset", func(o *tobj.Object) { o.Symbols[0].Offset++ }},
		{"requirements", func(o *tobj.Object) { o.RequirementProfile = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Symbols = append([]tobj.Symbol(nil), object.Symbols...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			test.edit(&changed)
			if ValidateActorKernelScopeSourceSuccessorV3(&changed, identity, bindings) == nil {
				t.Fatal("substituted constructor bytes were admitted")
			}
		})
	}
	if _, err := BuildActorKernelScopeSourceSuccessorV3(nil, bindings); err == nil {
		t.Fatal("missing identity catalog accepted")
	}
	if _, err := BuildActorKernelScopeSourceSuccessorV3(identity, nil); err == nil {
		t.Fatal("missing binding catalog accepted")
	}
}

func TestActorKernelScopeSourceSuccessorV3LaterCreateFailureKeepsAbortIdentity(t *testing.T) {
	identity, bindings := actorKernelScopeIdentityFixtureV3(t)
	object, err := BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	var returned, initialized uint32
	for _, symbol := range object.Symbols {
		switch symbol.Name {
		case ActorKernelScopeSourceCreateReturnV3:
			returned = symbol.Offset
		case ActorKernelScopeSourceInitializeSymbolV3:
			initialized = symbol.Offset
		}
	}
	if returned == 0 || initialized <= returned {
		t.Fatal("create/initializer boundary is absent")
	}
	createTail := object.Code[returned:initialized]
	publication := bytes.Index(createTail, []byte{0xf0, 0x48, 0x0f, 0xb1, 0x93, 64, 0, 0, 0})
	if publication < 0 {
		t.Fatal("CREATED publication is absent")
	}
	for _, offset := range []byte{72, 80, 88, 96, 104} {
		store := []byte{0x48, 0x89, 0xdf, 0x48, 0x89, 0x87, offset, 0, 0, 0}
		at := bytes.Index(createTail, store)
		if at < 0 || at >= publication {
			t.Fatalf("CREATED is exposed before abort identity field %d is written", offset)
		}
		if bytes.Contains(object.Code[initialized:], store) {
			t.Fatalf("initializer rewrites established abort identity field %d", offset)
		}
	}
	// This verifies the emitted rollback precondition. Receiver tests must also
	// execute failure06 -> abort05 and account for the real mapping/charge.
}

func TestActorKernelScopeSourceSuccessorV3StrictAttachedMainAtEveryPass(t *testing.T) {
	identity, bindings := actorKernelScopeIdentityFixtureV3(t)
	object, err := BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	template := &x64.Emitter{}
	guard, err := EmitActorChildAttachedMainGuardV3(template)
	if err != nil {
		t.Fatal(err)
	}
	var initializer uint32
	for _, symbol := range object.Symbols {
		if symbol.Name == ActorKernelScopeSourceInitializeSymbolV3 {
			initializer = symbol.Offset
		}
	}
	if initializer == 0 || guard.Facts.RetainedFrameDelta != 96 || len(guard.Relocations) != 1 {
		t.Fatal("actual split constructor or fixed source frame is absent")
	}
	createGuards, initializeGuards := 0, 0
	for index, relocation := range object.Relocs {
		if relocation.Name != "__tetra_kernel_runtime_global_v1" {
			continue
		}
		if relocation.Kind != tobj.RelocDataDisp32 ||
			relocation.At < guard.Facts.KernelGlobalDisplacementOffset {
			t.Fatal("attached guard does not derive exact ordinary Global")
		}
		base := int(relocation.At - guard.Facts.KernelGlobalDisplacementOffset)
		if base < 0 || base+len(template.Buf) > len(object.Code) {
			t.Fatal("guard body exceeds source Code")
		}
		actual := append([]byte(nil), object.Code[base:base+len(template.Buf)]...)
		for _, branch := range guard.RefusalBranches {
			at := base + branch
			target := at + 4 + int(int32(binary.LittleEndian.Uint32(object.Code[at:at+4])))
			if target < base+len(template.Buf) || target >= len(object.Code) {
				t.Fatal("attached context can bypass its source refusal tail")
			}
			clear(actual[branch : branch+4])
		}
		if !bytes.Equal(actual, template.Buf) {
			t.Fatal("kind5 weakened the shared FS/R15/binding4 guard")
		}
		// The two last exact Code-address relocations are the actual incoming
		// coordinator continuation and this source's own entry. They precede
		// frame derivation and do not come from a caller-provided origin list.
		var origins []tobj.Reloc
		for _, previous := range object.Relocs[:index] {
			if previous.Kind == tobj.RelocFuncAddrDisp32 && int(previous.At) < base {
				origins = append(origins, previous)
			}
		}
		caller, entry := actorKernelScopeSourceCreateCallerV3, ActorKernelScopeSourceCreateSymbolV3
		if uint32(base) >= initializer {
			initializeGuards++
			caller, entry = actorKernelScopeSourceInitializeCallerV3,
				ActorKernelScopeSourceInitializeSymbolV3
		} else {
			createGuards++
		}
		if len(origins) < 2 || origins[len(origins)-2].Name != caller ||
			origins[len(origins)-1].Name != entry {
			t.Fatal("attached context reads precede exact incoming source E8 validation")
		}
	}
	if createGuards != 2 || initializeGuards != 2 {
		t.Fatal("create or initialize omits its post-service attached-main recheck")
	}
	// This is emitter evidence. It does not prove real worker_attach, the
	// Memory ACTIVE state, a role permit, concurrent ownership or terminal join.
}
