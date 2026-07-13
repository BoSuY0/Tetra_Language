package memrt

import "testing"

func TestLinuxX64LargeCacheLayoutAndBoundsAreExact(t *testing.T) {
	if linuxX64MemoryLargeCacheCountOffset != 512 ||
		linuxX64MemoryLargeCacheBytesOffset != 520 ||
		linuxX64MemoryLargeCacheMaxCount != 16 ||
		linuxX64MemoryLargeCacheMaxBytes != 32*1024*1024 ||
		linuxX64MemoryDirectStateDecommitted != 4 ||
		linuxX64MemoryDirectStateEvicted != 5 ||
		linuxX64MemoryLargeCacheCountOffset <
			linuxX64MemorySpanCacheBytesOffset+8 ||
		linuxX64MemoryLargeCacheBytesOffset+8 >
			linuxX64MemoryRemoteShardBytes {
		t.Fatal("large direct cache layout/bounds changed")
	}
}
