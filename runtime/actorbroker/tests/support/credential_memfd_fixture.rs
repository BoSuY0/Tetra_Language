use std::os::raw::{c_char, c_int, c_void};

const MFD_CLOEXEC: u32 = 0x0001;
const MFD_ALLOW_SEALING: u32 = 0x0002;
const F_ADD_SEALS: c_int = 1033;
const REQUIRED_SEALS: c_int = 0x000f;

extern "C" {
    fn memfd_create(name: *const c_char, flags: u32) -> c_int;
    fn write(fd: c_int, buffer: *const c_void, bytes: usize) -> isize;
    fn lseek(fd: c_int, offset: i64, whence: c_int) -> i64;
    fn fcntl(fd: c_int, command: c_int, argument: c_int) -> c_int;
    fn close(fd: c_int) -> c_int;
}

pub struct SealedCredentialFixtureV1 {
    pub fd: c_int,
    pub public_header: [u8; 320],
    pub total_bytes: u32,
}

impl Drop for SealedCredentialFixtureV1 {
    fn drop(&mut self) {
        if self.fd >= 0 {
            // SAFETY: fd is the sole owned descriptor and is closed once here.
            unsafe {
                close(self.fd);
            }
            self.fd = -1;
        }
    }
}

pub fn create_sealed_credential_fixture_v1(case_id: u32) -> SealedCredentialFixtureV1 {
    assert!((1..=65_535).contains(&case_id));
    let mut seed_input = [0u8; 64];
    let domain = b"tetra.credential-test-seed.v1\0";
    seed_input[..domain.len()].copy_from_slice(domain);
    seed_input[domain.len()..domain.len() + 4].copy_from_slice(&case_id.to_be_bytes());
    let mut seed = sha256_small(&seed_input[..domain.len() + 4]);

    let mut bundle = [0u8; 368];
    bundle[0..8].copy_from_slice(b"T4TLSC01");
    bundle[8..10].copy_from_slice(&1u16.to_be_bytes());
    bundle[10..12].copy_from_slice(&320u16.to_be_bytes());
    bundle[16..20].copy_from_slice(&368u32.to_be_bytes());
    bundle[20..24].copy_from_slice(&320u32.to_be_bytes());
    bundle[24..28].copy_from_slice(&1u32.to_be_bytes());
    bundle[28..32].copy_from_slice(&328u32.to_be_bytes());
    bundle[32..36].copy_from_slice(&1u32.to_be_bytes());
    bundle[36..40].copy_from_slice(&336u32.to_be_bytes());
    bundle[40..44].copy_from_slice(&32u32.to_be_bytes());
    bundle[48..64].copy_from_slice(&[
        0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4,
        0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00,
    ]);
    bundle[64..68].copy_from_slice(&1u32.to_be_bytes());
    bundle[72..80].copy_from_slice(&2u64.to_be_bytes());
    bundle[80..88].copy_from_slice(&3u64.to_be_bytes());
    bundle[88..96].copy_from_slice(&4u64.to_be_bytes());
    bundle[96..104].copy_from_slice(&10u64.to_be_bytes());
    bundle[104..112].copy_from_slice(&20u64.to_be_bytes());
    for (index, chunk) in bundle[112..304].chunks_exact_mut(32).enumerate() {
        chunk.fill(index as u8 + 1);
    }
    bundle[320] = 0x30;
    bundle[328] = 0x30;
    bundle[336..368].copy_from_slice(&seed);

    let mut public_header = [0u8; 320];
    public_header.copy_from_slice(&bundle[..320]);
    let name = b"tetra-v1-credential-test\0";
    // SAFETY: name is NUL-terminated and points to stable stack bytes for the call.
    let fd = unsafe {
        memfd_create(
            name.as_ptr().cast::<c_char>(),
            MFD_CLOEXEC | MFD_ALLOW_SEALING,
        )
    };
    assert!(fd >= 0, "memfd_create failed");
    // SAFETY: bundle is an initialized fixed array and fd is open for the exact write.
    let written = unsafe { write(fd, bundle.as_ptr().cast::<c_void>(), bundle.len()) };
    assert_eq!(written, bundle.len() as isize, "short credential write");
    // SAFETY: fd is open and offset zero is representable.
    let rewound = unsafe { lseek(fd, 0, 0) };
    assert_eq!(rewound, 0, "credential rewind failed");
    // SAFETY: fd is open and F_ADD_SEALS accepts the fixed integer seal mask.
    let sealed = unsafe { fcntl(fd, F_ADD_SEALS, REQUIRED_SEALS) };
    assert_eq!(sealed, 0, "credential seal failed");

    seed.fill(0);
    seed_input.fill(0);
    bundle[336..368].fill(0);
    assert!(seed.iter().all(|byte| *byte == 0));
    assert!(bundle[336..368].iter().all(|byte| *byte == 0));
    SealedCredentialFixtureV1 {
        fd,
        public_header,
        total_bytes: 368,
    }
}

fn sha256_small(input: &[u8]) -> [u8; 32] {
    assert!(input.len() < 56);
    const K: [u32; 64] = [
        0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5,
        0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
        0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
        0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
        0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc,
        0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
        0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
        0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
        0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
        0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
        0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3,
        0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
        0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
        0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
        0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
    ];
    let mut block = [0u8; 64];
    block[..input.len()].copy_from_slice(input);
    block[input.len()] = 0x80;
    block[56..64].copy_from_slice(&((input.len() as u64) * 8).to_be_bytes());
    let mut words = [0u32; 64];
    for index in 0..16 {
        words[index] = u32::from_be_bytes(
            block[index * 4..index * 4 + 4]
                .try_into()
                .expect("word"),
        );
    }
    for index in 16..64 {
        let s0 = words[index - 15].rotate_right(7) ^
            words[index - 15].rotate_right(18) ^ (words[index - 15] >> 3);
        let s1 = words[index - 2].rotate_right(17) ^
            words[index - 2].rotate_right(19) ^ (words[index - 2] >> 10);
        words[index] = words[index - 16]
            .wrapping_add(s0)
            .wrapping_add(words[index - 7])
            .wrapping_add(s1);
    }
    let mut state = [
        0x6a09e667u32, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
        0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
    ];
    let mut work = state;
    for index in 0..64 {
        let s1 = work[4].rotate_right(6) ^ work[4].rotate_right(11) ^
            work[4].rotate_right(25);
        let choose = (work[4] & work[5]) ^ (!work[4] & work[6]);
        let temp1 = work[7]
            .wrapping_add(s1)
            .wrapping_add(choose)
            .wrapping_add(K[index])
            .wrapping_add(words[index]);
        let s0 = work[0].rotate_right(2) ^ work[0].rotate_right(13) ^
            work[0].rotate_right(22);
        let majority = (work[0] & work[1]) ^ (work[0] & work[2]) ^
            (work[1] & work[2]);
        let temp2 = s0.wrapping_add(majority);
        work = [
            temp1.wrapping_add(temp2),
            work[0],
            work[1],
            work[2],
            work[3].wrapping_add(temp1),
            work[4],
            work[5],
            work[6],
        ];
    }
    for index in 0..8 {
        state[index] = state[index].wrapping_add(work[index]);
    }
    let mut output = [0u8; 32];
    for index in 0..8 {
        output[index * 4..index * 4 + 4].copy_from_slice(&state[index].to_be_bytes());
    }
    block.fill(0);
    words.fill(0);
    work.fill(0);
    state.fill(0);
    output
}
