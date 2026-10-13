//go:build linux && amd64

package linkcore

import (
	"context"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/format/elf"
)

// The closed bootstrap runs in the real final image. Its own virgin scan,
// row initialization and one-shot guard run against the placed NOBITS arena,
// and the base it returns must be the address the ledger retained.
func TestP68NOBITSFinalV3NativeBootstrapUsesPlacedArena(t *testing.T) {
	fixture := newP68NOBITSFinalFixtureV3(t)
	final, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "p68-nobits-final-native")
	if err := elf.WriteELF64LinuxX64(path, fixture.imageV3()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).Output()
	if ctx.Err() != nil {
		t.Fatalf("native final NOBITS probe timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native final NOBITS probe: %v (output %x)", err, output)
	}
	if len(output) != 8 || binary.LittleEndian.Uint64(output) != final.TicketVAddrV3() {
		t.Fatalf("native arena base = %x, want %#x", output, final.TicketVAddrV3())
	}
}
