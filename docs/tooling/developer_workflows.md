# Developer tools

These workflows use a local Linux x86-64 build of `tetra`. Run `bash scripts/dev/bootstrap.sh`
from the repository to build it.

## Editor

Open a capsule or a folder that contains `Tetra.workspace`. `tetra lsp --stdio` reads the members,
their source roots, and their dependencies. The server uses saved files and unsaved changes.
Run `tetra add` or `tetra update` first if a registry or Git dependency is absent from the cache.
The editor does not download packages. It can navigate to an external dependency, but rename does
not edit installed packages or files outside the workspace.

The VS Code extension is in `editors/vscode`. It provides syntax highlighting, the language server,
formatting, and debug commands for CodeLLDB and C/C++. See the extension README for local setup.
For the Tree-sitter grammar in `editors/tree-sitter-tetra`, run `tree-sitter generate` and
`tree-sitter test` from that directory.

## Build, run, test, and document

```sh
tetra new app example
cd example
tetra run --release -- one 'two words'
tetra run -O0 -g
tetra test -run 'parse' --jobs 4 --timeout 5s
tetra bench -run 'parse' --iterations 5000
tetra doc -o API.md --html API.html
```

The additional templates are `lib`, `workspace`, `driver-linux`, and `driver-freestanding`.
`tetra workspace build` accepts the same optimization flags as `tetra build`. Use
`tetra workspace test -run PATTERN` to filter each member's tests.

`tetra test` builds one runner per selected package under `.tetra_cache/test` and runs each test
in a separate process. It shows captured output on failure. Use `--nocapture` to show output
from successful tests. If you request a JSON or TOON report, program output goes to stderr.
Multi-case source runners use Linux x86-64. A `bench "name":` block uses the same syntax as a
test block. The benchmark reports the average time per iteration, including process startup.

Write documentation with `///` above a declaration. A fenced `tetra` example can contain
statements that use declarations from the documented file, or a complete program with `main`.
`tetra doc` compiles and executes each example before it writes output. Run it only on sources
you trust. The HTML output works offline.

## Packages

Set `TETRA_REGISTRY` to a TetraHub origin. Use HTTPS outside a loopback IP address.

```sh
tetra add 'namespace/library@^1.2.0'
tetra add --git 'git+https://example.org/library.git#main' 'namespace/git-lib@~1.0.0'
tetra update
tetra remove namespace/library
```

In `Capsule.t4`, a dependency may name a local path, a version on the registry, or a Git source.
Use `^`, `~`, `>=`, or an exact version. The solver selects one version per capsule ID and
allows the same dependency to be shared across multiple paths. `Tetra.lock` pins the content
checksum and publisher key for each signed release, or the commit and checksum for each Git
source. The package cache is local to the capsule. `check`, `build`, `run`, and `test` can use
locked packages from it without a registry connection.

### Run a registry

`TETRA_HUB_TOKEN` is an operator-provisioned secret. Keep the registry store private. Enroll a
publisher by mapping its capsule ID to its base64-encoded 32-byte Ed25519 public key in a JSON
file. To serve on a non-loopback interface, provide `--tls-cert` and `--tls-key`.

```sh
tetra eco tetrahub serve --listen 127.0.0.1:8080 --publishers publishers.json --store data
```

On the publisher's machine, set `TETRA_REGISTRY_TOKEN` to the operator-provided token and run
`tetra eco login`. The CLI stores the session with file mode `0600` under `.tetra_cache/eco`
in the current directory. Publish from the same directory to reuse that session. A private key
can be a PKCS#8 Ed25519 PEM file or a base64-encoded 32-byte seed. Keep the private key outside
the package directory, with file mode `0600`.

```sh
tetra eco pack --project -o package.tdx Capsule.t4
tetra eco publish --key /path/to/publisher.pem --package package.tdx
```

A published version is immutable. Before unpacking a release, the client verifies the publisher
signature over the capsule ID, version, and SHA-256 checksum, then checks the archive bytes.
`tetra eco trust snapshot --lock Tetra.lock` for the new lock format reports those proofs. The
legacy local registry, lock, and trust report remain available for existing release checks.
Published capsules can name registry dependencies. To use local paths or Git in a project, declare
them in a local capsule. A Git checkout does not use a registry publisher signature.

### Native dependencies

Use this section in a trusted local `Capsule.t4`:

```text
[native]
libs = ["m"]
pkg_config = ["zlib"]
include_dirs = ["include"]
c_sources = ["src/bridge.c"]
```

The CLI compiles the C files with `cc` and links them into Linux x86-64 executables or shared
libraries. `include_dirs` and `c_sources` are relative to the capsule. Registry and Git packages
cannot add native build steps. The package manager verifies source integrity; it does not certify
the behavior of package code.

## Validate reports

`go run ./tools/cmd/tetra-verify --contract lsp-smoke --report FILE` validates a report against a
built-in contract. The other built-in contracts are `formats` and `eco-materialization`. Use
`--schema FILE` for another standalone JSON Schema. The validator accepts JSON and TOON input.
It does not load external schema references. Existing CI command names still accept their
original flags.
