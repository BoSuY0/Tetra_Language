# Package registry

`tetrahub` is the registry server for signed packages, together with the commands that publish to
it and the local distribution store. The compiler has none of this: it resolves, fetches, verifies
and caches packages. Build the program from the root of the repository:

```sh
./tetra build -I tetra-compiler -I . -l ssl -l crypto -o tetrahub tools/tetrahub/main.t4
```

Without `-l ssl -l crypto` everything works except a server with `--tls-cert`.

| Command | What it does |
| --- | --- |
| `tetrahub login` | check `TETRA_REGISTRY_TOKEN` and keep it for this registry |
| `tetrahub publish --key FILE --package FILE` | sign a package and upload it |
| `tetrahub publish --registry DIR --package FILE` | copy a package into a local registry |
| `tetrahub download --registry DIR` | take a package from a local registry |
| `tetrahub serve --publishers FILE` | answer `tetra` and `tetrahub` over HTTP or TLS 1.3 |
| `tetrahub store publish` and `store download` | the same for a distribution store |
| `tetrahub store mirror` and `store fetch` | copy a package from a store or a web address |

`tetrahub COMMAND --help` lists the options of a command. The exit status is 0 for success, 1 for a
failure and 2 for wrong options. The environment gives the secrets and defaults:

- `TETRA_HUB_TOKEN`: the token that the server expects.
- `TETRA_REGISTRY` and `TETRA_REGISTRY_TOKEN`: the registry and its token for a publisher.
- `TETRA_PUBLISH_KEY`: the file of the publisher key, if `--key` is absent.

[Developer workflows](../../docs/tooling/developer_workflows.md#run-a-registry) show how to run a
registry, and [Eco publishing](../../docs/spec/policy/eco_publishing_v1.md) defines the metadata.

## Files

| File | Contents |
| --- | --- |
| [main.t4](main.t4) | the commands |
| [serve.t4](serve.t4) | the server: at most four request processes and immutable versions |
| [transport.t4](transport.t4) | the connection of a request; a process of its own holds the TLS key |
| [publisher.t4](publisher.t4) | the session, the signature and the upload |
| [store.t4](store.t4) | the local registry and the distribution store |
| [metadata.t4](metadata.t4) | `metadata.json` of a store |

## Compiler modules

The rules of packages have one owner in the compiler, and the program imports them:

- `driver.archive`, `capsule`, `package_cache`, `projects`: read and check a package.
- `driver.release`, `registry`, `origins`: the signature, the routes and names of a registry.
- `driver.transport`, `httpd`, `endpoint`: the HTTP client, the server parser and addresses.
- `driver.document`, `structured`, `toon_reader`, `fields`, `spelling`: JSON, TOON and text.
- `driver.flags`, `environment`, `output`, `paths`, `temporary`: options, messages and files.
- `link.image`, `link.json`: the output buffer.
- `runtime.files`, `entries`, `host`, `process`, `stream`, `control`, `deflate`, `targets`,
  `version`: files, processes and version numbers.

It contains the lexer of the language, which reads manifests, but neither its parser and checker
nor the code generator.

## Tests

```sh
bash scripts/dev/verify run hub registry eco usage backend_packages
```
