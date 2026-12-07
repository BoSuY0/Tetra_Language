package linkcore

import "tetra_language/compiler/internal/backend/x64"

type cImportRelocation struct {
	at     int
	name   string
	direct bool
}

var windowsSystemSymbols = map[string]string{
	"BCryptGenRandom": "bcrypt",

	"CloseHandle": "kernel32", "CreateThread": "kernel32",
	"GetCurrentThreadId": "kernel32", "GetExitCodeThread": "kernel32",
	"GetLastError": "kernel32", "WaitForSingleObject": "kernel32",
	"GetProcessHeap": "kernel32", "HeapAlloc": "kernel32", "HeapFree": "kernel32",
	"lstrlenA":     "kernel32",
	"VirtualAlloc": "kernel32", "VirtualFree": "kernel32", "VirtualProtect": "kernel32",
	"CreateIoCompletionPort": "kernel32", "GetQueuedCompletionStatus": "kernel32",
	"PostQueuedCompletionStatus": "kernel32",

	"WSAStartup": "ws2_32", "WSACleanup": "ws2_32", "WSAGetLastError": "ws2_32",
	"WSASocketW": "ws2_32", "WSARecv": "ws2_32", "WSASend": "ws2_32",
	"bind": "ws2_32", "closesocket": "ws2_32", "connect": "ws2_32",
	"getsockname": "ws2_32", "listen": "ws2_32", "accept": "ws2_32",
}

var darwinSystemSymbols = map[string]bool{
	"read": true, "write": true, "close": true, "exit": true, "_exit": true,
	"calloc": true, "malloc": true, "realloc": true, "free": true,
	"mmap": true, "munmap": true, "mprotect": true, "madvise": true,
	"clock_gettime": true, "getpid": true, "puts": true,
}

func platformImportName(target, symbol string) (string, bool) {
	switch target {
	case "windows-x64":
		dll, ok := windowsSystemSymbols[symbol]
		return dll + "." + symbol, ok
	case "macos-x64":
		return "_" + symbol, darwinSystemSymbols[symbol]
	default:
		return "", false
	}
}

// BindPlatformCImports translates checked C call and address relocations to
// loader-bound slots. A direct call reaches a shared tail jump. A C function
// address uses the slot directly, preserving pointer identity.
func BindPlatformCImports(result *Result) error {
	thunks := make(map[string]int)
	for _, imported := range result.cImports {
		if !imported.direct {
			result.IATRelocs = append(result.IATRelocs, IATDisp32Reloc{
				At: imported.at, Name: imported.name,
			})
			continue
		}
		offset, ok := thunks[imported.name]
		if !ok {
			offset = len(result.Text)
			result.Text = append(result.Text, 0xff, 0x25, 0, 0, 0, 0) // jmp [rip+slot]
			result.IATRelocs = append(result.IATRelocs, IATDisp32Reloc{
				At: offset + 2, Name: imported.name,
			})
			thunks[imported.name] = offset
		}
		if err := x64.PatchRel32(result.Text, imported.at, offset); err != nil {
			return err
		}
	}
	return nil
}
