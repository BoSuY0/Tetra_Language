package linker

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestKernelNormalStackOriginV2PreservesV1BytesAndOrder(t *testing.T) {
	for _, tc := range []struct {
		arity int
		bytes int
		hash  string
	}{
		{0, 4775, "eee1b6653e475985f2bc941b10582876a7d5c0fd6519cd6f8ec899dc0054d7ef"},
		{2, 4784, "973118792c4ab514b4c3e537b9045aa0ea093cfdd73590e2b42ec576816b2de6"},
	} {
		t.Run(fmt.Sprintf("arity-%d", tc.arity), func(t *testing.T) {
			v1, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
				60, tc.arity, defaultKernelMemrtEntryConfigV1(),
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(v1.code) != tc.bytes || fmt.Sprintf("%x", sha256.Sum256(v1.code)) != tc.hash {
				t.Fatal("ordinary V1 entry Code changed")
			}
			candidate, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64NormalStackOriginV2(
				60, tc.arity, defaultKernelMemrtEntryConfigV1(),
			)
			if err != nil {
				t.Fatal(err)
			}
			code := candidate.V1.code
			at, deny := candidate.NormalStackCallAt, candidate.AdmissionDenyAt
			if !(candidate.V1.workerAttachAt < candidate.V1.kernelInitAt &&
				candidate.V1.kernelInitAt+4 < at && at+4 < deny && deny+4 < candidate.V1.mainCallAt) ||
				!bytes.Equal(code[at-4:at-1], []byte{0x48, 0x89, 0xe7}) ||
				code[at-1] != 0xe8 || code[deny-1] != 0xe9 {
				t.Fatal("normal-stack source call is not between authenticated init and main")
			}
			fatalAt := deny + 4 + int(int32(binary.LittleEndian.Uint32(code[deny:deny+4])))
			if fatalAt < candidate.V1.mainCallAt || fatalAt+5 > len(code) ||
				!bytes.Equal(code[fatalAt:fatalAt+5], []byte{0xbf, 70, 0, 0, 0}) {
				t.Fatal("candidate did not deny admission after probe")
			}
		})
	}
}
