//go:build linux && amd64

package evidence

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/tools/internal/verify/maps"
)

const (
	traceGetSyscallInfo = 0x420e
	traceSyscallEntry   = 1
	traceSyscallExit    = 2
	traceSyscallSeccomp = 3
	atCurrentDirectory  = -100
	traceOpenat2        = 437
	traceStatx          = 332
	traceFaccessat2     = 439
	traceRenameat2      = 316
	traceFchmodat2      = 452
	traceSetxattrat     = 463
	traceGetxattrat     = 464
	traceListxattrat    = 465
	traceRemovexattrat  = 466
)

type pathArgument struct {
	operation string
	path      string
	links     []string
	open      bool
	exclusive bool
}

// traceSyscallPhase distinguishes an ENOSYS result from a syscall entry.
func traceSyscallPhase(pid int) (byte, error) {
	var info [88]byte
	_, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, traceGetSyscallInfo,
		uintptr(pid), uintptr(len(info)), uintptr(unsafe.Pointer(&info[0])), 0, 0)
	if errno != 0 {
		return 0, errno
	}
	if binary.LittleEndian.Uint32(info[4:8]) != 0xc000003e {
		return 0, errors.New("non-x86-64 syscall ABI is not observed")
	}
	if info[0] != traceSyscallEntry && info[0] != traceSyscallExit && info[0] != traceSyscallSeccomp {
		return 0, errors.New("unknown syscall stop")
	}
	return info[0], nil
}

func traceInputRefusal(regs syscall.PtraceRegs) string {
	policy := policyForSyscall(regs.Orig_rax)
	switch regs.Orig_rax {
	case 425:
		return "io_uring was used"
	case 304:
		return "open_by_handle_at was used"
	case 303:
		return "name_to_handle_at was used"
	case syscall.SYS_PTRACE:
		return "ptrace was used by the test"
	case sysSeccomp:
		return "seccomp was used by the test"
	case syscall.SYS_PRCTL:
		if regs.Rdi == 22 {
			return "seccomp was used by the test"
		}
	case syscall.SYS_UNSHARE, sysSetns:
		return "namespace change was attempted"
	case syscall.SYS_SETUID, syscall.SYS_SETGID, syscall.SYS_SETREUID,
		syscall.SYS_SETREGID, syscall.SYS_SETRESUID, syscall.SYS_SETRESGID,
		syscall.SYS_SETFSUID, syscall.SYS_SETFSGID, syscall.SYS_SETGROUPS,
		syscall.SYS_CAPSET:
		return "credential change was attempted"
	}
	if policy.class == syscallRefuse {
		return fmt.Sprintf("unobservable syscall %s (%d) was used", policy.name, regs.Orig_rax)
	}
	return ""
}

