# Backend Web Platform Guide

Status: local building blocks for Linux HTTP services. The compiler and the standard library hold
the language part. Database clients, login code and service frameworks are separate packages.

- `lib.core.net` gives sockets, options and epoll. The other `lib.core.net.*` modules add TCP and
  UDP over IPv4 and IPv6, Unix sockets and DNS.
- `lib.core.http` writes HTTP responses into byte buffers, and `lib.core.http.*` parses and builds
  messages. `lib.core.http2` holds the HTTP/2 framing.
- `lib.core.json` and `lib.core.json.*` read and write JSON.
- `lib.core.tls` gives TLS 1.3 over the OpenSSL of the host.
- `tetra-service`, `tetra-pg`, `tetra-redis` and `tetra-auth` are packages in their own
  repositories.

## Tetra-Source Server Shape

```tetra
import lib.core.capability as capability
import lib.core.http as http
import lib.core.net as net

func main() -> Int
uses alloc, capability, io, mem:
    unsafe:
        let io_cap: cap.io = capability.io()
        let server: Int = net.socket_tcp4(io_cap)
        let nb: Int = net.set_nonblocking(server, io_cap)
        let bound: Int = net.bind_tcp4_loopback(server, 8080, io_cap)
        let listening: Int = net.listen(server, 128, io_cap)
        let epfd: Int = net.epoll_create(io_cap)
        let added: Int = net.epoll_ctl_add_read(epfd, server, io_cap)
        return 0
```

See these programs for complete patterns:

- `examples/cli/core/platform/core_net_smoke.tetra`
- `examples/cli/core/platform/core_http_smoke.tetra`
- `examples/cli/core/data/core_json_smoke.tetra`
- `benchmarks/techempower/tetra/native/server.tetra`, a complete server

## Benchmark Server

`benchmarks/techempower/tetra` is a server written in Tetra. It serves `/plaintext` and `/json`
with one process per worker, epoll, keep-alive and pipelining. The suite `backend_six` of the test
core checks its answers, its refusals and a clean stop:

```sh
bash scripts/dev/verify run backend_six
```

Benchmark files in `docs/benchmarks/` are local evidence only, not official TechEmpower
publication results. Several of them measured the PostgreSQL client of the former reference
compiler and do not describe the present server.

## Limitations

- The benchmark server has no TLS and no database endpoints.
- A high-level web framework is not a module of the standard library.
