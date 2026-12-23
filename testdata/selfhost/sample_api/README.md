# Sample application

A small HTTP service made of several packages. The self-hosting tests use it where they need a real
project. It has no database: all state is in memory and ends with the process.

| Package | Purpose |
|---|---|
| `cursor` | Position of an event: `valid` and `follows` |
| `policy` | Accept, replay, gap or denied for the next event. Depends on `cursor` |
| `record` | Strict JSON objects with checked fields |
| `duplex` | WebSocket upgrade that echoes text messages. Links OpenSSL for SHA-1 |
| `status` | Typed EcoNet client of the shop mesh example. Depends on `cursor` |
| `api` | The service: `src/main.t4`, its parts, and the proxy `src/front.t4` |
| `monitor` | Control pipe over `status` |

Build and run it from the repository root:

```sh
./tetra build -l ssl -l crypto -o /path/to/api testdata/selfhost/sample_api/api
/path/to/api
```

The service prints its loopback port. With `SAMPLE_LOCAL=1` it prints `ready` and serves
`backend.sock` in the current directory for `front.t4`.

| Request | Reply |
|---|---|
| `GET /health` | `{"ok":true}` |
| `POST /orders` | The checked order. More than three copies give a failed order |
| `GET /orders` | Position and state of the first 16 orders |
| `POST /events` | 204 for the next event of the tenant, 409 for a replay or gap, 403 for another |
| `GET /feed` | The stored orders as server-sent events, then the end of the stream |
| `GET /hold` | No reply until SIGTERM or SIGINT |
| `GET /socket` | WebSocket, at most four |

`api.schema` lists the fields and limits of `main.parts/records.t4`.

`testdata/selfhost/backend_sample.t4` copies, locks, checks and builds the project. Used by
`backend_workspace`, `backend_editor`, `backend_packages`, `backend_mesh`, `backend_front`,
`backend_consumer`, `backend_ws`, `backend_builds`, the network campaigns of `tools/native_frontend`
and `scripts/release/portfolio/phase9-api.sh`.
