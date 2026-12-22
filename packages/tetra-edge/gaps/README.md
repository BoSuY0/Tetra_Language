# Compiler and library gaps

Each program here shows one limit in a few lines. Build with the package command from
`../README.md`, or as stated in the file.

| Program | Limit | Workaround in this package |
| --- | --- | --- |
| `endpoint/` | In a capsule, `net.tcp_connect` and `net.udp_send_to` accept only literal endpoints, and no permission grants others | DNS over TCP and all connections use `net.begin_connect`, which is not checked |
| `dns_alias.t4` | `lib.core.net.dns` rejects answers that start with a CNAME | `edge.dns` parses answers itself |
| `string_view.t4` | A named String view of bytes leaks a heap copy | Pass the view directly as an argument |
| `heap_bytes.t4` | A record with a pointer never frees its `[]u8` | One name buffer per client |
| `const_i64.t4` | A module constant of type `i64` is limited to the `i32` range | Locals or smaller constants |
| `tls_server.t4` | `lib.core.http.transport` has no nonblocking server handshake | The test peer drives `lib.core.net.transport` |

Other limits without a program: `lib.core.http.session` rejects a 101 answer, so the WebSocket
client writes its own handshake. `./tetra test` refuses `-l`, so everything that needs OpenSSL,
zlib or libzstd is tested by driver programs.
