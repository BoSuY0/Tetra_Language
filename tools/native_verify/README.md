# The test core

`scripts/dev/verify` runs the tests of this repository. You name the tests, and the core runs
exactly these on a private copy of the checkout. It never adds or drops a test silently. The core
is a Tetra program for Linux x86-64. It needs no Go, Node.js or Python.

```sh
bash scripts/dev/verify run samples formats          # two tests by name
bash scripts/dev/verify run --affected               # the tests that reach your changes
bash scripts/dev/verify run group:quick --jobs=8     # a group
bash scripts/dev/verify run lib/core/json            # all tests of a file or directory
bash scripts/dev/verify run ./tools/scriptstest/structure/TestName    # a legacy Go test
bash scripts/dev/verify show last --failures         # the complete output of the failures
```

A run prints one line per test, then the count, the time and the changed files that no test of
the run reached. A failure appears at once with the end of its output. The complete logs stay on
disk. A test is skipped only if a recorded pass has equal inputs, and the answer says so.

| Exit status | Meaning |
|---|---|
| 0 | every named test passed |
| 1 | a test failed |
| 2 | no verdict: the run was stopped, or the host or the checkout prevented it |
| 3 | `--no-wait` left the run behind |
| 4 | refused before the start: unknown name, empty selection, over budget, no permission |

## Commands

`scripts/dev/verify help` prints all commands. Some of them need more words.

- `run` accepts a test ID, a file, a directory, the label of a source test, `group:NAME` or
  `./package/TestName`. An unknown name is refused with the nearest names. `--plan` shows the
  selection and its estimated time. If the estimate exceeds `--budget` (120 s), the run does not
  start. The budget is also the time limit of the run.
- `--affected` compares the checkout with the last commit, or with `--base=REF`. It chooses tests
  whose last pass read a changed file, tests that import it, and tests with recorded coverage of
  a changed compiler module. A changed compiler module without records selects `group:quick`.
  `--commit=REF` tests the files of a commit instead of the checkout.
- `--fresh` uses no earlier pass and joins no equal run. `--repeat=N` needs N passes in a row.
- `--own PATH` takes the last green image and replaces only the named paths. Use it when somebody
  else has unfinished edits in the same checkout.
- `--no-wait` returns at once, and `run --run=RUN` waits for that run. Equal requests on equal
  files share one run. A failure that nobody waited for is shown before your next answer, until
  `show RUN` reads it. `TETRA_VERIFY_SUBSCRIBER` names the reader; the default is the checkout.
- `show RUN` prints results, times, processor time and peak memory. `history TEST` lists all
  outcomes of a test. `rank` orders tests by failures found per minute. `reuse` reports what the
  proofs saved. `images` and `clean` show and remove retained copies.
- `repro RUN [TEST]` repeats recorded failures on their recorded files, even after a fix.
- `bisect TEST GOOD [BAD]` finds the first failing commit, or the first failing run if you pass
  run IDs. Every step is a fresh run.
- `watch SELECTOR...` runs the selection after every save.
- `explain FILE` and `explain FILE:FUNCTION` name the tests that reach it and the reason.
  `coverage TEST` records the functions that a test executes.
- `mutate FILE TEST...` puts small faults into a file and reports which ones the tests miss.
  `--detection-matrix` also shows tests that catch nothing that another test does not catch.
  `run --mutate` tries faults in the changed lines after a pass.
- `property PROGRAM [seed=N] [cases=N]` draws lists of integers for a program that exits with 0
  or 1. It shrinks the first failing list.
- `restamp --plan` lists stale library indexes, pins and seed digests. It changes nothing.
- `list --check` fails for a test file without a row and for a row without a file.
  `list --base=REF` shows rows that were added, removed or changed since a commit.

### Complete runs

`full --cold --plan` shows the selection and its time. `full --approved` runs every row. It needs
the owner's permission, and it states its price first.
`--cold` uses no earlier pass. It must come first: a later `full --approved` without `--cold` may
use proofs, and it runs a random part of the proven tests as an audit. If a cold run stops or
fails, start the same command again: it runs only the tests that have no pass on the present
files since its first start. `--restart` begins again. An estimate above 55 minutes also needs
`--allow-long`, and a run stops after 75 minutes. `accept-commit RUN` says whether a finished
complete run describes exactly the staged files, or those of `--tree REF`. `--release` accepts
only a cold run in which every test ran.

`--tier` is `light`, `normal`, `deep` or `exact`. A row above the chosen tier runs only by name.

## The table of tests

[tests.entries](tests.entries) is the only list. A row starts in the first column, and its fields
follow with four spaces. Fields can repeat. `family NAME` holds shared fields for rows with
`as NAME`.

| Row | Test |
|---|---|
| `source FILE` | the `test "NAME"` blocks of a Tetra file, one `test` field for each |
| `suite NAME` | a Tetra program, `testdata/selfhost/NAME.t4` unless `program` names another one |
| `book NAME` | a book of cases, `testdata/selfhost/checks/NAME.case` |
| `command NAME` | any other program: its exit status and its evidence decide |
| `aside PATH REASON` | a file that looks like a test but is none |

