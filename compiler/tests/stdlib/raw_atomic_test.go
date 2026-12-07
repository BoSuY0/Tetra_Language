package stdlib_test

import (
	"runtime"
	"strings"
	"testing"
)

const rawAtomicSource = `module app

func change(word: borrow ptr, memory: cap.mem) -> Int
uses mem:
    unsafe:
        core.atomic_store_i32_release(word, 41, memory)
        let old = core.atomic_exchange_i32_seq_cst(word, 7, memory)
        let mismatch = core.atomic_compare_exchange_i32_seq_cst(word, 8, 95, memory)
        let matched = core.atomic_compare_exchange_i32_seq_cst(word, 7, 42, memory)
        let added = core.atomic_fetch_add_i32_seq_cst(word, 3, memory)
        let last = core.atomic_load_i32_acquire(word, memory)
        if old != 41 || mismatch != 7 || matched != 7 || added != 42 || last != 45:
            return 3
    return 0

func exercise(memory: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator = core.memrt_allocator(memory)
        let layout = raw.Layout(bytes: 8, alignment: 8)
        let owned = try core.allocate_raw(layout, allocator, memory)
        let base = core.borrow_raw(owned)
        let word = core.ptr_add(base, OFFSET, memory)
        return change(word, memory)
    return 4

func main() -> Int
uses capability, mem:
    unsafe:
        let memory: cap.mem = core.cap_mem()
        return catch exercise(memory):
        case raw.AllocateError.invalid_layout:
            5
        case raw.AllocateError.resource_exhausted:
            6
        case raw.AllocateError.os_error(detail):
            7
    return 8
`

func TestNativeAtomicsOnOwnedRawMemory(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("authenticated raw allocation uses the Linux x86-64 runtime")
	}
	for _, row := range []struct {
		name, offset string
		status       int
	}{
		{"interior_word", "4", 0},
		{"unaligned_word", "1", 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := strings.Replace(rawAtomicSource, "OFFSET", row.offset, 1)
			program, err := buildVectorFixture(t, source, "optimized")
			if err != nil {
				t.Fatal(err)
			}
			run(t, program, row.status, "")
		})
	}
}

func TestNativeAtomicGuardsTheFullSliceWord(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("authenticated slice allocation uses the Linux x86-64 runtime")
	}
	const source = `module app

func main() -> Int
uses alloc, capability, mem:
    let bytes = core.make_u8(6)
    unsafe:
        let memory = core.cap_mem()
        core.atomic_store_i32_release(bytes.ptr, 22, memory)
        if core.atomic_load_i32_acquire(bytes.ptr, memory) != 22:
            return 3
        let tail = core.ptr_add(bytes.ptr, 4, memory)
        core.atomic_store_i32_release(tail, 84, memory)
    return 0
`
	path, err := buildVectorFixture(t, source, "normal")
	if err != nil {
		t.Fatal(err)
	}
	run(t, path, 2, "")
}

func TestNativeAtomicWordSliceUsesByteExtent(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("authenticated slice allocation uses the Linux x86-64 runtime")
	}
	const source = `module app

func main() -> Int uses alloc, capability, mem:
    let words = core.make_i32(2)
    unsafe:
        let memory = core.cap_mem()
        let second = core.ptr_add(words.ptr, 4, memory)
        core.atomic_store_i32_release(second, 87, memory)
        if words[0] != 0 || words[1] != 87:
            return 3
        let end = core.ptr_add(words.ptr, 8, memory)
        core.atomic_store_i32_release(end, 15, memory)
    return 0
`
	path, err := buildVectorFixture(t, source, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	run(t, path, 2, "")
}

func TestAtomicsRejectAReleasedRawBorrow(t *testing.T) {
	const transfer = "        return change(word, memory)"
	expired := "        drop(owned)\n" + transfer
	source := strings.Replace(rawAtomicSource, transfer, expired, 1)
	source = strings.Replace(source, "OFFSET", "4", 1)
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'word'") {
		t.Fatalf("want refusal of an atomic access through an expired borrow, got %v", err)
	}
}
