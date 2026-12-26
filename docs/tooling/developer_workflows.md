# Developer tools

On Linux x86-64, run `bash scripts/dev/bootstrap.sh` from the repository root. This verifies the
native seed, builds the compiler three times, and installs the identical second and third stage
result as `./tetra` and `./t`. These steps, including rebuilding after a compiler change, work
offline. See [the compiler guide](../../tetra-compiler/README.md) for prerequisites.

Run `./t doctor` to check the installation. The commands below assume the directory that contains
`tetra` is on your PATH. For a local checkout, use the absolute path to that binary instead.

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
tetra run -- one 'two words'
tetra run -g
tetra test -run 'main' --jobs 4 --timeout 5s
tetra doc -o API.md --html API.html
```

The additional templates are `lib`, `workspace`, `driver-linux`, and `driver-freestanding`.
`tetra workspace build` accepts the same optimization flags as `tetra build`. Use
`tetra workspace test -run PATTERN` to filter each member's tests.

`tetra test` runs each selected test in a separate process. It shows captured output on failure.
Use `--nocapture` to show output from successful tests. With a JSON or TOON report, program
output goes to stderr.
To run benchmarks, add a `bench "parse":` block with the same syntax as a test block, then run
`tetra bench -run 'parse' --iterations 5000`. The generated app includes a test but no benchmark.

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

The registry server and the commands of publishers are the program
[tetrahub](../../tools/tetrahub/README.md). Build it from the root of the repository:

```sh
./tetra build -I tetra-compiler -I . -l ssl -l crypto -o tetrahub tools/tetrahub/main.t4
```

```sh
./tetrahub serve --listen 127.0.0.1:8080 --publishers publishers.json --store data
```

On the publisher's machine, set `TETRA_REGISTRY_TOKEN` to the operator-provided token and run
`./tetrahub login`. It stores the session with file mode `0600` under `.tetra_cache/eco`
in the current directory. Publish from the same directory to reuse that session. A private key
can be a PKCS#8 Ed25519 PEM file or a base64-encoded 32-byte seed. Keep the private key outside
the package directory, with file mode `0600`.

```sh
tetra eco pack --project -o package.tdx Capsule.t4
./tetrahub publish --key /path/to/publisher.pem --package package.tdx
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

## Optional repository CI checks

Use `tetra lsp --stdio-smoke FILE` to test the language server and produce a JSON report.
The suites `native_reports`, `lsp` and `eco` of the test core check these and the other reports:

```sh
bash scripts/dev/verify run native_reports lsp eco
```
