//go:build linux && amd64

package actors

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These native object probes execute the real compiled leaf and exact fatal
// body with deliberately absent entry authority. They must reject before any
// locator, owned region or allocation is used. They are not a positive Task run.
func TestTaskOwnedSourceLeafV3NativeRejectsAbsentAuthority(t *testing.T) {
	checked := taskSourceCheckedFixtureV3(t, "    return core.make_u8(3)\n")
	leaf, err := BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	object, err := leaf.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		id   uint32
	}{
		{"wrong_entry", actorprogram.FirstEntryIDV1 + 1},
		{"zero_worker", actorprogram.FirstEntryIDV1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			image := taskSourceNativeRejectionImageV3(t, object, leaf, tc.id)
			root, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			for {
				if _, err := os.Stat(filepath.Join(root, "go.work")); err == nil {
					break
				}
				parent := filepath.Dir(root)
				if parent == root {
					t.Fatal("repository root is absent")
				}
				root = parent
			}
			base := filepath.Join(root, ".cache", "task-source-leaf-v3")
			if session := os.Getenv("W3_SESSION"); session != "" {
				// W3 sessions may be nested labels such as "w13/lane".
				if !filepath.IsLocal(session) {
					t.Fatal("invalid test session")
				}
				base = filepath.Join(
					root, ".cache", "memory-w3-20261011", session, "wave11", "native",
				)
			}
			if err := os.MkdirAll(base, 0o755); err != nil {
				t.Fatal(err)
			}
			file, err := os.CreateTemp(base, "leaf-"+tc.name+"-")
			if err != nil {
				t.Fatal(err)
			}
			path := file.Name()
			if _, err := file.Write(image); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Chmod(0o755); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			t.Logf("native fixture: %s", path)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, "sh", "-c",
				"ulimit -v 1600000; exec \"$1\"", "task-source-native", path)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err = command.Run()
			if ctx.Err() != nil {
				t.Fatalf("native leaf timed out: %v", ctx.Err())
			}
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 70 || stdout.Len() != 0 ||
				stderr.String() != actorprogramrt.FatalMessageV2 {
				t.Fatalf("native leaf: exit=%v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
			}
			// No provider call is reachable in either case: births=0, releases=0.
		})
	}
}

func taskSourceNativeRejectionImageV3(
	t *testing.T, object *tobj.Object, leaf *TaskOwnedSourceLeafV3, id uint32,
) []byte {
	t.Helper()
	base := uint64(0x401000)
	code := []byte{0xbf}
	code = binary.LittleEndian.AppendUint32(code, id)
	code = append(code, 0x4d, 0x31, 0xd2, 0x4d, 0x31, 0xff, 0xe8)
	callAt := len(code)
	code = append(code, 0, 0, 0, 0)
	// Returning READY with missing authority is an observable test failure.
	code = append(code, 0xb8, 231, 0, 0, 0, 0x31, 0xff, 0x0f, 0x05, 0x0f, 0x0b)
	for len(code)%16 != 0 {
		code = append(code, 0x90)
	}
	leafAt := len(code)
	binary.LittleEndian.PutUint32(code[callAt:], uint32(leafAt-callAt-4))
	code = append(code, object.Code...)
	for len(code)%16 != 0 {
		code = append(code, 0x90)
	}
	fatalAt := len(code)
	messageAt := fatalAt + actorprogramrt.FatalCodeBytesV2
	fatal, err := actorprogramrt.BuildFatalV2(base+uint64(fatalAt), base+uint64(messageAt))
	if err != nil {
		t.Fatal(err)
	}
	code = append(code, fatal.Code...)
	code = append(code, fatal.Message...)
	for len(code)%64 != 0 {
		code = append(code, 0x90)
	}
	rowAt := len(code)
	code = append(code, object.RData...)
	for _, relocation := range object.Relocs {
		at := leafAt + int(relocation.At)
		target := 0
		switch {
		case relocation.Kind == tobj.RelocRDataDisp32 && relocation.Name == "":
			target = rowAt + int(relocation.Addend)
		case relocation.Name == taskSourceFatalSymbolV3:
			target = fatalAt
		case relocation.Name == runtimeabi.MemoryRuntimeAllocateV2Symbol:
			// A guard regression must fail, never run a fabricated allocator.
			target = callAt + 4 + 9 // UD2 in the fixture's unexpected-return path
		default:
			t.Fatalf("unbound native fixture relocation: %+v", relocation)
		}
		binary.LittleEndian.PutUint32(code[at:], uint32(int32(target-at-4)))
	}
	if leaf.LocatorSiteV3().At == 0 {
		t.Fatal("native leaf locator inventory is absent")
	}
	// One RX load with immutable fixture row bytes. No native owner is created.
	image := make([]byte, 4096)
	copy(image, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], base)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 1)
	binary.LittleEndian.PutUint32(image[64:], 1)
	binary.LittleEndian.PutUint32(image[68:], 5)
	binary.LittleEndian.PutUint64(image[80:], 0x400000)
	binary.LittleEndian.PutUint64(image[88:], 0x400000)
	binary.LittleEndian.PutUint64(image[96:], uint64(len(image)+len(code)))
	binary.LittleEndian.PutUint64(image[104:], uint64(len(image)+len(code)))
	binary.LittleEndian.PutUint64(image[112:], 4096)
	return append(image, code...)
}
