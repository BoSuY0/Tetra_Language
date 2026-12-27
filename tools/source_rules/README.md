# Rules of source files

`source_rules RULES` checks the length of source lines, the places of guarded texts and
digests, and the fixed versions in GitHub workflows. Run it from the root of the repository, or
through the test core:

```sh
scripts/dev/verify run source_rules
```

It judges what belongs to the repository: tracked files and new files that no `.gitignore` names.
Without `.git`, as in the private copy of a test, every file belongs to it.

[rules.entries](rules.entries) holds one rule per line:

| Row | Meaning |
|---|---|
| `width N` | The largest number of characters in a line. |
| `root DIR` | Check the files below this directory. |
| `ending .EXT` | Check the lines of files with this ending. |
| `skip NAME` | Leave out directories with this name. Hidden ones are always left out. |
| `refuse .EXT` | No file with this ending may exist below the roots. |
| `long PATH N` | This older file has exactly N long lines. Lower N when lines go away. |
| `guard DIR TEXT ...` | Below this directory only a `direct` row permits these texts. |
| `direct PATH N` | This file has exactly N guarded texts. |
| `digests DIR .EXT` | Below this directory a source with this ending holds no value of 64 hexadecimal digits. |
| `digest PATH` | This file may hold them and must hold one. |
| `workflows DIR` | Check the workflow files of this directory. |
| `runner LABEL` | The only Linux runner that workflows may use. |
| `action NAME@REVISION` | An action that workflows may use, with its only revision. |

The guarded texts are the calls that open or examine a file by its name. A compiler module uses
`open`, `read`, `source`, `input` or `directory` of `base/files.t4` for an input, because these
record it for every cache. It uses `own`, `own_read`, `own_directory`, `open_mode` or `handle` for
a file that no result depends on. A new direct call needs a row, and its reviewer sees it.

The questions for the name of a target are also guarded: only `codegen` and `link` may ask them.
Any other layer asks `base/targets.t4` for the fact that it needs, so a new target is one row
of facts there.

Digests stand in two lists of the compiler. `base/pins.t4` has the digests of files in this
repository, and `scripts/dev/reseed.sh` writes them. `base/contracts.t4` has the names of published
interfaces, which change only by hand. Imports against the layers of the compiler are refused by
[native_boundaries](../native_boundaries/README.md).

In Markdown files, table rows, code blocks and lines with a web address may be long.
A container action needs a `sha256` digest. Local actions (`./…`) are free.

The defects that the program must notice are in
[source_rule_controls.case](../../testdata/selfhost/checks/source_rule_controls.case).
