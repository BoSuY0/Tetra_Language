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
		{"default-0", 0, defaultKernelMemrtEntryConfigV1(), 4483,
			"3777d2a96b454480e531011fdb864356093afad8dd1e7376005d9cb3085db1f6"},
		{"default-2", 2, defaultKernelMemrtEntryConfigV1(), 4492,
			"8644edc9169b7b67c8c247a4cf5d80652f80056d5896c6b8c3c60ac753b41622"},
		{"surface-0", 0, kernelMemrtEntryConfigV1{
			CPUCap:      runtimeabi.MaximumSurfaceLanesV1,
			DomainFlags: uint32(runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1),
		}, 4483, "2544f5ebc3b2b835bd45779d8b98a7701a66fc55e50f583b328a0e9fb0496111"},
		{"surface-2", 2, kernelMemrtEntryConfigV1{
			CPUCap:      runtimeabi.MaximumSurfaceLanesV1,
			DomainFlags: uint32(runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1),
		}, 4492, "1648b8d95177be51d9ac981641b6f6d6242d19f20b65350af0fd0c4386510afa"},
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
