//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("TETRA_CONTROL_SEAL_CAPTURE_READY_TEST") != "" {
		os.Exit(runCaptureReadyEndpointTestHelperV10())
	}
	if os.Getenv("TETRA_CONTROL_SEAL_BOOTSTRAP_ENDPOINT_TEST") != "" {
		os.Exit(runBootstrapEndpointTestHelperV10())
	}
	if os.Getenv("TETRA_CONTROL_SEAL_C8_EXEC_CHILD") == "1" {
		raw, err := readStableSealedExecutableFDV8(19)
		want, decodeErr := hex.DecodeString(os.Getenv("TETRA_CONTROL_SEAL_C8_EXEC_SHA256"))
		got := sha256.Sum256(raw)
		if err != nil || decodeErr != nil || len(want) != len(got) ||
			!equalExecutableDigestV8(got, want) {
			os.Exit(125)
		}
		_, _ = os.Stdout.WriteString("T4C8FD19!")
		os.Exit(0)
	}
	if len(os.Args) == 3 && os.Args[1] == "__tetra_controlseal_c8_exec_test" {
		decoded, err := hex.DecodeString(os.Args[2])
		if err != nil || len(decoded) != sha256.Size || syscall.Dup3(3, 19, 0) != nil {
			os.Exit(124)
		}
		_ = syscall.Close(3)
		var expected [32]byte
		copy(expected[:], decoded)
		if err := ExecSealedExecutableV1(
			19,
			expected,
			[]string{"tetra-control-seal-c8-exec-test"},
			[]string{
				"TETRA_CONTROL_SEAL_C8_EXEC_CHILD=1",
				"TETRA_CONTROL_SEAL_C8_EXEC_SHA256=" + os.Args[2],
			},
		); err != nil {
			os.Exit(123)
		}
		os.Exit(122)
	}
	if handled, err := RunEndpointExecHelperV1(os.Args[1:]); handled {
		if err != nil {
			os.Exit(127)
		}
		os.Exit(126)
	}
	os.Exit(m.Run())
}

func TestCSE3001SealedExecutableV1ExecveatPreservesExactFD19(t *testing.T) {
	executablePath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	raw, err := os.ReadFile(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	sealed, err := MaterializeSealedExecutableV1(int(source.Fd()), digest)
	if err != nil {
		t.Fatal(err)
	}
	defer sealed.Close()
	command := exec.Command(
		"/proc/self/exe",
		"__tetra_controlseal_c8_exec_test",
		hex.EncodeToString(digest[:]),
	)
	command.ExtraFiles = []*os.File{sealed}
	output, err := command.CombinedOutput()
	if err != nil || string(output) != "T4C8FD19!" {
		t.Fatalf("sealed execveat: %v, output=%q", err, output)
	}

	changed := digest
	changed[0] ^= 0xff
	command = exec.Command(
		"/proc/self/exe",
		"__tetra_controlseal_c8_exec_test",
		hex.EncodeToString(changed[:]),
	)
	command.ExtraFiles = []*os.File{sealed}
	if output, err = command.CombinedOutput(); err == nil {
		t.Fatalf("changed executable digest passed: output=%q", output)
	}
}

func equalExecutableDigestV8(got [32]byte, want []byte) bool {
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func TestCSE3001ProtectedEndpointExecveatStartsWithOnlyFD3(t *testing.T) {
	assembly := []byte(`
.global _start
.section .text
_start:
  xor %rdi, %rdi
check_closed:
  mov $72, %rax
  mov $1, %rsi
  syscall
  cmp $-9, %rax
  jne fail
  inc %rdi
  cmp $3, %rdi
  jne check_closed

  mov $72, %rax
  mov $3, %rdi
  mov $1, %rsi
  syscall
  test %rax, %rax
  jne fail

  mov $4, %rdi
check_surplus:
  mov $72, %rax
  mov $1, %rsi
  syscall
  cmp $-9, %rax
  jne fail
  inc %rdi
  cmp $32, %rdi
  jne check_surplus

  mov $1, %rax
  mov $3, %rdi
  lea marker(%rip), %rsi
  mov $8, %rdx
  syscall
  cmp $8, %rax
  jne fail
  xor %rdi, %rdi
  jmp exit
fail:
  add $100, %rdi
exit:
  mov $60, %rax
  syscall
.section .rodata
marker:
  .ascii "T4EPFD3!"
`)
	directory := t.TempDir()
	assemblyPath := filepath.Join(directory, "endpoint.S")
	executablePath := filepath.Join(directory, "endpoint.elf")
	if err := os.WriteFile(assemblyPath, assembly, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"cc", "-nostdlib", "-static", "-no-pie", "-Wl,--build-id=none",
		"-Wl,-z,noexecstack", "-o", executablePath, assemblyPath,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build endpoint fixture: %v\n%s", err, output)
	}
	executable, err := os.Open(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	defer executable.Close()

	endpoint, err := LaunchProtectedEndpointV1(
		int(executable.Fd()),
		"tetra-control-seal-endpoint-test",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if endpoint.ControlFD >= 0 {
			_ = syscall.Close(endpoint.ControlFD)
		}
		if endpoint.PIDFD >= 0 {
			_ = syscall.Close(endpoint.PIDFD)
		}
		if endpoint.Process != nil {
			_ = endpoint.Process.Kill()
			_, _ = endpoint.Process.Wait()
		}
	}()
	if endpoint.PIDFD < 0 || endpoint.Process == nil || endpoint.Process.Pid <= 0 {
		t.Fatal("protected endpoint lacks process or pidfd authority")
	}
	marker := make([]byte, 8)
	read, err := syscall.Read(endpoint.ControlFD, marker)
	if err != nil || read != len(marker) || string(marker) != "T4EPFD3!" {
		state, waitErr := endpoint.Process.Wait()
		endpoint.Process = nil
		t.Fatalf("endpoint marker = %q, %d, %v; exit = %v, %v", marker, read, err, state, waitErr)
	}
	state, err := endpoint.Process.Wait()
	endpoint.Process = nil
	if err != nil || !state.Success() {
		t.Fatalf("endpoint exit = %v, %v", state, err)
	}
}
