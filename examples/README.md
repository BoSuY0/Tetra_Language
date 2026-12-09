# Tetra examples

Browse [apps](apps/), [CLI programs](cli/), [services](services/), [actors](actors/),
[drivers](drivers/), [operating systems](os/), and [games](games/).

## Phase 9 reference projects

These examples use Tetra application code without a Go or Python runtime service. The gate
uses host tools to build fixtures and check the programs.

| Project | Local check |
| --- | --- |
| [tgrep](cli/tgrep/) | Native workers, matches across read blocks, and GDB source lines |
| [tetra-api](services/tetra-api/) | Async listener, TLS/SCRAM PostgreSQL, JSON, and RSS |
| [tetra-cluster](actors/tetra-cluster/) | Three actor nodes, typed messages, and failover |
| [tetra-os-mini](os/tetra-os-mini/) | x86-64 and ARM64 serial output, interrupts, and allocation |
| [tetra-linux-drv](drivers/tetra-linux-drv/) | kbuild, module lifecycle, ring I/O, UIO, and VFIO |
| [tetra-studio-native](apps/tetra-studio-native/) | Eco, telemetry, headless frames, and Vulkan |

See [the local gate](../scripts/release/portfolio/README.md) for prerequisites. Run individual
checks from [the command-line and server guide](../docs/guides/cli-and-servers.md)
and [the driver guide](../docs/guides/baremetal-and-linux-drivers.md).

The cluster runs a Tetra TLS broker and three Tetra actor processes. Each actor process gets
a private packet socket from its Tetra launcher. The broker binds each loopback TLS session
to an exact certificate DNS name. This example limits membership to three provisioned nodes.
The client registers a runtime monitor for each remote worker. It checks the worker's exact
identity and exit code in a system `DOWN` event while a second worker still replies. It also
checks late registration, cancellation, and the receiver's watch limit. A leaf failure reaches
its branch supervisor. The outer supervisor starts a new branch with a distinct Actor identity
and checks that the new branch completes successfully. If the node exits,
its monitors receive `NODE_DOWN`. The test cuts node 2's TLS link and makes the first
reconnect fail. The same actor process rejoins on a newer broker epoch. The client rejects its
stale actor reference and starts fresh work. The relay bounds retry to a five-second window.
It fails queued work during the outage and does not replay a write whose result is unknown.
The test then terminates node 2 and verifies work and the same restart on node 3.
The test also verifies that a replacement broker with an older epoch cannot resume the node.
The broker reads at most one fragment per peer in each turn. If a peer does not complete a
frame within one second of the first byte, the broker closes that connection. The test verifies
that healthy peers can exchange messages during fragmentation and after that connection closes.
This example uses the builtin relay protocol. The production Actor distribution contract
requires a separate integrated runtime and its accepted reports.

Build the studio from its Eco capsule. Build the renderer from the
[`tetra-surface` capsule](../packages/tetra-surface/README.md). Pipe stdout from the studio
to the renderer. Use `--once` to send one sample or run without arguments for live charts.
`TETRA_SURFACE_HEADLESS=1` validates the frame stream without opening a display.