func tracePathArguments(pid int, regs syscall.PtraceRegs) ([]pathArgument, error) {
	var args []pathArgument
	rooted := false
	add := func(operation string, dir int, address uintptr) error {
		var arg pathArgument
		var err error
		if rooted {
			arg, err = traceRootedPathArgument(pid, operation, dir, address)
		} else {
			arg, err = tracePathArgument(pid, operation, dir, address)
		}
		if err == nil && arg.path != "" {
			args = append(args, arg)
		}
		return err
	}
	fd := func(operation string, descriptor uint64) error {
		path, err := traceDescriptorPath(pid, int(int32(descriptor)))
		if err != nil {
			return err
		}
		args = append(args, pathArgument{operation: operation, path: path})
		return nil
	}
	path := func(operation string, address uint64) error {
		return add(operation, atCurrentDirectory, uintptr(address))
	}
	at := func(operation string, dir, address uint64) error {
		return add(operation, int(int32(dir)), uintptr(address))
	}
	open := func(dir int, address uintptr, flags uint64) error {
		if flags&syscall.O_CREAT != 0 {
			before := len(args)
			if err := add("create-file", dir, address); err != nil {
				return err
			}
			if len(args) != before {
				if _, err := os.Lstat(args[len(args)-1].path); !os.IsNotExist(err) {
					args = args[:before]
				} else {
					args[len(args)-1].exclusive = flags&syscall.O_EXCL != 0
				}
			}
		}
		operation := "open"
		if flags&3 != syscall.O_RDONLY || flags&syscall.O_TRUNC != 0 {
			writeOperation := "open-write"
			if flags&3 == syscall.O_RDWR {
				writeOperation = "open-readwrite"
			}
			if err := add(writeOperation, dir, address); err != nil {
				return err
			}
			if flags&3 == syscall.O_RDWR && len(args) != 0 {
				args[len(args)-1].open = true
			}
			if flags&3 == syscall.O_WRONLY || flags&3 == syscall.O_RDWR {
				return nil
			}
		}
		if flags&0x200000 != 0 { // O_PATH does not read the file.
			operation = "lookup"
		}
		if err := add(operation, dir, address); err != nil {
			return err
		}
		if len(args) != 0 {
			args[len(args)-1].open = true
		}
		return nil
	}
	var err error
	switch regs.Orig_rax {
	case syscall.SYS_OPEN:
		err = open(atCurrentDirectory, uintptr(regs.Rdi), regs.Rsi)
	case syscall.SYS_OPENAT:
		err = open(int(int32(regs.Rdi)), uintptr(regs.Rsi), regs.Rdx)
	case traceOpenat2:
		var how [24]byte
		if regs.R10 < uint64(len(how)) {
			return nil, errors.New("cannot decode openat2 arguments")
		}
		if _, err = syscall.PtracePeekData(pid, uintptr(regs.Rdx), how[:]); err != nil {
			return nil, errors.New("cannot decode openat2 arguments")
		}
		var flags uint64
		for i := 7; i >= 0; i-- {
			flags = flags<<8 | uint64(how[i])
		}
		rooted = binary.LittleEndian.Uint64(how[16:24])&0x10 != 0 // RESOLVE_IN_ROOT
		err = open(int(int32(regs.Rdi)), uintptr(regs.Rsi), flags)
	case syscall.SYS_CREAT:
		err = open(atCurrentDirectory, uintptr(regs.Rdi),
			syscall.O_CREAT|syscall.O_WRONLY|syscall.O_TRUNC)
	case syscall.SYS_MKDIR:
		err = path("create-dir", regs.Rdi)
	case syscall.SYS_MKDIRAT:
		err = at("create-dir", regs.Rdi, regs.Rsi)
	case syscall.SYS_RENAME:
		if err = path("rename-source", regs.Rdi); err == nil {
			err = path("rename-destination", regs.Rsi)
		}
	case syscall.SYS_RENAMEAT, traceRenameat2:
		if err = at("rename-source", regs.Rdi, regs.Rsi); err == nil {
			err = at("rename-destination", regs.Rdx, regs.R10)
		}
	case syscall.SYS_TRUNCATE, syscall.SYS_SETXATTR,
		syscall.SYS_LSETXATTR, syscall.SYS_REMOVEXATTR, syscall.SYS_LREMOVEXATTR:
		err = path("write", regs.Rdi)
	case syscall.SYS_GETXATTR, syscall.SYS_LGETXATTR, syscall.SYS_LISTXATTR,
		syscall.SYS_LLISTXATTR:
		err = path("xattr", regs.Rdi)
	case traceSetxattrat, traceRemovexattrat:
		err = at("write", regs.Rdi, regs.Rsi)
	case traceGetxattrat, traceListxattrat:
		err = at("xattr", regs.Rdi, regs.Rsi)
	case syscall.SYS_STAT, syscall.SYS_LSTAT, syscall.SYS_ACCESS, syscall.SYS_READLINK,
		syscall.SYS_CHDIR:
		err = path("lookup", regs.Rdi)
	case syscall.SYS_NEWFSTATAT, traceStatx, syscall.SYS_FACCESSAT, traceFaccessat2,
		syscall.SYS_READLINKAT:
		err = at("lookup", regs.Rdi, regs.Rsi)
	case syscall.SYS_GETDENTS, syscall.SYS_GETDENTS64:
		err = fd("listing", regs.Rdi)
	case syscall.SYS_EXECVE:
		err = path("execute", regs.Rdi)
	case sysExecveat:
		err = at("execute", regs.Rdi, regs.Rsi)
	case syscall.SYS_CONNECT, syscall.SYS_BIND:
		var arg pathArgument
		arg, err = traceUnixSocketPath(pid, uintptr(regs.Rsi), regs.Rdx)
		if err == nil && arg.path != "" {
			args = append(args, arg)
		}
	default:
		policy := policyForSyscall(regs.Orig_rax)
		if policy.class == syscallObserve && regs.Orig_rax != syscall.SYS_CLONE &&
			regs.Orig_rax != sysClone3 && regs.Orig_rax != syscall.SYS_PRCTL {
			return nil, fmt.Errorf("unsupported path syscall %s", policy.name)
		}
	}
	return args, err
}

