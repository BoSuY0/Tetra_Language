# Rules of source files

`source_rules RULES` checks the length of source lines and the fixed versions in GitHub
workflows. Run it from the root of the repository, or through the test core:

```sh
scripts/dev/verify run source_rules
```

[rules.entries](rules.entries) holds one rule per line:

| Row | Meaning |
|---|---|
| `width N` | The largest number of characters in a line. |
| `root DIR` | Check the files below this directory. |
| `ending .EXT` | Check the lines of files with this ending. |
| `skip NAME` | Leave out directories with this name. Hidden ones are always left out. |
| `refuse .EXT` | No file with this ending may exist below the roots. |
| `long PATH N` | This older file has exactly N long lines. Lower N when lines go away. |
| `workflows DIR` | Check the workflow files of this directory. |
| `runner LABEL` | The only Linux runner that workflows may use. |
| `action NAME@REVISION` | An action that workflows may use, with its only revision. |

In Markdown files, table rows, code blocks and lines with a web address may be long.
A container action needs a `sha256` digest. Local actions (`./…`) are free.

The defects that the program must notice are in
[source_rule_controls.case](../../testdata/selfhost/checks/source_rule_controls.case).
