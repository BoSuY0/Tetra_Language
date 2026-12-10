use std::process::ExitCode;

const SIDE: usize = 96;
const CELLS: usize = SIDE * SIDE;
const CHUNK: usize = 16384;

extern "C" {
    fn read(fd: i32, data: *mut u8, count: usize) -> isize;
    fn write(fd: i32, data: *const u8, count: usize) -> isize;
    fn raise(signal: i32) -> i32;
}

fn next_random(state: u32) -> u32 {
    state.wrapping_mul(1664525).wrapping_add(1013904223)
}

fn read_exact(mut data: &mut [u8]) -> bool {
    while !data.is_empty() {
        let n = unsafe { read(0, data.as_mut_ptr(), data.len()) };
        if n <= 0 {
            return false;
        }
        data = &mut data[n as usize..];
    }
    true
}

fn write_all(mut data: &[u8]) -> bool {
    while !data.is_empty() {
        let n = unsafe { write(1, data.as_ptr(), data.len()) };
        if n <= 0 {
            return false;
        }
        data = &data[n as usize..];
    }
    true
}

fn echo(data: &mut [u8]) -> bool {
    loop {
        let n = unsafe { read(0, data.as_mut_ptr(), data.len()) };
        if n <= 0 {
            return n == 0;
        }
        if !write_all(&data[..n as usize]) {
            return false;
        }
    }
}

fn matrix(repeats: u32, mut state: u32) -> u64 {
    let (mut a, mut b, mut c) = ([0; CELLS], [0; CELLS], [0; CELLS]);
    for i in 0..CELLS {
        state = next_random(state);
        a[i] = (state >> 16) & 127;
        state = next_random(state);
        b[i] = (state >> 16) & 127;
    }
    let mut digest = 0u64;
    for round in 0..repeats {
        a[(round & 63) as usize] = ((digest ^ u64::from(round)) & 127) as u32;
        for row in (0..CELLS).step_by(SIDE) {
            for col in (0..CELLS).step_by(SIDE) {
                let mut sum = 0;
                for k in 0..SIDE {
                    sum += a[row + k] * b[col + k];
                }
                c[row + col / SIDE] = sum;
            }
        }
        for (i, &value) in c.iter().enumerate() {
            digest = digest.wrapping_add(u64::from(value) * (i as u64 + 1));
        }
    }
    digest
}

fn json_array(data: &[u8], mut digest: u64) -> Option<u64> {
    let (mut state, mut value) = (0, 0i32);
    let mut sign = 1;
    let whitespace = 0x100002600u64;
    for &byte in data {
        let digit = u32::from(byte).wrapping_sub(u32::from(b'0'));
        if state == 4 {
            if digit <= 9 {
                if value > 99999 {
                    return None;
                }
                value = value * 10 + digit as i32;
                continue;
            }
            digest = digest.wrapping_mul(1099511628211) ^ (sign * value + 999999) as u64;
            sign = 1;
            state = 5;
        }
        if byte <= 32 {
            if ((whitespace >> byte) & 1) == 0 || state == 3 {
                return None;
            }
            continue;
        }
        match (state, byte) {
            (0, b'[') => state = 1,
            (1 | 5, b']') => state = 6,
            (5, b',') => state = 2,
            (1 | 2, b'-') => {
                state = 3;
                sign = -1;
            }
            (1..=3, _) if digit <= 9 => {
                if digit == 0 {
                    digest = digest.wrapping_mul(1099511628211) ^ 999999;
                    sign = 1;
                    state = 5;
                } else {
                    value = digit as i32;
                    state = 4;
                }
            }
            _ => return None,
        }
    }
    (state == 6).then_some(digest)
}

fn mix(key: u32) -> u32 {
    let x = (key ^ (key >> 16)).wrapping_mul(2246822507);
    x ^ (x >> 13)
}

