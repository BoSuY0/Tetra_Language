# Repository tools

These tools are Tetra programs, except the knowledge graph. Run them through the test core, or build
them as their guides show.

- [Package registry](tetrahub/README.md): the program `tetrahub` serves and publishes packages.
- [Actor relay](actor_net/README.md): the program `actor-net` connects actor nodes over TLS 1.3.
- [Test core](native_verify/README.md): runs every test of the repository.
- [Source rules](source_rules/README.md): line length and fixed versions in workflows.
- [Documentation check](native_docs/README.md): for changes of docs or library modules.
- [Compiler manifest](manifest/README.md): writes `docs/generated/manifest.json`.
- [Source boundaries](native_boundaries/README.md): imports of the core library and the compiler.
- [WebAssembly imports](wasm_imports/main.t4): programs import only the functions of their host.
- [Compiler assets](native_assets/README.md): writes the indexes and digests of the embedded files.
- [Unicode generator](native_unicode/README.md): checks the Surface tables and tests.
- [Editor words](editor_words/README.md): the words of the editor grammars.
- [Editor driver](native_editor/README.md): checks LSP sessions and reports.
- [Input search](native_frontend/README.md): generated inputs for parsers, codecs and the linker.
- [Memory driver](native_memory/README.md): long runs of the allocators.
- [Backend workspace](backend_workspace/README.md): measures builds of backend projects.
- [Knowledge graph](../docs/tooling/knowledge_graph_workflow.md): the index for code navigation.

Release scripts are documented in [scripts/release](../scripts/release/README.md). The native
Surface objects have their own generator in
[packages/tetra-surface/native](../packages/tetra-surface/README.md).
