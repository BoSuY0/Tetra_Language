//go:build linux && amd64

package controlseal

import (
	"os"
	"strconv"
	"syscall"
	"testing"
	"unsafe"
)

const (
	testMemfdCreateAMD64V1 = 319
	testMemfdCloexecV1     = 0x0001
	testMemfdAllowSealsV1  = 0x0002
	testFGetSealsV1        = 1034
)

func TestCSE3009RawEvidenceOutputFDV1IsExactlySealedAndImmutable(t *testing.T) {
	contractSHA := testDigest("c7-contract")
	bundle, y2 := rawOutputEnvelopeFixtureV1(t, contractSHA)
	raw, _, err := BuildRawEvidenceOutputEnvelopeV1(contractSHA, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	name := append([]byte("tetra-c7-output-test"), 0)
	fdValue, _, errno := syscall.Syscall(
		testMemfdCreateAMD64V1,
		uintptr(unsafe.Pointer(&name[0])),
		testMemfdCloexecV1|testMemfdAllowSealsV1,
		0,
	)
	if errno != 0 {
		t.Fatal(errno)
	}
	file := os.NewFile(fdValue, "tetra-c7-output-test")
	if file == nil {
		t.Fatal("memfd result is invalid")
	}
	defer file.Close()
	fd := int(file.Fd())
	if err := WriteSealedRawEvidenceOutputFDV1(fd, raw); err != nil {
		t.Fatal(err)
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), testFGetSealsV1, 0)
	if errno != 0 || seals != 15 {
		t.Fatalf("output seals = %#x, %v", seals, errno)
	}
	if _, err := syscall.Pwrite(fd, []byte{1}, 0); err != syscall.EPERM {
		t.Fatalf("sealed output write = %v, want EPERM", err)
	}
	loaded, err := LoadSealedRawEvidenceOutputFDV1(fd, contractSHA)
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytesV1(loaded.RawBundle, bundle) || !equalBytesV1(loaded.Y2, y2) {
		t.Fatal("sealed output replay drifted")
	}

	unsealed, err := os.CreateTemp(t.TempDir(), "unsealed")
	if err != nil {
		t.Fatal(err)
	}
	defer unsealed.Close()
	if _, err := unsealed.Write(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSealedRawEvidenceOutputFDV1(
		int(unsealed.Fd()),
		contractSHA,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("unsealed input failure = %v, want CSE3009", err)
	}
}

func TestCSE3009RawEvidenceOutputFDV8RequiresReadOnlyC8Handoff(t *testing.T) {
	contract, err := ParseCaptureContractV8(captureContractV8RuntimeFixture(
		t,
		runtimeInputBytesV6Fixture(),
		[]byte("capture-producer-executable"),
	))
	if err != nil {
		t.Fatal(err)
	}
	bundle, y2 := rawOutputEnvelopeFixtureBoundV1(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1(),
	)
	raw, _, err := BuildRawEvidenceOutputEnvelopeV8(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	name := append([]byte("tetra-c8-output-test"), 0)
	fdValue, _, errno := syscall.Syscall(
		testMemfdCreateAMD64V1,
		uintptr(unsafe.Pointer(&name[0])),
		testMemfdCloexecV1|testMemfdAllowSealsV1,
		0,
	)
	if errno != 0 {
		t.Fatal(errno)
	}
	producer := os.NewFile(fdValue, "tetra-c8-output-test")
	if producer == nil {
		t.Fatal("memfd result is invalid")
	}
	defer producer.Close()
	if err := WriteSealedRawEvidenceOutputFDV8(
		int(producer.Fd()),
		contract,
		raw,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSealedRawEvidenceOutputFDV8(
		int(producer.Fd()),
		contract,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("writable C8 handoff failure = %v, want CSE3009", err)
	}
	readOnlyFD, err := syscall.Open(
		"/proc/self/fd/"+strconv.FormatUint(uint64(producer.Fd()), 10),
		syscall.O_RDONLY|syscall.O_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	readOnly := os.NewFile(uintptr(readOnlyFD), "tetra-c8-output-read-only")
	if readOnly == nil {
		_ = syscall.Close(readOnlyFD)
		t.Fatal("read-only output descriptor is invalid")
	}
	defer readOnly.Close()
	loaded, err := LoadSealedRawEvidenceOutputFDV8(int(readOnly.Fd()), contract)
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytesV1(loaded.RawBundle, bundle) || !equalBytesV1(loaded.Y2, y2) {
		t.Fatal("C8 read-only output replay drifted")
	}
}
