#![deny(warnings)]

use std::io::{self, Read, Write};
use std::process::ExitCode;

const TASK_COUNT: i64 = 100_000;
const SIGSTOP_LINUX_X64: i32 = 19;

extern "C" {
    fn raise(signal: i32) -> i32;
}

async fn advance(input: i64) -> i64 {
    let first = (input * 48271 + 1) % 2147483647;
    tokio::task::yield_now().await;
    let second = (first * 48271 + 7) % 2147483647;
    tokio::task::yield_now().await;
    second
}

async fn run(rounds: i64, seed: i64) -> Result<u64, tokio::task::JoinError> {
    let mut handles = Vec::with_capacity(TASK_COUNT as usize);
    let mut digest = seed as u64;
    for round in 0..rounds {
        for index in 0..TASK_COUNT {
            handles.push(tokio::spawn(advance(seed + round + index)));
        }
        for handle in handles.drain(..) {
            digest = (digest ^ handle.await? as u64).wrapping_mul(1099511628211);
        }
    }
    Ok(digest)
}

fn main() -> ExitCode {
    let mut header = [0u8; 13];
    if io::stdin().read_exact(&mut header).is_err() {
        return ExitCode::from(2);
    }
    let rounds = i32::from_le_bytes(header[1..5].try_into().unwrap());
    let seed = u32::from_le_bytes(header[5..9].try_into().unwrap());
    if header[0] != 8 || rounds <= 0 || header[9..13] != [0; 4] {
        return ExitCode::from(2);
    }
    let Ok(runtime) = tokio::runtime::Builder::new_current_thread().build() else {
        return ExitCode::from(3);
    };
    let Ok(digest) = runtime.block_on(run(i64::from(rounds), i64::from(seed))) else {
        return ExitCode::from(3);
    };
    drop(runtime);
    let mut stdout = io::stdout().lock();
    if stdout.write_all(&digest.to_le_bytes()).is_err() || stdout.flush().is_err() {
        return ExitCode::from(2);
    }
    ExitCode::from(if unsafe { raise(SIGSTOP_LINUX_X64) } == 0 { 0 } else { 2 })
}
