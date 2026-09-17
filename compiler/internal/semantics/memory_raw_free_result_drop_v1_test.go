package semantics

import (
	"strings"
	"testing"
)

const memoryRawFreeResultDropSourceV1 = `
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let layout = raw.Layout{bytes: 19, alignment: 8}
        let allocation = try core.allocate_raw(layout, allocator, mem)
        let result = core.free_raw(allocation, mem)
        drop(result)
    return 0
func main() -> Int:
    return 0
`

func TestMemoryRawFreeResultExplicitDropV1(t *testing.T) {
	if _, err := checkMemoryRawSource(t, memoryRawFreeResultDropSourceV1); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryRawFreeResultDropRejectsReuseV1(t *testing.T) {
	for _, suffix := range []string{"drop(result)", "let alias = result", "drop(allocation)"} {
		t.Run(suffix, func(t *testing.T) {
			source := strings.Replace(memoryRawFreeResultDropSourceV1, "        drop(result)",
				"        drop(result)\n        "+suffix, 1)
			_, err := checkMemoryRawSource(t, source)
			if err == nil || !strings.Contains(err.Error(), "consumed") &&
				!strings.Contains(err.Error(), "dropped") {
				t.Fatalf("raw free result or allocation reuse diagnostic: %v", err)
			}
		})
	}
}

func TestMemoryRawFreeResultFreedDropAndDescriptorClosureV1(t *testing.T) {
	const source = `
func worker() -> Int:
    let result = raw.FreeResult.freed
    drop(result)
    return 0
func main() -> Int:
    return 0
`
	checked, err := checkMemoryRawSource(t, source)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, descriptor := range checked.ReleaseDescriptors {
		for _, name := range []string{memoryRawFreeResultType, memoryRawAllocationType} {
			if MemoryRawReleaseDescriptorMatchesV1(name, descriptor) {
				found[name] = true
			}
		}
	}
	if len(found) != 2 {
		t.Fatalf("FreeResult cleanup lacks its payload descriptor: %v", found)
	}
	reused := strings.Replace(source, "    drop(result)", "    drop(result)\n    drop(result)", 1)
	if _, err := checkMemoryRawSource(t, reused); err == nil {
		t.Fatal("freed wrapper was reused after consumption")
	}
}

func TestMemoryRawFreeResultDropRejectsBorrowedPayloadV1(t *testing.T) {
	const source = `
func worker(result: borrow raw.FreeResult) -> Int uses mem:
    drop(result)
    return 0
func main() -> Int:
    return 0
`
	_, err := checkMemoryRawSource(t, source)
	if err == nil || !strings.Contains(err.Error(), "owned payload authority") {
		t.Fatalf("borrowed conditional payload drop: %v", err)
	}
}