fn hash_table(repeats: u32, mut state: u32) -> u64 {
    const CAPACITY: usize = 1 << 20;
    const MASK: usize = CAPACITY - 1;
    let mut keys = vec![0u32; CAPACITY];
    let mut values = vec![0u32; CAPACITY];
    for key in 1..=(CAPACITY / 2) as u32 {
        let mut slot = mix(key) as usize & MASK;
        while keys[slot] != 0 {
            slot = (slot + 1) & MASK;
        }
        keys[slot] = key;
        values[slot] = (key ^ 54671) + 1;
    }
    let mut digest = 0u64;
    for _ in 0..repeats {
        for _ in 0..65536 {
            state = next_random(state);
            let key = (state >> 12) + 1;
            let mut slot = mix(key) as usize & MASK;
            let mut current = keys[slot];
            while current != 0 && current != key {
                slot = (slot + 1) & MASK;
                current = keys[slot];
            }
            if current == key {
                let value = values[slot];
                digest = digest.wrapping_add(u64::from(value));
                state ^= value;
            }
        }
    }
    digest
}

fn quick_sort(data: &mut [u32], left: isize, right: isize) {
    let (mut lo, mut hi) = (left, right);
    let pivot = data[(left + (right - left) / 2) as usize];
    while lo <= hi {
        while data[lo as usize] < pivot {
            lo += 1;
        }
        while data[hi as usize] > pivot {
            hi -= 1;
        }
        if lo <= hi {
            data.swap(lo as usize, hi as usize);
            lo += 1;
            hi -= 1;
        }
    }
    if left < hi {
        quick_sort(data, left, hi);
    }
    if lo < right {
        quick_sort(data, lo, right);
    }
}

fn sort_work(repeats: u32, mut state: u32) -> u64 {
    const COUNT: usize = 32768;
    let mut data = [0; COUNT];
    let mut digest = 0u64;
    for _ in 0..repeats {
        for value in &mut data {
            state = next_random(state);
            *value = state >> 1;
        }
        quick_sort(&mut data, 0, (COUNT - 1) as isize);
        for (i, &value) in data.iter().enumerate() {
            digest = digest.wrapping_add(u64::from(value) * (i as u64 + 1));
        }
    }
    digest
}

fn sip_hash(data: &[u32], key_delta: u64) -> u64 {
    let k0 = 0x0706050403020100 ^ key_delta;
    let k1 = 0x0f0e0d0c0b0a0908;
    let mut a = 0x736f6d6570736575 ^ k0;
    let mut b = 0x646f72616e646f6d ^ k1;
    let mut c = 0x6c7967656e657261 ^ k0;
    let mut d = 0x7465646279746573 ^ k1;
    for i in (0..=data.len() + 2).step_by(2) {
        let mut rounds = 2;
        let word = if i < data.len() {
            u64::from(data[i]) | (u64::from(data[i + 1]) << 32)
        } else if i == data.len() {
            ((data.len() as u64 * 4) & 255) << 56
        } else {
            c ^= 255;
            rounds = 4;
            0
        };
        d ^= word;
        for _ in 0..rounds {
            a = a.wrapping_add(b);
            b = b.rotate_left(13) ^ a;
            a = a.rotate_left(32);
            c = c.wrapping_add(d);
            d = d.rotate_left(16) ^ c;
            a = a.wrapping_add(d);
            d = d.rotate_left(21) ^ a;
            c = c.wrapping_add(b);
            b = b.rotate_left(17) ^ c;
            c = c.rotate_left(32);
        }
        a ^= word;
    }
    a ^ b ^ c ^ d
}

fn hash_work(repeats: u32, mut state: u32) -> u64 {
    let mut data = [0; 1024];
    for word in &mut data {
        state = next_random(state);
        *word = state >> 1;
    }
    let mut digest = 0;
    for i in 0..repeats {
        digest = sip_hash(&data, digest ^ u64::from(i));
    }
    digest
}

fn request_length() -> Option<usize> {
    const PREFIX: &[u8] = b"POST /ingest HTTP/1.1\r\nHost: localhost\r\nContent-Length: ";
    let mut header = [0; PREFIX.len() + 8];
    if !read_exact(&mut header) || !header.starts_with(PREFIX) || !header.ends_with(b"\r\n\r\n") {
        return None;
    }
    let mut length = 0;
    for byte in &header[PREFIX.len()..PREFIX.len() + 4] {
        if !byte.is_ascii_digit() {
            return None;
        }
        length = length * 10 + usize::from(byte - b'0');
    }
    (length >= 2).then_some(length)
}

