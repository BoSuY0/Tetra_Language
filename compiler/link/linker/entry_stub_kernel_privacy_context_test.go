package linker

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestKernelMemrtEntryLoadsPrivacyContextBeforeMainV1(t *testing.T) {
	for _, test := range []struct {
		name       string
		slots      int
		stackBytes uint32
	}{
		{name: "privacy only", slots: 8, stackBytes: 16},
		{name: "memory and privacy", slots: 10, stackBytes: 32},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
				60,
				test.slots,
				defaultKernelMemrtEntryConfigV1(),
			)
			if err != nil {
				t.Fatal(err)
			}
			if stub.privacyContextAt <= stub.kernelInitAt+4 ||
				stub.privacyContextAt+4 >= stub.mainCallAt {
				t.Fatalf(
					"privacy loader site %d is outside init/main interval %d..%d",
					stub.privacyContextAt,
					stub.kernelInitAt,
					stub.mainCallAt,
				)
			}
			wantLoaderPrefix := []byte{
				0xbf, 0, 0, 0, 0,
				0x48, 0x8d, 0xb4, 0x24, 0x40, 0, 0, 0,
				0xba, 0x40, 0, 0, 0,
				0xe8,
			}
			at := stub.privacyContextAt
			if at < len(wantLoaderPrefix) ||
				!bytes.Equal(stub.code[at-len(wantLoaderPrefix):at], wantLoaderPrefix) {
				t.Fatal("privacy context loader arguments or call site changed")
			}
			wantReserve := []byte{0x48, 0x81, 0xec, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(wantReserve[3:], test.stackBytes)
			if !bytes.Contains(stub.code[at+4:stub.mainCallAt-1], wantReserve) {
				t.Fatal("main stack arguments were not reserved")
			}
			wantRestore := []byte{0x48, 0x81, 0xc4, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(wantRestore[3:], test.stackBytes)
			if stub.mainCallAt+4+len(wantRestore) > len(stub.code) ||
				!bytes.Equal(
					stub.code[stub.mainCallAt+4:stub.mainCallAt+4+len(wantRestore)],
					wantRestore,
				) {
				t.Fatal("main stack arguments were not restored after the call")
			}
		})
	}
}

func TestKernelMemrtEntryLegacyAritiesHaveNoPrivacyLoaderV1(t *testing.T) {
	for _, slots := range []int{0, 2} {
		stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
			60,
			slots,
			defaultKernelMemrtEntryConfigV1(),
		)
		if err != nil {
			t.Fatal(err)
		}
		if stub.privacyContextAt != 0 {
			t.Fatalf("legacy arity %d acquired a privacy loader", slots)
		}
	}
}
