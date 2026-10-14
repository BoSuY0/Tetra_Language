# Linux x64 default memory runtime selection successor v2

## Authority and predecessor

This successor records the Wave 10 default-build work. Its predecessor is
`memory_runtime_default_selection_successor_v1.md` in this directory.
It replaces the duplicate build with one private candidate. It does not change admission,
ownership, native providers, runtime ABI, trust, or fatal teardown.

## One complete candidate

Auto runs one complete explicit V2 candidate. It retains every existing checker,
PLIR verifier, allocation planner, lowering validator, code generator,
source-replay check, provider constructor, linker and report validator.
The candidate uses the requested logical output path. Its authenticated native
writer writes to a private destination on the output filesystem. Reports keep
the requested logical path in their payloads, including pipeline coverage and
compiler phase profiles. Their byte destinations remain private.

After the complete candidate succeeds, publication stages completed reports
in temporary files in each destination directory. It checks destination errors
before the rename sequence and moves the executable last. The executable keeps
the exact inode produced by its authenticated writer. Publication does not
reconstruct an image from diagnostic bytes or create, modify or repair proof
authority. The specialized literal
Island route retains its source/object/provider factories and authenticated
writer. The existing private-build guard prevents object-cache publication while
the candidate runs. After all build and report checks succeed, the publisher
stores retained compiled objects through the existing checked cache constructor
with the same keys and codegen variant. Existing admitted cache entries can
still be read. A refused candidate does not supply cache entries to fallback.

If the candidate refuses, Auto discards its private files and starts the existing
fresh previous-default transaction. No failed checked AST,
PLIR, plan, lowering result, object, or output authority passes to fallback.
Only fallback's diagnostic is returned if fallback also refuses.
Late code-generation, linker and report checks remain authoritative. Their
refusal cannot become permission to publish the candidate or select V2.

## Unchanged guarantees

Refused candidate artifacts and reports are never published. Requested-path
report construction retains its bindings. No failed V2 proof authorizes an
artifact. Statistics still record
the requested Auto policy, the final selected route, and the V2 refusal when the
previous-default route is selected. Phase statistics describe the one selected
build. A refused candidate's phase report is private and is discarded.

The final rename sequence uses the existing filesystem publication model. It is
not a multi-file atomic transaction. An operating-system failure during this
sequence can leave some completed sidecars in place. It cannot publish bytes
from a refused source, object, provider, linker or report proof.

Explicit V2, both legacy flag spellings, source-only checking, interface-only
checking, other targets, and object/library emission retain v1 behavior.
Fallback retains previous Auto, including its closed-Island classifier; it does
not force legacy or reuse a failed V2 transaction.

## Acceptance

Use the pinned whole-corpus harness and its original build/native deadlines,
SIGCONT handling and 1,600,000 KiB native cap. Compare the accepted Wave 9 compiler
with the candidate for build result, selected route, native exit, stdout and
stderr. Do not lose an accepted build or change its result. Record unresolved
native deadlines as gaps. Compare total recorded build time with base/tetra;
the Wave 10 target is at most 1.15 times that baseline under the same harness.

Run selected-default release tracing and at least 1,000 iterations with the
existing fresh-process RSS helper. Births equal releases and no owner remains
live at exit. Do not raise a runtime deadline or start allocator performance work.
