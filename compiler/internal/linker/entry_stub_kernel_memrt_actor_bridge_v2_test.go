package linker

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelMemrtActorBridgeV2PreservesV1EntryBytes(t *testing.T) {
	for _, test := range []struct {
		name      string
		arity     int
		config    kernelMemrtEntryConfigV1
		wantBytes int
		wantHash  string
	}{
		{"default-0", 0, defaultKernelMemrtEntryConfigV1(), 4556,
			"1813c0b121369e76ff72cc8b726dcf55b9a32d42ea57555a0b1df53f037adc09"},
		{"default-2", 2, defaultKernelMemrtEntryConfigV1(), 4565,
			"0dc93e9fd7c975cf7b7dd6cee179137b23d787525d72c2cf7542ad99cd8804e2"},
		{"surface-0", 0, kernelMemrtEntryConfigV1{
			CPUCap:      runtimeabi.MaximumSurfaceLanesV1,
			DomainFlags: uint32(runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1),
		}, 4556, "862622603e459c40419491d4f89dd9063084b9e1010e9896c8b5721a580776f5"},
		{"surface-2", 2, kernelMemrtEntryConfigV1{
			CPUCap:      runtimeabi.MaximumSurfaceLanesV1,
			DomainFlags: uint32(runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1),
		}, 4565, "816674b7ea9eba2830f6ff3a835f7916395382a833d4f3e0f573c0692c662a79"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
				60, test.arity, test.config,
			)
			if err != nil {
				t.Fatal(err)
			}
			hash := fmt.Sprintf("%x", sha256.Sum256(stub.code))
			if len(stub.code) != test.wantBytes || hash != test.wantHash {
				t.Fatalf("V1 Code changed: bytes=%d sha256=%s", len(stub.code), hash)
			}
		})
	}
}

func TestKernelMemrtActorBridgeV2CallPrecedesWorkerAttach(t *testing.T) {
	for _, arity := range []int{0, 2} {
		t.Run(fmt.Sprintf("arity-%d", arity), func(t *testing.T) {
			stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(
				60, arity, defaultKernelMemrtEntryConfigV1(),
			)
			if err != nil {
				t.Fatal(err)
			}
			code := stub.V1.code
			at := stub.ActorBridgeCallAt
			denyAt := stub.AdmissionDenyAt
			workerAt := stub.V1.workerAttachAt
			if at < 4 || at+4 >= denyAt || denyAt+4 >= workerAt ||
				code[at-1] != 0xe8 || code[denyAt-1] != 0xe9 ||
				!bytes.Equal(code[at-4:at-1], []byte{0x48, 0x89, 0xe7}) {
				t.Fatal("V2 bridge/deny are not distinct pre-attach sites")
			}
			fatalAt := denyAt + 4 + int(int32(binary.LittleEndian.Uint32(code[denyAt:denyAt+4])))
			if fatalAt < workerAt || fatalAt+5 > len(code) ||
				!bytes.Equal(code[fatalAt:fatalAt+5], []byte{0xbf, 70, 0, 0, 0}) {
				t.Fatal("V2 admission denial does not reach the fatal exit")
			}
			// The only pre-attach R15 assignment follows the bridge result and
			// precedes the authenticated worker-attach CALL. This is checked
			// against the exact emitted Code, not a patched V1 byte splice.
			install := bytes.Index(code[denyAt+4:workerAt], []byte{0x4d, 0x89, 0xf7})
			if install < 0 || bytes.Count(code[denyAt+4:workerAt], []byte{0x4d, 0x89, 0xf7}) != 1 {
				t.Fatal("V2 bridge is not before the first WorkerLocal installation")
			}
			t.Logf(
				"V2 code=%d bridge-call=%d admission-deny=%d worker-attach-call=%d",
				len(code),
				at,
				denyAt,
				workerAt,
			)
		})
	}
}
