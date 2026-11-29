//go:build linux && amd64

package testkit

import "syscall"

// The direct observer and the seccomp-assisted observer share this list. Each
// call gets an entry and exit stop, so growth cannot disappear before a sample.
var nativeRSSCheckpointSyscallsV12 = [...]uint32{
	syscall.SYS_MMAP,
	syscall.SYS_MUNMAP,
	syscall.SYS_MPROTECT,
	syscall.SYS_MADVISE,
	syscall.SYS_MREMAP,
	syscall.SYS_BRK,
	syscall.SYS_SHMAT,
	syscall.SYS_SHMDT,
	syscall.SYS_EXIT,
	syscall.SYS_EXIT_GROUP,
	syscall.SYS_EXECVE,
	322, // execveat
}

// The event loop asks this question at every syscall stop. Derive its
// lookup table from the same inventory used to build the native filter.
var nativeRSSCheckpointTableV12 = func() []bool {
	var largest uint32
	for _, number := range nativeRSSCheckpointSyscallsV12 {
		largest = max(largest, number)
	}
	table := make([]bool, largest+1)
	for _, number := range nativeRSSCheckpointSyscallsV12 {
		table[number] = true
	}
	return table
}()

func nativeRSSMemorySyscallV10c(number uint64) bool {
	return number < uint64(len(nativeRSSCheckpointTableV12)) && nativeRSSCheckpointTableV12[number]
}

// These calls change tracing topology or can fault resident pages. They make
// the observer retain the conservative path but do not select RSS by themselves.
var nativeRSSFilterControlSyscallsV12 = [...]uint32{
	syscall.SYS_CLONE,
	syscall.SYS_FORK,
	syscall.SYS_VFORK,
	syscall.SYS_MLOCK,
	syscall.SYS_MLOCKALL,
	325, // mlock2
	435, // clone3
}
