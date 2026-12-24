# Fuzz, property and stress checks

These checks run inputs that no test author wrote down. They are part of the
[test core](../../tools/native_verify/README.md) or a manual tool, and all of them are written in
Tetra.

| Area | Check |
| --- | --- |
| Lexer, comments, tokens, Flow parser, wire frames, allocator | [native_frontend](../../tools/native_frontend/README.md), manual, with a budget |
| Editor protocol | [native_editor](../../tools/native_editor/README.md) |
| Unicode tables | suite `native_unicode` |
| Memory accesses through raw pointers | `./tetra test --target linux-x64 --fuzz` |
| Actor mailboxes and workers | suites `actors`, `actor_capacity` and `native_actor_net` |
| Resident memory of 10,240 actors | `python3 benchmarks/native/run_actor_soak.py ./tetra DIR` |

Run the short ones with their names:

```sh
bash scripts/dev/verify run native_unicode actors actor_capacity
```

A mutation campaign of `native_frontend` can run as long as you allow. Its document shows how to
give a seed, how to replay an input and where a failure is kept.

After a failure, keep the input, add it as a case to the suite that owns the behavior, and fix the
defect. A clean campaign shows that this many inputs passed. It is not a proof.
