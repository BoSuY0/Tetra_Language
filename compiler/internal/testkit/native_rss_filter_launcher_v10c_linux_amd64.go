//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const nativeRSSFilterUnavailableV10c = "native_rss_filter_unavailable\n"

// The launcher installs a per-child observation filter, then execs the original
// subject unchanged. Its address space is never part of the RSS measurement.
// The filter allows every syscall. Selected calls also notify the ptracer.
func nativeRSSFilterLauncherV10c(t *testing.T, subject, argv0 string) string {
	t.Helper()
	return nativeRSSFilterLauncherWithCallsV19(t, subject, argv0,
		append(append([]uint32(nil), nativeRSSCheckpointSyscallsV12[:]...),
			nativeRSSFilterControlSyscallsV12[:]...))
}

func nativeRSSFilterLauncherWithCallsV19(
	t *testing.T, subject, argv0 string, calls []uint32,
) string {
	t.Helper()
	var filter []byte
	instruction := func(code uint16, jt, jf byte, value uint32) {
		var bytes [8]byte
		binary.LittleEndian.PutUint16(bytes[:], code)
		bytes[2], bytes[3] = jt, jf
		binary.LittleEndian.PutUint32(bytes[4:], value)
		filter = append(filter, bytes[:]...)
	}
	instruction(0x20, 0, 0, 4)          // LD seccomp_data.arch
	instruction(0x15, 1, 0, 0xc000003e) // JEQ AUDIT_ARCH_X86_64
	instruction(0x06, 0, 0, 0x7ff00000) // unknown ABIs notify the ptracer too
	instruction(0x20, 0, 0, 0)          // LD seccomp_data.nr
	notify := func(number uint32) {
		instruction(0x15, 0, 1, number)
		instruction(0x06, 0, 0, 0x7ff00000) // SECCOMP_RET_TRACE, data=0
	}
	for _, number := range calls {
		notify(number)
	}
	instruction(0x06, 0, 0, 0x7fff0000) // SECCOMP_RET_ALLOW
	return nativeRSSFilterLauncherWithProgramV7(t, subject, argv0, filter)
}