A suite starts as `PROGRAM COMPILER PRIVATE_DIRECTORY [ARGUMENTS]` with an empty environment and an
empty `PATH`. It must print exactly its `pass` records as `PASS TEXT` lines in the listed order.
The records of a book are its case names. A command gets the `PATH` of the caller, a private home
and private temporary directories, never a display. One rule covers the legacy Go tests: the core
passes `./package/TestName` to `scripts/ci/verify run`.

Commands that only maintain the Go tests, such as drafts of their roster, exact cold runs and
memory evidence, stay in the frozen `scripts/ci/verify`. They are not ported.

| Field | Meaning |
|---|---|
| `groups` | names for `group:NAME` |
| `pass TEXT` | the next expected record |
| `evidence TEXT` | text that the output must contain, after the previous evidence |
| `run`, `arg` | the words of a command; further arguments, one per field |
| `env NAME=VALUE`, `inherit NAME` | the environment beyond the defaults |
| `exit` | the expected exit status |
| `limit`, `cost` | time limit and first estimate in seconds |
| `inputs` | the only files that the test may see; the default is the whole copy |
| `place SOURCE [TARGET]` | copy a file into the private directory and run there |
| `private [DIRECTORY]` | run in the private directory |
| `needs` | programs or files without which the test is `not run` |
| `uses` | a named resource that one test at a time may hold |
| `exclusive` | no other test runs at the same time on this machine |
| `tier`, `optional VARIABLE` | run only on request, or if the variable is 1 |
| `skip unset:NAME TEXT` | an approved skip and its condition, also `no:TOOL` or `absent:PATH` |
| `forbidden REASON` | never run here, for example because it publishes |
| `live` | run in the checkout itself; never a proof |
| `bare` | a command that needs no compiler |
| `untraced`, `always`, `keep` | do not record reads, never skip, keep the private directory |
| `covers` | files that belong to the test although nothing imports them |
| `link`, `opt`, `outside` | libraries, build flags, and a compiler path outside the copy |

`{tetra}`, `{seed}`, `{work}`, `{checkout}`, `{home}`, `{name}` and `{program:FILE.t4}` stand for
the compiler under test, the trusted seed, the private directory, the checkout, the home
directory, the row name and a program built from that file.

### Add a test

1. Prefer `test "NAME":` in a Tetra file and add the name to its `source` row.
2. For the behaviour of the compiler or of a command, write a case into a book. The comment at the
   top of [case_book.t4](../../testdata/selfhost/case_book.t4) describes the rows of a book.
3. For more logic, write a suite. Print one `PASS` line per behaviour.
4. Register the row, run `list --check`, then run the new test by name.
5. Break the code on purpose once (`mutate`) and make sure that the test notices it.

## How a run works

The [launcher](../../scripts/dev/verify) builds the core with the checked compiler seed, never
with the compiler under test. If the sources of the core do not build, the last good core runs and
says so first.

1. **Copy.** The core hashes changed files and stores each content once below
   `~/.cache/tetra/verify`. The list of paths and hashes is the image of the run. Edits in the
   checkout cannot reach a running test. Without `--graph-inputs` the image leaves out the
   generated code indexes.
2. **Build.** Seed, stage 1 and stage 2 build the compiler from the image, as `selfhost.sh` does.
   Equal sources reuse the earlier compiler, and equal inputs reuse a built test program.
3. **Skip.** A pass proves a later test in three ways: equal inputs (N1), no change in what the
   passing test read (N2), or changed sources that gave the same compiler and programs (N3).
   Rows, tools, the kernel release, the tier and host files that the test read belong to the
   inputs. An unknown answer means that the test runs. `rules.entries` enables the rules. An audit
   that finds a failure behind a proof switches that rule off until a person deletes the mark.
4. **Run.** Every worker owns a copy with the declared inputs only. At most 8 tests run at once on
   the machine, over all checkouts. The longest test starts first. The core records which files a
   test opened, listed or missed. A test that changes its own input does not pass. A timeout stops
   the whole process group, and processes that a test leaves behind are stopped and reported.
5. **Record.** Results are on disk before they are printed. Locks belong to the kernel, so a
   killed core leaves nothing to repair: its run is `incomplete` and never counts as a pass.

A failure is reported as new, known or unstable, with the run that shows it and the changed files
that the test read. Images of the newest pass and failure of the last four users stay for `repro`,
`--own` and `bisect`. Other images leave after 24 newer ones, or when less than 60 GiB are free.

Below 8 GiB of free disk space or 2 GiB of available memory no run starts.
`TETRA_VERIFY_FREE_DISK_GIB` and `TETRA_VERIFY_FREE_MEMORY_GIB` replace these limits.

A proof does not cover the clock, random numbers or process IDs. Use `always` for a test whose
verdict depends on them.

## The tests of the core

`group:core` checks the core in small checkouts of its own: wrong, silent, hanging and killed
tests, stale proofs, edits during a run, two runs at once, a killed core, budgets, permissions and
all commands above. Run it after every change in this directory:

```sh
bash scripts/dev/verify run group:core --jobs=8
```
