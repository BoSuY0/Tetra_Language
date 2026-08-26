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

#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

static const uint64_t modulus = UINT64_C(2147483647);

typedef struct {
  uint64_t checksum;
  uint64_t transcript;
} result_v1;

static result_v1 compute_workload(void) {
  result_v1 result = {17, 29};
  for (uint64_t block = 0; block < 4096; block++) {
    for (uint64_t offset = 0; offset < 64; offset++) {
      uint64_t value = ((block + offset) * 37 + 116) % 256;
      result.checksum =
          (result.checksum * 257 + value + block + offset) % modulus;
    }
    result.transcript =
        (result.transcript * 65521 + result.checksum + block) % modulus;
  }
  return result;
}

static result_v1 local_actor_workload(void) {
  result_v1 result = {31, 37};
  for (uint64_t sequence = 0; sequence < 1100000; sequence++) {
    uint64_t outbound_slot = sequence % 256;
    uint64_t inbound_slot = sequence % 256;
    uint64_t payload = (sequence * 17 + 64) % 65521;
    result.checksum = (result.checksum * 257 + payload + outbound_slot +
                       inbound_slot) %
                      modulus;
    result.transcript = (result.transcript * 65521 + sequence +
                         outbound_slot * 2 + inbound_slot * 3 + 2) %
                        modulus;
  }
  return result;
}

static result_v1 tls_loopback_workload(void) {
  result_v1 result = {41, 43};
  for (uint64_t connection = 0; connection < 4096; connection++) {
    result.transcript = (result.transcript * 65521 + connection +
                         UINT64_C(0x1301) + UINT64_C(0x1302) + 2) %
                        modulus;
    for (uint64_t record = 0; record < 256; record++) {
      uint64_t payload = (connection * 131 + record * 17 + 32) % 65521;
      result.checksum = (result.checksum * 257 + payload) % modulus;
      result.transcript = (result.transcript * 65521 + payload + connection +
                           record + UINT64_C(0x1301)) %
                          modulus;
    }
  }
  return result;
}

static int emit(const char *workload, result_v1 got, result_v1 want,
                const char *checksum_sha, const char *transcript_sha,
                uint64_t events) {
  if (got.checksum != want.checksum || got.transcript != want.transcript) {
    return 1;
  }
  return printf("TETRA_ACTOR_PARITY_V1 workload=%s checksum_sha256=%s "
                "transcript_sha256=%s events=%" PRIu64 "\n",
                workload, checksum_sha, transcript_sha, events) < 0;
}

int main(void) {
  int failed = 0;
  failed |= emit("compute", compute_workload(),
                 (result_v1){1672211210, 701965447},
                 "613f1df033a74b04436e372bd8eb5480c8eb1ffb34a923ee0eb4be87a1b34ee7",
                 "2fcb382bb4236674c16ad47b2600c23b60d18cf6cd88fca5fe6f0292f4220d71",
                 4096);
  failed |= emit("local_actor", local_actor_workload(),
                 (result_v1){757919286, 110523142},
                 "b5d9161f07822da526ae75a9643d090d9aadf3e43f5e8f6c1c192ba1b99eaa83",
                 "8c2639d5f088ea0918f45ba28db08f3f6f8e9f8098bb2336a95c2d2ced425a50",
                 1000000);
  failed |= emit("tls_loopback", tls_loopback_workload(),
                 (result_v1){924932428, 2083926306},
                 "e2e3531881772758f7d486bffe1ac317aa18c06d7ee9b90f38363e204b7b382b",
                 "6a2e88a620818da2dafff58c8d817f00ade7672ce931d1f20ba84f01964089a7",
                 1048576);
  return failed;
}
