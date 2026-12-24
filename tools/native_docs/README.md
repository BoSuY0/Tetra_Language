# Documentation check

The check compares the documents of this repository with its sources and with the rules in
[rules.entries](rules.entries). It is written in Tetra, needs no Go and changes no file.

```sh
bash scripts/dev/verify run documentation         # the documents of this checkout
bash scripts/dev/verify run documentation_rules   # defects that the check must notice
```

A clean section prints `PASS` and its title. A finding prints `FILE:LINE: message: detail`, and the
exit status is 1. A wrong rule stops the check, so it never looks like a clean document. The direct
form is `docs COMPILER PRIVATE_DIRECTORY RULES` from the root of the repository.

After a new section, add its title as a `pass` field to the row `documentation` in
[tests.entries](../native_verify/tests.entries).

## Rows

A row starts in the first column, its fields are indented, and `#` begins a comment line.

| Row | Meaning |
| --- | --- |
| `roots DIR...` | module directories for the compiled examples |
| `words NAME` | a set of phrases; its fields are `text A \| B*`, and `{NAME}` includes a set |
| `section TITLE` | the rows up to the next section give one verdict |
| `document FILE` | rules for a text; `with FILE` adds a document to the row |
| `record FILE` | rules for a JSON file |
| `library DIR` | rules for all modules below a directory; `with DIR` adds a directory |
| `code FILE` or `code DIR` | every code block compiles, in a directory every `.md` file |

## Texts

Phrases ignore case, line breaks, Markdown marks and quotation marks. A statement is a sentence, a
list item, a table row or a heading. A final `*` also accepts longer words.

| Field | Meaning |
| --- | --- |
| `has PHRASE` | one of the documents contains the phrase |
| `exact TEXT` | one of the documents contains exactly this text |
| `each TEXT` | every document contains exactly this text |
| `lacks TEXT` | no document contains exactly this text |
| `hex N` | one of the documents contains a hexadecimal number with N digits |
| `never A \| B & C unless D` | no statement has (A or B) and C, unless it also has D |

## Records

A path has keys and indexes between slashes. `*` stands for every element, `*[KEY=A|B]` for those
with one of these values. A path that begins with `./` starts at the last `item`.

| Field | Meaning |
| --- | --- |
| `value PATH TEXT` | every value is this text |
| `count PATH N` | the path has N values |
| `filled PATH` | no value is empty |
| `among PATH A\|B` or `among PATH {SET}` | every value is one of these |
| `unique PATH` | no value repeats |
| `files PATH` | every value names a file of the repository |
| `stands PATH FILE`, `apart PATH FILE` | the file contains every value, or none |
| `known PATH COMMAND` | the output of this compiler command contains every value |
| `columns PATH KEYS`, `row VALUES` | the complete table, one `row` for each element |
| `item PATH`, `holds TEXT` | select one element; its source contains the text |

## Library

Each module needs a comment before `module`, a correct `// Effects:` line and a `tetra doctest`
block that names the module and compiles. `cap.io` and `effects.*` sets of the rule file name the
members of an effect group.

| Field | Meaning |
| --- | --- |
| `guide FILE` | the record of every module has import, effects and an example that compiles |
| `mirrors DIR` | experimental copies name their stable module and have a promotion note |
| `versioned NAMES` | modules that may have a version in their name |

## Code blocks

Blocks that begin with `tetra` or `t4` compile as they stand, with an empty `main` if they have
none. The checker replaces full names such as `lib.core.math.abs` by imports. The words
`pseudocode`, `negative`, `unsupported`, `skip`, `noverify` and `no-verify` after the language
exclude a block, and `capsule` checks a manifest. Complete a fragment with the declarations that it
uses before you exclude it.
