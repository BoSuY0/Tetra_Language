use std::path::Path;

const REQUIRED_SOURCES: &[&str] = &[
    "native/raw_entry.S",
    "native/broker.ld",
    "src/arena.rs",
    "src/raw_entry.rs",
    "src/rings.rs",
    "src/seccomp.rs",
    "src/seccomp_materialize.rs",
    "src/workers.rs",
];

fn main() {
    for source in REQUIRED_SOURCES {
        assert!(Path::new(source).is_file(), "missing broker source: {source}");
        println!("cargo:rerun-if-changed={source}");
    }
    println!("cargo:rustc-env=TETRA_BROKER_NETWORK_SEMANTICS=CLOSED");
    println!("cargo:rustc-env=TETRA_BROKER_SUBSTRATE_VERSION=1");
}
