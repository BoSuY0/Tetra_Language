# Tutorial Path

Status: recommended reading order for new users of the current `v0.4.0` profile.

This path uses existing release-covered examples and avoids claiming future `v1.0.0` features as
current support. The current support boundary is `docs/spec/core/current_supported_surface.md`.

## Path

1. Read `docs/spec/core/current_supported_surface.md` to understand what is current,
   next-cycle, and future.
2. Build the CLI with `bash scripts/dev/bootstrap.sh` from `docs/user/start/getting_started.md`.
3. Run `./tetra check examples/cli/flow/flow_hello.tetra` and
   `./tetra build --target linux-x64 -o app examples/cli/flow/flow_hello.tetra`.
4. Use `docs/user/start/cli_cheatsheet.md` for the common command surface.
5. Run the short project path: `check` and `build`; use `run`, `test`, and `doc` as tooling when you
   need execution, test discovery, or API docs.
6. Read `docs/user/start/language_tour.md` before diving into the full specs.
7. Explore `docs/user/platform/standard_library_guide.md` and the matching
   `examples/core_*_smoke.tetra` files.
8. Use `docs/user/reference/examples_index.md` to find release-covered examples by topic.
9. Use `docs/user/start/troubleshooting.md` when a command fails.

## Project-First Practice

After the single-file hello flow, use the T4 project example:

```sh
./tetra check examples/cli/projects/hello_t4
./tetra build examples/cli/projects/hello_t4
```

Then use `./tetra run`, `./tetra test`, or `./tetra doc` for execution, test discovery, or generated
API docs.

The project root is `examples/cli/projects/hello_t4/Capsule.t4`, and the entry source is
`examples/cli/projects/hello_t4/src/main.t4`.
