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

const SEMANTIC_MODULES: &[(&str, &str)] = &[
    ("tetra_v1_070", "src/local_ipc.rs"),
    ("tetra_v1_071", "src/membership.rs"),
    ("tetra_v1_072", "src/delivery.rs"),
    ("tetra_v1_073_handoff", "src/credential_handoff.rs"),
    ("tetra_v1_073_signer", "src/locked_signer.rs"),
    ("tetra_v1_073_tls", "src/transport_security.rs"),
    ("tetra_v1_073r", "src/remote_lifecycle.rs"),
];

fn main() {
    for source in REQUIRED_SOURCES {
        assert!(Path::new(source).is_file(), "missing broker source: {source}");
        println!("cargo:rerun-if-changed={source}");
    }
    for (configuration, source) in SEMANTIC_MODULES {
        println!("cargo:rustc-check-cfg=cfg({configuration})");
        println!("cargo:rerun-if-changed={source}");
        if Path::new(source).is_file() {
            println!("cargo:rustc-cfg={configuration}");
        }
    }
    println!("cargo:rustc-env=TETRA_BROKER_NETWORK_SEMANTICS=CLOSED");
    println!("cargo:rustc-env=TETRA_BROKER_SUBSTRATE_VERSION=1");
}