func traceUnixSocketPath(pid int, address uintptr, length uint64) (pathArgument, error) {
	if length < 2 || address == 0 {
		return pathArgument{}, nil
	}
	if length > 110 {
		length = 110
	}
	data := make([]byte, int(length))
	if _, err := syscall.PtracePeekData(pid, address, data); err != nil {
		return pathArgument{}, errors.New("cannot read socket address")
	}
	if data[0] != syscall.AF_UNIX || data[1] != 0 || len(data) <= 2 || data[2] == 0 {
		return pathArgument{}, nil
	}
	name := string(data[2:])
	if index := strings.IndexByte(name, 0); index >= 0 {
		name = name[:index]
	}
	return traceRawPath(pid, "socket", atCurrentDirectory, name)
}

func tracePathArgument(pid int, operation string, dir int, address uintptr) (pathArgument, error) {
	raw, err := tracePathString(pid, address)
	if err != nil {
		return pathArgument{}, err
	}
	arg, err := traceRawPath(pid, operation, dir, raw)
	return arg, err
}

func traceRootedPathArgument(pid int, operation string, dir int,
	address uintptr) (pathArgument, error) {
	raw, err := tracePathString(pid, address)
	if err != nil || raw == "" {
		return pathArgument{}, err
	}
	var root string
	if dir == atCurrentDirectory {
		root, err = os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
	} else {
		root, err = traceDescriptorPath(pid, dir)
	}
	if err != nil || !filepath.IsAbs(root) || strings.HasSuffix(root, " (deleted)") {
		return pathArgument{}, errors.New("cannot resolve an openat2 root")
	}
	path, links, err := traceWalkBounded(root, raw, root)
	return pathArgument{operation: operation, path: path, links: links}, err
}

func traceRawPath(pid int, operation string, dir int, raw string) (pathArgument, error) {
	if raw == "" {
		return pathArgument{}, nil
	}
	base := "/"
	if !filepath.IsAbs(raw) {
		var err error
		if dir == atCurrentDirectory {
			base, err = os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
		} else {
			base, err = traceDescriptorPath(pid, dir)
		}
		if err != nil || !filepath.IsAbs(base) || strings.HasSuffix(base, " (deleted)") {
			return pathArgument{}, errors.New("cannot resolve a relative syscall path")
		}
	}
	path, links, err := traceWalkPath(base, raw)
	if err != nil {
		return pathArgument{}, err
	}
	return pathArgument{operation: operation, path: path, links: links}, nil
}

// Walk each component before cleaning so a parent step after a symlink uses
// the target's parent, as the kernel does.
func traceWalkPath(base, raw string) (string, []string, error) {
	return traceWalkBounded(base, raw, "/")
}

