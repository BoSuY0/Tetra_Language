package memrt

import "testing"

func TestLinuxX64SpanCacheLayoutAndBoundsAreExact(t *testing.T) {
	if linuxX64MemorySpanCacheClassCount != 45 ||
		linuxX64MemorySpanCacheCountsOffset != 640 ||
		linuxX64MemorySpanCacheBytesOffset != 824 ||
		linuxX64MemorySpanCacheMaxPerClass != 2 ||
		linuxX64MemorySpanCacheMaxBytes != 8*1024*1024 ||
		linuxX64MemorySpanStateEvicted != 3 {
		t.Fatal("span cache layout/bounds changed")
	}
}