// nativeRSSFilterLauncherWithProgramV7 builds the launcher around a complete
// seccomp filter program, given as its 8-byte instructions in order.
func nativeRSSFilterLauncherWithProgramV7(
	t *testing.T, subject, argv0 string, filter []byte,
) string {
	t.Helper()
	const dataBase = uint64(0x402000)
	var data []byte
	put := func(bytes []byte) uint64 {
		address := dataBase + uint64(len(data))
		data = append(data, bytes...)
		return address
	}
	word := func(value uint64) []byte {
		var bytes [8]byte
		binary.LittleEndian.PutUint64(bytes[:], value)
		return bytes[:]
	}
	path := put(append([]byte(subject), 0))
	argument := put(append([]byte(argv0), 0))
	var environment []uint64
	for _, value := range os.Environ() {
		environment = append(environment, put(append([]byte(value), 0)))
	}
	argv := put(append(word(argument), word(0)...))
	envp := dataBase + uint64(len(data))
	for _, address := range append(environment, 0) {
		put(word(address))
	}
	filterAddress := put(filter)
	var program [16]byte
	binary.LittleEndian.PutUint16(program[:], uint16(len(filter)/8))
	binary.LittleEndian.PutUint64(program[8:], filterAddress)
	programAddress := put(program[:])
	retryDelay := put(append(word(0), word(2_000_000)...)) // timespec, 2 ms
	unavailable := put([]byte(nativeRSSFilterUnavailableV10c))
	execFailure := put([]byte("native_rss_filter_exec_failed\n"))
	var code []byte
	imm32 := func(op byte, value uint32) {
		code = append(code, op)
		var bytes [4]byte
		binary.LittleEndian.PutUint32(bytes[:], value)
		code = append(code, bytes[:]...)
	}
	imm64 := func(op byte, value uint64) {
		code = append(code, 0x48, op)
		code = append(code, word(value)...)
	}
	call := func(number uint32) {
		imm32(0xb8, number)
		code = append(code, 0x0f, 0x05)
	}
	jump := func(op ...byte) int {
		code = append(code, op...)
		code = append(code, 0, 0, 0, 0)
		return len(code) - 4
	}
	patch := func(at, dest int) {
		binary.LittleEndian.PutUint32(code[at:], uint32(dest-at-4))
	}
	failed := func() int {
		code = append(code, 0x48, 0x85, 0xc0)
		return jump(0x0f, 0x88)
	}
	imm32(0xbf, 38) // PR_SET_NO_NEW_PRIVS, local to this child
	imm32(0xbe, 1)
	code = append(code, 0x31, 0xd2, 0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0)
	call(syscall.SYS_PRCTL)
	firstFailure := failed()
	imm32(0xbf, 22) // PR_SET_SECCOMP
	imm32(0xbe, 2)  // SECCOMP_MODE_FILTER
	imm64(0xba, programAddress)
	call(syscall.SYS_PRCTL)
	secondFailure := failed()
	// The launcher itself started, but a concurrent fork can still hold a
	// writer for the subject. Match RetryLaunch and retry only ETXTBSY.
	imm32(0xbb, 100) // mov ebx, retries; syscalls preserve rbx
	execAt := len(code)
	imm64(0xbf, path)
	imm64(0xbe, argv)
	imm64(0xba, envp)
	call(syscall.SYS_EXECVE)
	code = append(code, 0x48, 0x83, 0xf8, byte(256-syscall.ETXTBSY)) // cmp rax, -ETXTBSY
	notBusy := jump(0x0f, 0x85)
	code = append(code, 0xff, 0xcb) // dec ebx
	exhausted := jump(0x0f, 0x88)
	imm64(0xbf, retryDelay)
	code = append(code, 0x31, 0xf6) // xor esi, esi
	call(syscall.SYS_NANOSLEEP)
	patch(jump(0xe9), execAt)
	patch(notBusy, len(code))
	patch(exhausted, len(code))
	finish := func(address uint64, length, exit uint32) {
		imm32(0xbf, 2)
		imm64(0xbe, address)
		imm32(0xba, length)
		call(syscall.SYS_WRITE)
		imm32(0xbf, exit)
		call(syscall.SYS_EXIT_GROUP)
		code = append(code, 0x0f, 0x0b)
	}
	finish(execFailure, uint32(len("native_rss_filter_exec_failed\n")), 126)
	for _, at := range []int{firstFailure, secondFailure} {
		patch(at, len(code))
	}
	finish(unavailable, uint32(len(nativeRSSFilterUnavailableV10c)), 125)
	image := make([]byte, 8192+len(data))
	copy(image, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	u16 := func(at int, value uint16) { binary.LittleEndian.PutUint16(image[at:], value) }
	u32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(image[at:], value) }
	u64 := func(at int, value uint64) { binary.LittleEndian.PutUint64(image[at:], value) }
	u16(16, 2)
	u16(18, 62)
	u32(20, 1)
	u64(24, 0x401000)
	u64(32, 64)
	u16(52, 64)
	u16(54, 56)
	u16(56, 3)
	for index, segment := range []struct {
		offset, address, size uint64
		flags                 uint32
	}{{0, 0x400000, 8192, 5}, {8192, dataBase, uint64(len(data)), 4}} {
		at := 64 + index*56
		u32(at, 1)
		u32(at+4, segment.flags)
		u64(at+8, segment.offset)
		u64(at+16, segment.address)
		u64(at+32, segment.size)
		u64(at+40, segment.size)
		u64(at+48, 4096)
	}
	u32(176, 0x6474e551) // PT_GNU_STACK, read/write without execute
	u32(180, 6)
	u64(224, 16)
	copy(image[4096:], code)
	copy(image[8192:], data)
	output := filepath.Join(t.TempDir(), "rss-filter-launcher")
	if err := os.WriteFile(output, image, 0o700); err != nil {
		t.Fatal(err)
	}
	return output
}
