package driver

import (
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestNativeRawHelpersPreserveWriteOrderAndSignedLoads(t *testing.T) {
	const source = `
var buffer: [32]u8

func read_at(base: *mut u8, index: Int) -> i16
uses link:
    unsafe:
        return (base.offset(index as isize) as *const i16).read()

func write_at(base: *mut u8, index: Int, value: i16) -> void
uses link:
    unsafe:
        let target = base.offset(index as isize) as *mut i16
        target.write(value)

func update_at(base: *mut u8, value: i16) -> Int
uses link:
    let before = read_at(base, 14) as Int
    write_at(base, 14, value)
    return (read_at(base, 14) as Int) - before

func main() -> Int
uses link:
    buffer[13] = 95
    buffer[16] = 87
    unsafe:
        let base = buffer.ptr as *mut u8
        write_at(base, 14, -158i16)
        if update_at(base, 31101i16) != 31259:
            return 1
        if update_at(base, -30222i16) != -61323:
            return 2
    if buffer[13] != 95 || buffer[16] != 87:
        return 3
    return 0
`
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			opt := BuildOptions{Optimization: level}
			if output, code := buildAndRunWithOptions(t, source, opt); code != 0 || output != "" {
				t.Fatalf("raw access: exit %d, output %q", code, output)
			}
		})
	}
}

func TestNativeRawCopyHandlesOverlapInBothDirections(t *testing.T) {
	const source = `
typealias Block = [32]u8

var buffer: [48]u8

func transfer(dst: *mut u8, src: *const u8) -> void
uses link:
    unsafe:
        let destination = dst as *mut Block
        let source = src as *const Block
        destination.write(source.read())

func main() -> Int
uses link:
    for index in 0..<buffer.len:
        buffer[index] = index as u8
    unsafe:
        let base = buffer.ptr as *mut u8
        transfer(base.offset(8isize), base as *const u8)
        for forward in 0..<32:
            if buffer[8 + forward] != forward as u8:
                return 1
        transfer(base, base.offset(8isize) as *const u8)
        for backward in 0..<32:
            if buffer[backward] != backward as u8:
                return 2
    if buffer[40] != 40 || buffer[47] != 47:
        return 3
    return 0
`
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			opt := BuildOptions{Optimization: level}
			if output, code := buildAndRunWithOptions(t, source, opt); code != 0 || output != "" {
				t.Fatalf("raw copy: exit %d, output %q", code, output)
			}
		})
	}
}
