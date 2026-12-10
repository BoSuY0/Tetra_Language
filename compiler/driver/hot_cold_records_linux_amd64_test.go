package driver

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestHotColdRecordsKeepColdValuesAcrossNativeUpdates(t *testing.T) {
	const source = `module rows

struct Record:
    x: Int
    y: Int
    stamp: u64
    origin: u64
    c: u64
    d: u64
    e: u64
    f: u64
    g: u64

var data: [19]Record

func update() -> void:
    for i in 0..<data.len:
        var row = data[i]
        row.x = row.x + 3
        row.y = row.x ^ row.y
        data[i] = row

pub func main() -> Int:
    for i in 0..<data.len:
        data[i] = Record(x: i, y: i + 11, stamp: 9000000000u64 + i as u64,
            origin: (101 * i) as u64, c: 3u64, d: 4u64, e: 5u64, f: 6u64, g: 7u64)
    update()
    if data[17].stamp != 9000000017u64 || data[8].origin != 808u64 || data[18].g != 7u64:
        return 1
    for index in 0..<data.len:
        if data[index].x != index + 3 || data[index].y != ((index + 3) ^ (index + 11)):
            return 2
    return 0
`
	root := t.TempDir()
	entry := filepath.Join(root, "rows.tetra")
	writeTestFiles(t, root, map[string]string{"rows.tetra": source})
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, "rows-"+string(level))
			opt := BuildOptions{Optimization: level, MemoryRuntimePolicy: MemoryRuntimeV2}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("update exited %d: %q", status, output)
			}
		})
	}
}