fn island_http(repeats: u32, seed: u64) -> bool {
    const STATUS: &[u8] = b"HTTP/1.1 200 OK\r\nContent-Length: 8\r\n\r\n";
    let mut response = [0; STATUS.len() + 8];
    response[..STATUS.len()].copy_from_slice(STATUS);
    for _ in 0..repeats {
        let Some(length) = request_length() else {
            return false;
        };
        let mut payload = vec![0; length];
        if !read_exact(&mut payload) {
            return false;
        }
        let Some(digest) = json_array(&payload, seed) else {
            return false;
        };
        drop(payload);
        response[STATUS.len()..].copy_from_slice(&digest.to_le_bytes());
        if !write_all(&response) {
            return false;
        }
    }
    true
}

struct Particle {
    x: i32,
    y: i32,
    dx: i32,
    dy: i32,
    stamp: u64,
    group: u8,
}

fn ecs(repeats: u32, seed: u32) -> Option<u64> {
    const COUNT: u32 = 1_000_000;
    let mut particles = Vec::new();
    particles.try_reserve_exact(COUNT as usize).ok()?;
    for i in 0..COUNT {
        let key = seed.wrapping_add(i.wrapping_mul(2654435761));
        particles.push(Particle {
            x: (key & 65535) as i32,
            y: (key >> 16) as i32,
            dx: (key & 7) as i32 - 3,
            dy: ((key >> 8) & 7) as i32 - 3,
            stamp: u64::from(key) << 32 | u64::from(i),
            group: (key >> 24) as u8,
        });
    }
    for _ in 0..repeats {
        for row in &mut particles {
            row.x = (row.x + row.dx + (row.y & 7)) & 65535;
            row.y = (row.y + row.dy + (row.x & 3)) & 65535;
        }
    }
    let mut digest = u64::from(seed);
    for row in particles {
        let position = row.x as u64 | (row.y as u64) << 16;
        digest = (digest ^ position.wrapping_add(row.stamp))
            .wrapping_mul(1099511628211)
            .wrapping_add(u64::from(row.group));
    }
    Some(digest)
}

fn run() -> bool {
    let mut scratch = [0; CHUNK];
    if !read_exact(&mut scratch[..13]) {
        return false;
    }
    let repeats = u32::from_le_bytes(scratch[1..5].try_into().unwrap());
    let seed = u32::from_le_bytes(scratch[5..9].try_into().unwrap());
    let size = u32::from_le_bytes(scratch[9..13].try_into().unwrap()) as usize;
    if scratch[0] == 6 {
        return echo(&mut scratch);
    }
    if repeats == 0 || repeats > i32::MAX as u32 {
        return false;
    }
    if scratch[0] == 7 {
        return island_http(repeats, u64::from(seed));
    }
    let digest = match scratch[0] {
        1 => matrix(repeats, seed),
        2 => {
            if size > CHUNK || !read_exact(&mut scratch[..size]) {
                return false;
            }
            let mut digest = u64::from(seed);
            for i in 0..repeats {
                let Some(next) = json_array(&scratch[..size], digest ^ u64::from(i)) else {
                    return false;
                };
                digest = next;
            }
            digest
        }
        3 => hash_table(repeats, seed),
        4 => sort_work(repeats, seed),
        5 => hash_work(repeats, seed),
        9 if size == 0 => {
            let Some(digest) = ecs(repeats, seed) else {
                return false;
            };
            digest
        }
        _ => return false,
    };
    write_all(&digest.to_le_bytes())
}

fn main() -> ExitCode {
    const SIGSTOP_LINUX_X64: i32 = 19;
    ExitCode::from(if run() && unsafe { raise(SIGSTOP_LINUX_X64) } == 0 { 0 } else { 2 })
}
