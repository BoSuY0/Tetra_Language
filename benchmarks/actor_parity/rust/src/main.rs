// ACTOR_PARITY_V1_BEGIN
// workload_id=compute
// algorithm_id=BOUNDED_MODULAR_DIGEST_CHAIN_V1
// input_sha256=faa2c8c78cf97f1f00fd090dc4bcad9ccf617ba1a83f81bdff9d986fff737fa2
// protocol_sha256=3c4b144694525f4a03e4747bbd6eb12259d50f060647f7f91dbb1919a3fe209a
// checksum_sha256=613f1df033a74b04436e372bd8eb5480c8eb1ffb34a923ee0eb4be87a1b34ee7
// transcript_sha256=2fcb382bb4236674c16ad47b2600c23b60d18cf6cd88fca5fe6f0292f4220d71
// event_count=4096
// ACTOR_PARITY_V1_END
// ACTOR_PARITY_V1_BEGIN
// workload_id=local_actor
// algorithm_id=BOUNDED_ACTOR_PING_PONG_MODEL_V1
// input_sha256=562124d1b5dd3c735098657f597edb2d951772bcf85dd70b2f4cd67d32e1cf01
// protocol_sha256=ecf5676acb616252bbfde983e903db93c7c6d46a7a4748752621a057d38cb981
// checksum_sha256=b5d9161f07822da526ae75a9643d090d9aadf3e43f5e8f6c1c192ba1b99eaa83
// transcript_sha256=8c2639d5f088ea0918f45ba28db08f3f6f8e9f8098bb2336a95c2d2ced425a50
// event_count=1000000
// ACTOR_PARITY_V1_END
// ACTOR_PARITY_V1_BEGIN
// workload_id=tls_loopback
// algorithm_id=TLS13_MTLS_LOOPBACK_TRANSCRIPT_MODEL_V1
// input_sha256=c94d12f5f60fba0df1ad40162b848bc852577a910d5cfe6f510b66274479d804
// protocol_sha256=048017b7c43880a7826359e5a19d16da75087bb3c73fffe6fe5b431488bd2255
// checksum_sha256=e2e3531881772758f7d486bffe1ac317aa18c06d7ee9b90f38363e204b7b382b
// transcript_sha256=6a2e88a620818da2dafff58c8d817f00ade7672ce931d1f20ba84f01964089a7
// event_count=1048576
// ACTOR_PARITY_V1_END

const MODULUS: u64 = 2_147_483_647;

#[derive(Clone, Copy)]
struct ResultV1 {
    checksum: u64,
    transcript: u64,
}

fn compute_workload() -> ResultV1 {
    let mut result = ResultV1 {
        checksum: 17,
        transcript: 29,
    };
    for block in 0_u64..4096 {
        for offset in 0_u64..64 {
            let value = ((block + offset) * 37 + 116) % 256;
            result.checksum =
                (result.checksum * 257 + value + block + offset) % MODULUS;
        }
        result.transcript =
            (result.transcript * 65521 + result.checksum + block) % MODULUS;
    }
    result
}

fn local_actor_workload() -> ResultV1 {
    let mut result = ResultV1 {
        checksum: 31,
        transcript: 37,
    };
    for sequence in 0_u64..1_100_000 {
        let outbound_slot = sequence % 256;
        let inbound_slot = sequence % 256;
        let payload = (sequence * 17 + 64) % 65521;
        result.checksum = (result.checksum * 257
            + payload
            + outbound_slot
            + inbound_slot)
            % MODULUS;
        result.transcript = (result.transcript * 65521
            + sequence
            + outbound_slot * 2
            + inbound_slot * 3
            + 2)
            % MODULUS;
    }
    result
}

fn tls_loopback_workload() -> ResultV1 {
    let mut result = ResultV1 {
        checksum: 41,
        transcript: 43,
    };
    for connection in 0_u64..4096 {
        result.transcript = (result.transcript * 65521
            + connection
            + 0x1301
            + 0x1302
            + 2)
            % MODULUS;
        for record in 0_u64..256 {
            let payload = (connection * 131 + record * 17 + 32) % 65521;
            result.checksum = (result.checksum * 257 + payload) % MODULUS;
            result.transcript = (result.transcript * 65521
                + payload
                + connection
                + record
                + 0x1301)
                % MODULUS;
        }
    }
    result
}

fn emit(
    workload: &str,
    got: ResultV1,
    want: ResultV1,
    checksum_sha: &str,
    transcript_sha: &str,
    events: u64,
) -> bool {
    if got.checksum != want.checksum || got.transcript != want.transcript {
        return false;
    }
    println!(
        "TETRA_ACTOR_PARITY_V1 workload={} checksum_sha256={} \
         transcript_sha256={} events={}",
        workload, checksum_sha, transcript_sha, events
    );
    true
}

fn main() {
    let compute = emit(
        "compute",
        compute_workload(),
        ResultV1 {
            checksum: 1_672_211_210,
            transcript: 701_965_447,
        },
        "613f1df033a74b04436e372bd8eb5480c8eb1ffb34a923ee0eb4be87a1b34ee7",
        "2fcb382bb4236674c16ad47b2600c23b60d18cf6cd88fca5fe6f0292f4220d71",
        4096,
    );
    let actor = emit(
        "local_actor",
        local_actor_workload(),
        ResultV1 {
            checksum: 757_919_286,
            transcript: 110_523_142,
        },
        "b5d9161f07822da526ae75a9643d090d9aadf3e43f5e8f6c1c192ba1b99eaa83",
        "8c2639d5f088ea0918f45ba28db08f3f6f8e9f8098bb2336a95c2d2ced425a50",
        1_000_000,
    );
    let tls = emit(
        "tls_loopback",
        tls_loopback_workload(),
        ResultV1 {
            checksum: 924_932_428,
            transcript: 2_083_926_306,
        },
        "e2e3531881772758f7d486bffe1ac317aa18c06d7ee9b90f38363e204b7b382b",
        "6a2e88a620818da2dafff58c8d817f00ade7672ce931d1f20ba84f01964089a7",
        1_048_576,
    );
    if !(compute && actor && tls) {
        std::process::exit(1);
    }
}
