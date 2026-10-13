//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const directoryFixtureLocatorV2 = uint64(0x10000000)

type directoryNativeFixtureV2 struct {
	page, directory, code, registry []byte
	directoryBase, codeBase         uint64
	registryBase                    uint64
	callCodeBase, callCodeBytes     uint64
	overrideCodeArgs                bool
}

func runDirectoryNativeV2(
	t *testing.T, helper []byte, fixture directoryNativeFixtureV2, valid bool,
) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x1f2e3d4c5b6a0000+uint64(reg))
	}
	e.imm64(regDI, directoryFixtureLocatorV2)
	codeBase, codeBytes := fixture.codeBase, uint64(len(fixture.code))
	if fixture.overrideCodeArgs {
		codeBase, codeBytes = fixture.callCodeBase, fixture.callCodeBytes
	}
	e.imm64(regSI, codeBase)
	e.imm64(regDX, codeBytes)
	e.emit(0xfd)
	e.branch("helper", 0xe8)
	want := uint64(1)
	if valid {
		want = 0
	}
	e.imm64(regCX, want)
	e.cmp(regAX, regCX)
	e.branch("failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(regCX, 0x1f2e3d4c5b6a0000+uint64(reg))
		e.cmp(reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("failure", 0x0f, 0x85)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("helper")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	payloads := []nativePayloadForTestV2{
		{directoryFixtureLocatorV2, fixture.page},
		{fixture.directoryBase, fixture.directory},
		{fixture.codeBase, fixture.code},
	}
	if fixture.registry != nil {
		payloads = append(payloads, nativePayloadForTestV2{
			fixture.registryBase, fixture.registry,
		})
	}
	image := nativeSegmentsELFForTestV2(code, payloads)
	path := filepath.Join(t.TempDir(), "directory-payload")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil || err != nil || !bytes.Equal(output, nil) {
		t.Fatalf("native directory valid=%v timeout=%v err=%v output=%q",
			valid, ctx.Err(), err, output)
	}
}
