// Linux x86-64, Zig 0.13. Match the matrix kernel and stop protocol in main.c.
const std = @import("std");
const side = 96;
const cells = side * side;

fn next(state: *u32) u32 {
    state.* = state.* *% 1664525 +% 1013904223;
    return (state.* >> 16) & 127;
}

pub fn main() !void {
    var input: [13]u8 = undefined;
    try std.io.getStdIn().reader().readNoEof(&input);
    if (input[0] != 1) return error.WrongCase;
    const repeats = std.mem.readInt(u32, input[1..5], .little);
    var state = std.mem.readInt(u32, input[5..9], .little);
    var a: [cells]u32 = undefined;
    var b: [cells]u32 = undefined;
    var c: [cells]u32 = undefined;
    for (0..cells) |i| {
        a[i] = next(&state);
        b[i] = next(&state);
    }
    var digest: u64 = 0;
    for (0..repeats) |round| {
        a[round & 63] = @intCast((digest ^ round) & 127);
        for (0..side) |row| {
            for (0..side) |col| {
                var sum: u32 = 0;
                for (0..side) |k| sum += a[row * side + k] * b[col * side + k];
                c[row * side + col] = sum;
            }
        }
        for (c, 1..) |value, i| digest +%= @as(u64, value) * i;
    }
    try std.io.getStdOut().writeAll(std.mem.asBytes(&digest));
    try std.posix.raise(std.posix.SIG.STOP);
}