func traceWalkBounded(base, raw, root string) (string, []string, error) {
	if filepath.IsAbs(raw) {
		base = root
	}
	current := base
	queue := strings.Split(raw, "/")
	var links []string
	for len(queue) != 0 {
		part := queue[0]
		queue = queue[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			if current != root {
				current = filepath.Dir(current)
			}
			continue
		}
		next := filepath.Join(current, part)
		device := next == "/dev" && (len(queue) == 0 || queue[0] != "shm")
		if next == "/proc" || next == "/sys" || device {
			return filepath.Clean(filepath.Join(next, filepath.Join(queue...))), links, nil
		}
		info, err := os.Lstat(next)
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			return next, links, nil
		}
		if err != nil {
			return "", nil, fmt.Errorf("cannot inspect path %s: %w", next, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			current = next
			continue
		}
		links = append(links, next)
		if len(links) > 40 {
			return "", nil, errors.New("too many symlinks in syscall path")
		}
		target, err := os.Readlink(next)
		if err != nil {
			return "", nil, fmt.Errorf("cannot read symlink %s: %w", next, err)
		}
		if filepath.IsAbs(target) {
			current = root
		}
		queue = append(strings.Split(target, "/"), queue...)
	}
	return current, links, nil
}

func traceDescriptorPath(pid, descriptor int) (string, error) {
	path, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%d", pid, descriptor))
	if err != nil || !filepath.IsAbs(path) || strings.HasSuffix(path, " (deleted)") {
		return "", errors.New("cannot resolve a syscall descriptor")
	}
	return filepath.Clean(path), nil
}

func tracePathString(pid int, address uintptr) (string, error) {
	const limit = 4096
	var result []byte
	for len(result) < limit {
		// Do not peek across a page boundary: the next page need not be mapped.
		remaining := os.Getpagesize() - int((address+uintptr(len(result)))%uintptr(os.Getpagesize()))
		size := min(8, remaining, limit-len(result))
		buf := make([]byte, size)
		if _, err := syscall.PtracePeekData(pid, address+uintptr(len(result)), buf); err != nil {
			return "", errors.New("cannot read a syscall path")
		}
		for _, b := range buf {
			if b == 0 {
				return string(result), nil
			}
			result = append(result, b)
		}
	}
	return "", errors.New("syscall path exceeds the trace limit")
}

type pathRefusal struct {
	path, reason string
}

func tracePathResult(pid int, args []pathArgument,
	result int64) ([]PathObservation, []pathRefusal) {
	var observations []PathObservation
	var reasons []pathRefusal
	for _, arg := range args {
		for _, path := range arg.links {
			resolved, _ := filepath.EvalSymlinks(path)
			observations = append(observations, PathObservation{Operation: "lookup", Path: path,
				Resolved: resolved, Ignored: traceIgnoredPath(path)})
		}
		if arg.open && result >= 0 && !traceIgnoredPath(arg.path) {
			canonical, err := traceDescriptorPath(pid, int(result))
			if err != nil {
				reasons = append(reasons, pathRefusal{arg.path,
					"cannot resolve the opened descriptor: " + arg.path})
			} else {
				if canonical != arg.path {
					reasons = append(reasons, pathRefusal{arg.path,
						"opened descriptor differs from resolved path: " + arg.path})
				}
				arg.path = canonical
			}
		}
		item := PathObservation{Operation: arg.operation, Path: arg.path}
		if result < 0 && result >= -4095 {
			item.Errno = int(-result)
		}
		item.Ignored = traceIgnoredPath(arg.path)
		if !item.Ignored {
			if resolved, err := filepath.EvalSymlinks(arg.path); err == nil {
				item.Resolved = resolved
			}
		}
		observations = append(observations, item)
	}
	return observations, reasons
}

func traceIgnoredPath(path string) bool {
	if maps.ExcludedPath("", path, nil) {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
