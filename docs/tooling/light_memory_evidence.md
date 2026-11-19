# Local evidence for the cold light Memory leg

An ordinary sealed `verify full --cold --retain-memory-evidence` can retain
evidence for `cold.sharded-historical-soaks` when the submitted Memory tier
is `light`. The option does not change the recipe or qualify a run for
protected comparison. By default the existing runner and receipt are
unchanged.

The original Memory shard streams land directly in the private full run
directory under `memory-evidence/`, rather than being copied or rebuilt
from `results.json`. The `full.json` leg links the local manifest by length
and SHA-256. It records the actual run ID, sealed image and Git tree,
inventory bytes, and the already captured base environment, Go toolchain
and module cache digests. Each shard links its original bytes, submitted
argv, working directory and environment digest, and admission timestamps
and swap counters when available. The fresh Go test binary has a digest
only when its private file matches the identity recorded at preparation.
Artifact hashing happens after the named shards finish, outside the
measurement loop.

The original Go output includes the light tier marker and the observer's
reported live counters, VmHWM and native exit when it reached that report.
The native boundary stdout bytes are not separately kept by the light
observer. The recorded shard process status is not a per-test exit.
Submitted affinity is visible in the command; actual native argv, binary
bytes, kernel placement, and independently approved family revision and
custody remain unresolved.

The local manifest cannot report a pass. A failure requires a unique named
Go run, explicit failure output and terminal from its bound shard; an
aggregate exit alone does not qualify. It remains visible if an unrelated
shard is lost. Missing, unmeasured or ambiguous data do not become success.
These records do not alter the original full run's result.

Historical exact and the `short` exact-observer variant are not supported
by this option. The standalone exact sharder still writes its original
Go streams and smaps/sample log when available, but lacks the sealed
full-run binding here. Equal light and exact case IDs do not establish
equal revisions or observations.
