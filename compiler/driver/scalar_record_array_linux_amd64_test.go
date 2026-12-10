package driver

import (
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestFixedScalarRecordArrayUsesCheckedByteLayout(t *testing.T) {
	const source = `
struct Particle:
    kind: u8
    coordinate: Int
    stamp: u64

repr(C) struct WireRecord:
    kind: u8
    stamp: u64
    next: u8

var particles: [4]Particle
var wire: [2]WireRecord

pub func main() -> Int:
    if sizeof([4]Particle) != 64usize || sizeof([2]WireRecord) != 48usize:
        return 1
    particles[1] = Particle(kind: 17, coordinate: -61, stamp: 8589934592u64)
    particles[2] = Particle(kind: 23, coordinate: 204, stamp: 37u64)
    var row = particles[1]
    row.coordinate = row.coordinate + 8
    particles[1] = row
    let first = particles[1]
    let next = particles[2]
    if first.kind != 17 || first.coordinate != -53 || first.stamp != 8589934592u64:
        return 2
    if particles[1].coordinate != -53:
        return 7
    if next.kind != 23 || next.coordinate != 204 || next.stamp != 37u64:
        return 3
    let zero = particles[0]
    if zero.kind != 0 || zero.coordinate != 0 || zero.stamp != 0u64:
        return 4
    if offsetof(WireRecord, stamp) != 8usize || offsetof(WireRecord, next) != 16usize:
        return 5
    wire[1] = WireRecord(kind: 12, stamp: 4294967297u64, next: 19)
    let record = wire[1]
    if record.kind != 12 || record.stamp != 4294967297u64 || record.next != 19:
        return 6
    return 0
`
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			options := BuildOptions{MemoryRuntimePolicy: MemoryRuntimeV2, Optimization: level}
			if output, code := buildAndRunWithOptions(t, source, options); code != 0 || output != "" {
				t.Fatalf("run scalar record arrays: exit %d, output %q", code, output)
			}
		})
	}
}
