//go:build linux && amd64

package trustedunits

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeTrustedSHA256V1MatchesGoNative(t *testing.T) {
	helper, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, 1, 55, 56, 64, 65, 4_096, 525_376} {
		t.Run(testSizeNameV1(size), func(t *testing.T) {
			input := make([]byte, size)
			for index := range input {
				input[index] = byte((index*131 + 17) % 251)
			}
			want := sha256.Sum256(input)
			image := buildRuntimeTrustedSHA256ProbeELFV1(t, helper, input)
			path := filepath.Join(t.TempDir(), "sha256-probe")
			if err := os.WriteFile(path, image, 0o755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("native SHA-256 probe timed out: %v", ctx.Err())
			}
			if err != nil {
				t.Fatalf("native SHA-256 probe: %v, output %q", err, output)
			}
			if string(output) != string(want[:]) {
				t.Fatalf("native SHA-256 = %x, want %x", output, want)
			}
		})
	}
}

func testSizeNameV1(size int) string {
	const digits = "0123456789"
	if size == 0 {
		return "bytes_0"
	}
	var raw [24]byte
	end := len(raw)
	for size != 0 {
		end--
		raw[end] = digits[size%10]
		size /= 10
	}
	return "bytes_" + string(raw[end:])
}

func buildRuntimeTrustedSHA256ProbeELFV1(
	t *testing.T,
	helper []byte,
	input []byte,
) []byte {
	t.Helper()
	code := []byte{0x48, 0x83, 0xec, 0x20} // sub rsp,32
	leaStart := len(code)
	code = append(code, 0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi,[rip+input]
	code = append(code, 0xbe)
	code = binary.LittleEndian.AppendUint32(code, uint32(len(input)))
	code = append(code, 0x48, 0x89, 0xe2) // mov rdx,rsp
	code = append(code, 0xe8)
	callPatchAt := len(code)
	code = append(code, 0, 0, 0, 0)
	code = append(code, 0x85, 0xc0) // test eax,eax
	failurePatches := make([]int, 0, 1)
	code = append(code, 0x0f, 0x85, 0, 0, 0, 0)
	failurePatches = append(failurePatches, len(code)-4)
	code = append(code,
		0xb8, 1, 0, 0, 0, // mov eax,SYS_write
		0xbf, 1, 0, 0, 0, // mov edi,stdout
		0x48, 0x89, 0xe6, // mov rsi,rsp
		0xba, 32, 0, 0, 0, // mov edx,32
		0x0f, 0x05, // syscall
		0x48, 0x83, 0xf8, 32, // cmp rax,32
		0x0f, 0x85, 0, 0, 0, 0,
	)
	failurePatches = append(failurePatches, len(code)-4)
	code = append(code,
		0xb8, 231, 0, 0, 0, // mov eax,SYS_exit_group
		0x31, 0xff, // xor edi,edi
		0x0f, 0x05, // syscall
	)
	failureOffset := len(code)
	code = append(code,
		0xb8, 231, 0, 0, 0, // mov eax,SYS_exit_group
		0xbf, 113, 0, 0, 0, // mov edi,113
		0x0f, 0x05, // syscall
		0x0f, 0x0b, // ud2
	)
	for _, patchAt := range failurePatches {
		patchRuntimeTrustedProbeRel32V1(t, code, patchAt, failureOffset)
	}
	for len(code)%16 != 0 {
		code = append(code, 0x90)
	}
	helperOffset := len(code)
	code = append(code, helper...)
	inputOffset := len(code)
	code = append(code, input...)
	patchRuntimeTrustedProbeRel32V1(t, code, callPatchAt, helperOffset)
	patchRuntimeTrustedProbeRel32V1(t, code, leaStart+3, inputOffset)

	const (
		imageBase  = uint64(0x400000)
		codeOffset = 0x1000
	)
	image := make([]byte, codeOffset+len(code))
	copy(image[codeOffset:], code)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], imageBase+codeOffset)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], 1)
	program := image[64:120]
	binary.LittleEndian.PutUint32(program[0:4], 1)
	binary.LittleEndian.PutUint32(program[4:8], 5)
	binary.LittleEndian.PutUint64(program[16:24], imageBase)
	binary.LittleEndian.PutUint64(program[24:32], imageBase)
	binary.LittleEndian.PutUint64(program[32:40], uint64(len(image)))
	binary.LittleEndian.PutUint64(program[40:48], uint64(len(image)))
	binary.LittleEndian.PutUint64(program[48:56], 0x1000)
	return image
}

func patchRuntimeTrustedProbeRel32V1(t *testing.T, code []byte, patchAt, target int) {
	t.Helper()
	delta := int64(target) - int64(patchAt+4)
	if patchAt < 0 || patchAt+4 > len(code) || delta < -1<<31 || delta > 1<<31-1 {
		t.Fatal("runtime trusted probe rel32 is out of range")
	}
	binary.LittleEndian.PutUint32(code[patchAt:patchAt+4], uint32(int32(delta)))
}
