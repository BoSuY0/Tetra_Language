# Control-seal CaptureReady credential-role successor v1

Owner: V1-100

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v82.json`
- SHA-256: `0c5acdfe7bcec3b19a5a6d4b191dd7e6593a6f691690f13621f914f86895adb3`

## Observed contradiction

V82 correctly adds the exact Ready kernel observation and process-state
preimage. Its L12 replay profile then requires one credential equality chain
that includes the candidate Ready packet, the candidate Hello packet and the
candidate trace-request packet.

Those packets have two real senders. C15 receives Ready and Hello from the
protected candidate child. The controller creates the candidate trace request,
sends it to the trace authority and transfers the candidate pidfd as one right.
The exact trace transcript therefore records the controller kernel credential
for the candidate request. The pidfd describes the candidate, but it does not
change the packet sender.

A protected candidate child and its controller have different process IDs.
Thus, a valid C15 execution cannot satisfy the L12 requirement that the Ready
candidate credential equal the trace-request controller credential. Omitting
that equality would violate L12. Enforcing it would reject every valid
execution. C15, L12 and V82 remain immutable historical inputs.

## L13 credential roles

`docs/contracts/release/control-seal-evidence-launch-receipt.v13.schema.json`
retains every L12 field and constraint except the schema identifier and the
CaptureReady replay profile. `ControlSealCaptureReadyReplayV3` requires:

- Ready credential equality with the C15 bootstrapped candidate PID, UID and
  GID and the preserved candidate Hello credential;
- the candidate trace-request credential to have role
  `CONTROLLER_NOT_CANDIDATE`;
- independent replay of that request credential through the exact signed trace
  transcript as the controller credential;
- rejection of any attempt to use a controller, response, finalize or
  attestation credential as the Ready credential.

No packet field, process-state field, wire record, digest preimage or downstream
replay step is removed.

## Independent replay

Before technical promotion, the independent validator must:

1. Parse the exact L13 Ready wire and kernel observation.
2. Compare the Ready credential with the bootstrapped candidate and candidate
   Hello credential.
3. Reconstruct the exact candidate and worker trace requests, responses,
   finalize packet and signed authority attestation.
4. Require both trace requests and finalize to carry the one controller
   credential already authenticated by the trace transcript.
5. Require the Ready candidate PID to differ from the controller request PID.
6. Continue the retained reauthentication, TRACE process identity, starttime,
   trace-state, two-pass S3, maps, terminal-state, deadline and downstream
   digest replay.

## Required negative coverage

The implementation, producer and validator must reject:

- equality between the candidate Ready PID and controller trace-request PID;
- a Ready credential that differs from the bootstrapped candidate or candidate
  Hello;
- a trace request that is not authenticated as a controller packet;
- substitution of any trace request, response, finalize or attestation
  credential for the Ready credential;
- an old C15/L12 active profile;
- promotion before complete L13 credential-role and retained deferred replay;
- a producer-selected verdict, restamp, retry or compatibility fallback.

## Invalidation and continuation

The repair source remains `V1-042S#implementation`. V83 invalidates that phase
and its exact transitive phase descendants. It preserves completed work outside
that closure and all immutable V82 inputs. Existing C15/L12 product work is
reusable where L13 retains it, but V82 product evidence is not reusable for the
active lineage.

The active chain is `C15->L13->S3->X3->Y2->V3`. The next canonical phase
remains `V1-042S#implementation`.
