//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
)

const startupFixtureProofV2 = uint64(0x70000000)
const startupFixtureNoteV2 = uint64(0x70001000)

type startupPayloadFixtureV2 struct {
	page, proof, note []byte
	provider, leaf    directoryNativeFixtureV2
}

func newStartupPayloadFixtureV2(t *testing.T) startupPayloadFixtureV2 {
	t.Helper()
	provider := providerDirectoryFixtureV2(t, 11)
	leaf := leafDirectoryFixtureV2(t, mixedProgramRegistryForTestV2(t), 0)
	page := append([]byte(nil), leaf.page...)
	copy(page[352:384], provider.directory[40:72])
	plan := sha256.Sum256([]byte("test plan digest, not actual plan provenance"))
	copy(page[528:560], plan[:])
	proof := make([]byte, 64)
	copy(proof[:32], plan[:])
	copy(proof[32:], page[304:336])
	proofDigest := sha256.Sum256(proof)
	binary.LittleEndian.PutUint64(page[432:440], startupFixtureProofV2)
	copy(page[448:480], proofDigest[:])
	note := make([]byte, 224)
	binary.LittleEndian.PutUint32(note[0:4], 3)
	binary.LittleEndian.PutUint32(note[4:8], 224)
	binary.LittleEndian.PutUint32(note[8:12], actorprogram.TargetIDV1)
	for _, field := range []struct{ note, locator int }{
		{16, 624}, {48, 656}, {80, 592}, {112, 304},
		{144, 528}, {176, 560},
	} {
		copy(note[field.note:field.note+32], page[field.locator:field.locator+32])
	}
	binary.LittleEndian.PutUint32(note[208:212], 1)
	copy(note[212:216], leaf.registry[20:24])
	noteDigest := sha256.Sum256(append(
		[]byte(actorprogram.ActorProgramTargetNoteDomainV3), note...))
	binary.LittleEndian.PutUint64(page[480:488], startupFixtureNoteV2)
	copy(page[496:528], noteDigest[:])
	rehashLocatorForTestV2(page)
	if _, err := actorprogram.ParseRuntimeLocatorPageV2(page); err != nil {
		t.Fatalf("fixture locator schema: %v", err)
	}
	return startupPayloadFixtureV2{page: page, proof: proof, note: note,
		provider: provider, leaf: leaf}
}

func TestStartupImmutableJoinV2Native(t *testing.T) {
	code, err := BuildStartupImmutableJoinCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildStartupImmutableJoinCheckV2()
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("unstable join helper: %v", err)
	}
	if len(code) > 65536 {
		t.Fatalf("join Code bytes %d", len(code))
	}
	t.Logf("join owned Code bytes: %d; frame bytes: %d", len(code), startupJoinFrameV2)
	runStartupPayloadFixtureV2(t, code, newStartupPayloadFixtureV2(t), true)
}

func TestStartupPreAdmissionChecksV2BoundAndEntries(t *testing.T) {
	code, joinAt, err := BuildStartupPreAdmissionChecksV2()
	if err != nil {
		t.Fatal(err)
	}
	if joinAt == 0 || int(joinAt) >= len(code) || len(code) > 65536 {
		t.Fatalf("invalid private entries: join=%d Code=%d", joinAt, len(code))
	}
	t.Logf("shared owned Code bytes: %d; join offset: %d", len(code), joinAt)
	runStartupFixtureV2(t, code, newStartupFixtureV2(t), true)
	runStartupPayloadFixtureV2(t, code[joinAt:], newStartupPayloadFixtureV2(t), true)
}

func TestStartupImmutableJoinV2RejectsBytes(t *testing.T) {
	code, err := BuildStartupImmutableJoinCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*startupPayloadFixtureV2)
	}{
		{"registry", func(f *startupPayloadFixtureV2) { f.leaf.registry[128] ^= 1 }},
		{"provider", func(f *startupPayloadFixtureV2) { f.provider.code[0] ^= 1 }},
		{"leaf", func(f *startupPayloadFixtureV2) { f.leaf.code[0] ^= 1 }},
		{"proof_plan", func(f *startupPayloadFixtureV2) { f.proof[0] ^= 1 }},
		{"proof_registry", func(f *startupPayloadFixtureV2) { f.proof[63] ^= 1 }},
		{"proof_digest", func(f *startupPayloadFixtureV2) { f.page[448] ^= 1 }},
		{"note_actor_ABI", func(f *startupPayloadFixtureV2) { f.note[16] ^= 1 }},
		{"note_shape", func(f *startupPayloadFixtureV2) { f.note[80] ^= 1 }},
		{"note_plan", func(f *startupPayloadFixtureV2) { f.note[144] ^= 1 }},
		{"note_union", func(f *startupPayloadFixtureV2) { f.note[176] ^= 1 }},
		{"note_row_count", func(f *startupPayloadFixtureV2) { f.note[212] ^= 1 }},
		{"note_tail", func(f *startupPayloadFixtureV2) { f.note[223] ^= 1 }},
		{"note_digest", func(f *startupPayloadFixtureV2) { f.page[496] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newStartupPayloadFixtureV2(t)
			test.mutate(&fixture)
			runStartupPayloadFixtureV2(t, code, fixture, false)
		})
	}
}

func TestStartupImmutableJoinV2RequiresPlanOrigin(t *testing.T) {
	code, err := BuildStartupImmutableJoinCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	fixture := newStartupPayloadFixtureV2(t)
	plan := sha256.Sum256([]byte("coherent plan identity with no actual plan source"))
	copy(fixture.page[528:560], plan[:])
	copy(fixture.proof[:32], plan[:])
	copy(fixture.note[144:176], plan[:])
	proofDigest := sha256.Sum256(fixture.proof)
	copy(fixture.page[448:480], proofDigest[:])
	noteDigest := sha256.Sum256(append(
		[]byte(actorprogram.ActorProgramTargetNoteDomainV3), fixture.note...))
	copy(fixture.page[496:528], noteDigest[:])
	rehashLocatorForTestV2(fixture.page)
	// Coherent joins cannot prove the plan's actual bytes or decoded edges.
	runStartupPayloadFixtureV2(t, code, fixture, true)
}

func runStartupPayloadFixtureV2(
	t *testing.T, helper []byte, fixture startupPayloadFixtureV2, valid bool,
) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x7123000011000000+uint64(reg))
	}
	e.imm64(regDI, directoryFixtureLocatorV2)
	e.imm64(regSI, fixture.provider.codeBase)
	e.imm64(regDX, uint64(len(fixture.provider.code)))
	e.imm64(regCX, fixture.leaf.codeBase)
	e.imm64(regR8, uint64(len(fixture.leaf.code)))
	e.branch("helper", 0xe8)
	e.mov(regDI, regAX)
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(regAX, 0x7123000011000000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("helper")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{directoryFixtureLocatorV2, fixture.page},
		{fixture.leaf.registryBase, fixture.leaf.registry},
		{fixture.provider.directoryBase, fixture.provider.directory},
		{fixture.leaf.directoryBase, fixture.leaf.directory},
		{fixture.leaf.codeBase, fixture.leaf.code},
		{fixture.provider.codeBase, fixture.provider.code},
		{startupFixtureProofV2, fixture.proof},
		{startupFixtureNoteV2, fixture.note},
	})
	path := filepath.Join(t.TempDir(), "startup-join")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("startup join timeout: %v", ctx.Err())
	}
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	want := 1
	if valid {
		want = 0
	}
	if status != want || len(output) != 0 {
		t.Fatalf("startup join status %d, want %d; output %q", status, want, output)
	}
}
