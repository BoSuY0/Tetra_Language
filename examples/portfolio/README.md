# Tetra portfolio projects

These examples use Tetra application code. The gate uses host tools to build test fixtures
and check the resulting programs. It needs neither a Python API backend nor a Go HTTP server.

| Project | Local check |
| --- | --- |
| `tgrep` | Two native workers, literal matches across read blocks, and GDB source lines |
| `tetra-api` | Async listener, private Unix socket, TLS/SCRAM PostgreSQL, JSON, and RSS |
| `tetra-cluster` | Three actor nodes, typed messages, restart, and node failover |
| `tetra-os-mini` | x86-64 and ARM64 serial output, interrupts, and a fixed-page allocator |
| `tetra-linux-drv` | kbuild, module lifecycle, ring I/O, UIO mmap, and VFIO version ioctl |
| `tetra-studio-native` | Eco package, kernel telemetry, headless frames, and Vulkan swapchain |

See [the local gate](../../scripts/release/v1_0/README.md) for prerequisites. Run individual
checks from [the command-line and server guide](../../docs/guides/cli-and-servers.md)
and [the driver guide](../../docs/guides/baremetal-and-linux-drivers.md).

The cluster uses the compiler's existing `actor-net` broker and node launcher. Each
remote exit message comes from a local actor monitor on the node that owns the worker.
If that node goes down, the client handles a separate runtime `NODE_DOWN` event.
The test disconnects node 2 and sends new work to node 3.

Build the studio from its Eco capsule. Build the renderer from the
[`tetra-surface` capsule](../../packages/tetra-surface/README.md). Pipe stdout from the studio
to the renderer. Use `--once` to send one sample or run without arguments for live charts.
`TETRA_SURFACE_HEADLESS=1` validates the frame stream without opening a display.
