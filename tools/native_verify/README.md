# The test core

`scripts/dev/verify` runs the tests of this repository. You name the tests, and the core runs
exactly these on a private copy of the checkout. It never adds or drops a test silently. The core
is a Tetra program for Linux x86-64. It needs no other language.

```sh
bash scripts/dev/verify run samples formats          # two tests by name
bash scripts/dev/verify run --affected               # the tests that reach your changes
bash scripts/dev/verify run group:quick --jobs=8     # a group
bash scripts/dev/verify run lib/core/json            # all tests of a file or directory
bash scripts/dev/verify show last --failures         # the complete output of the failures
```

A run prints one line per test, then the reasons of the first three failures, the
count, the time, what it wrote to the disk and, after a pass, the changed files that no test of the
run reached. A failure appears at once with the end of its output. The
complete logs stay on disk. A test is skipped only if a recorded pass has equal inputs, and the
answer says so.

| Exit status | Meaning |
|---|---|
| 0 | every named test passed |
| 1 | a test failed |
| 2 | no verdict: the run was stopped, or the host or the checkout prevented it |
| 3 | `--no-wait` left the run behind |
| 4 | refused before the start: unknown name, empty selection, over budget, no permission |

## Commands

`scripts/dev/verify help` prints all commands. Some of them need more words.

- `run` accepts a test ID, a file, a directory, the label of a source test or
  `group:NAME`. An unknown name is refused with the nearest names. `--plan` shows the
  selection and its estimated time. If the estimate exceeds `--budget` (120 s, with
  `--affected` 600 s), the run does not start. The budget is also the time limit of the run.
- After the first failure a run goes on for ten seconds, or for a quarter of its time until then
  if that is longer. In this time it starts only tests that should end within it. Then it stops,
  names the tests without a result and exits with 1. `--keep-going` runs all tests, and
  `--fail-fast` stops at once. Complete runs and runs with `--repeat` always try every test.
- `--affected` compares the checkout with the last commit, or with `--base=REF`. It chooses tests
  whose last pass read a changed file, tests that import it, and tests that failed last time.
  Nearly every test uses the compiler, so a change of the compiler goes another way, see
  [Changes of the compiler](#changes-of-the-compiler).
  A test of which nobody recorded what it reads always runs, until its first pass records it. If
  such a test cannot run here, the end of the answer says so.
  `--commit=REF` tests the files of a commit instead of the checkout.
- `--fresh` uses no earlier pass and joins no equal run. `--repeat=N` needs N passes in a row.
- `--own PATH` takes the last green image and replaces only the named paths. Use it when somebody
  else has unfinished edits in the same checkout.
- `--no-wait` returns at once, and `run --run=RUN` waits for that run. Equal requests on equal
  files share one run. A failure that nobody waited for is shown before your next answer, until
  `show RUN` reads it. `TETRA_VERIFY_SUBSCRIBER` names the reader; the default is the checkout.
- `show RUN` prints results, times, processor time, peak memory and written bytes. `history TEST`
  lists all outcomes of a test. `rank` orders tests by failures found per minute and then names the
  tests that write most to the disk. `reuse` reports what the proofs saved. `images` and `clean`
  show and remove retained copies.
- `repro RUN [TEST]` repeats recorded failures on their recorded files, even after a fix.
- `bisect TEST GOOD [BAD]` finds the first failing commit, or the first failing run if you pass
  run IDs. Every step is a fresh run.
- `watch SELECTOR...` runs the selection after every save.
- `explain FILE` and `explain FILE:FUNCTION` name the tests that reach it and the reason.
  `coverage TEST` records the functions of a test at once, also those of its own program.
- `mutate FILE TEST...` puts small faults into a file and reports which ones the tests miss.
  `--detection-matrix` also shows tests that catch nothing that another test does not catch.
  `run --mutate` tries faults in the changed lines after a pass.
- `property PROGRAM [seed=N] [cases=N]` draws lists of integers for a program that exits with 0
  or 1. It shrinks the first failing list.
- `search memory` tries random programs for one minute. See [below](#search-for-memory-errors).
- `restamp --plan` lists stale library indexes and pins. It changes nothing.
- `list --check` fails for a test file without a row and for a row without a file.
  `list --base=REF` shows rows that were added, removed or changed since a commit.

### Changes of the compiler

`run --affected` maps the changed lines of `tetra-compiler` to functions and asks which tests
execute them. Comments, empty lines and lines with a digest change nothing. A changed constant,
variable or type counts for every function of its file.

- **Records.** A test that passes under the tracer also records which functions of the compiler it
  executed, inlined ones too. The core plants a trap at the start of every function and removes it
  at the first hit, so the shipped compiler runs unchanged and the test takes about a tenth
  longer. A record serves until the test changes, for one week at most. A failure counts only
  without these traps: the core repeats such a test. `build --function-list` writes the list of
  functions beside a program, `OUT.functions`.
- **Order.** A changed function that few tests execute says much about them, and one that all
  execute says little. The share of each test in the changed functions, its share in the other
  functions of the same files and its earlier failures give the likelihood of a failure. The core
  takes the tests with the best likelihood for their time until the run is full. A test without a
  record can break, too, and gets a middle likelihood.
- **Time.** Tests that read a changed file always run. The others fill the run up to about three
  minutes. If the first ones need most of this time, the others still get a good minute. With
  `--budget` they fill that time. The last line says how many tests that the change can break
  were left out, how much work they are, and the option that runs them all.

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
The default is `light`. `--release` refuses a run that left out a row of a higher tier. The present
table has no such row.

### Search for memory errors

```sh
bash scripts/dev/verify search memory                 # one minute, new programs every time
bash scripts/dev/verify search memory --budget=10m    # the long search at the end of the work
```

The command draws programs from the pieces in
[pieces.txt](../../testdata/selfhost/shapes/pieces.txt), builds them with the compiler of the
checkout and runs them. It finds memory that grows steadily, crashes, programs and compilers that
do not end, wrong values, and with a checking heap also a second release. The pieces contain no
operation that may fail by definition, so every trap is an error of the compiler.

- A failure is printed as the smallest program that still fails, with its seed and the command that
  repeats it. The search ends after 3 different failures; `failures=N` changes that. Failures whose
  smallest programs differ only in names and numbers count once.
- Failures stay in `kept/` of the store. The next search tries them first and drops one only after
  both its smallest and its original program passed.
- `seed=N` gives the same programs again, as long as the pieces stay the same. `case=N` takes one
  of them, and `--plan` prints it without a run. `cases=N` limits the number of programs.
- `kinds=slice.text,bytes` chooses the owned values; the names stand in
  [kinds.txt](../../testdata/selfhost/shapes/kinds.txt).
- `target=linux-x86` builds 32-bit programs. It takes any target whose programs run here.
- `compiler=PATH` takes another compiler. `refused` lists all refusals of the compiler by message
  and by kind of value.
- A refused program tests nothing. A message of the compiler that no line `refusal` of the pieces
  declares is therefore a failure like any other, with its smallest program. Either the compiler is
  wrong, or the pieces break a rule of the language and need a condition. Declare only a rule that
  no condition can express. A line `needs WORD` before `refusal` lets the compiler refuse only
  programs that have the word: such a piece uses a value that can have ended, and every program
  that the compiler takes must still be right. A piece that is in 24 programs and in none that the
  compiler takes is a failure, too. So are refusals of more than one in ten programs without
  those behind `needs WORD`, which the pieces want; the last lines show both numbers. Two
  declarations with the same name stop the search at once.
- A normal heap does not notice every second release: the block can have a new owner by then. The
  search therefore builds each program again with the hidden option `build --checking-heap`. That
  heap gives a released block to nobody again, so every second release stops the program. Every
  fourth batch, and every program that is tried alone, also gets `--checking-registers`: then a
  Linux x64 program looks after each step whether its registers and the words of its frame kept
  what they had to keep. Such a fault begins with `with checks`. The checks more than double the
  time for a program. Memory of islands and arenas has no check. `checking=PATH` names another
  compiler for them. If the compiler under test does not know the first option, the answer says
  that second releases were not checked.

Up to 16 programs are built as one, and a rule of the compiler can depend on two of them. A program
that fails among others and passes alone is therefore built with its batch again. The search looks
for the few others that the failure needs, makes one program of these parts, and reports and keeps
that. Its functions `s0p1`, `s0p2` and so on belong to the other programs and never run. `case=N`
also tries the batch. A line `unclear` names a program that did not fail a second time either.
Growth of this kind is no failure; a crash or a wrong value is.

It exits with 0 without a failure, with 1 after a failure, and with 2 if `cases=N` programs did not
fit into the time or if the time ended before the first program. To cover another feature of the
language, add a piece: the head of `pieces.txt` describes the format. The search uses the same slots
as the tests of all checkouts.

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
| `writes SELECTOR MIB` | a run of exactly this selector fails if its tests write more to the disk |

A suite starts as `PROGRAM COMPILER PRIVATE_DIRECTORY [ARGUMENTS]` with an empty environment and an
empty `PATH`. It must print exactly its `pass` records as `PASS TEXT` lines in the listed order.
The records of a book are its case names. A command gets the `PATH` of the caller, a private home
and private temporary directories, never a display.

| Field | Meaning |
|---|---|
| `groups` | names for `group:NAME` |
| `pass TEXT` | the next expected record |
| `evidence TEXT` | text that the output must contain, after the previous evidence |
| `run`, `arg` | the words of a command; further arguments, one per field |
| `env NAME=VALUE`, `inherit NAME` | the environment beyond the defaults |
| `exit` | the expected exit status |
| `limit`, `cost` | time limit and first estimate in seconds |
| `writes` | MiB that the test may write to the disk in each repeat |
| `disk REASON` | the private directory must lie on a real disk, not in memory |
| `inputs` | the only files that the test may see; the default is the whole copy |
| `place SOURCE [TARGET]` | copy a file into the private directory and run there |
| `private [DIRECTORY]` | run in the private directory |
| `needs` | programs or files without which the test is `not run`; `TARGET=FILE` is only for the test of this target |
| `uses` | a named resource that one test at a time may hold |
| `exclusive` | no other test runs at the same time on this machine; measure your own process instead if you can |
| `tier`, `optional VARIABLE` | run only on request, or if the variable is 1 |
| `skip unset:NAME TEXT` | an approved skip and its condition, also `no:TOOL` or `absent:PATH` |
| `forbidden REASON` | never run here, for example because it publishes |
| `live` | run in the checkout itself; never a proof |
| `bare` | a command that needs no compiler |
| `parts N` | run as N tests at the same time, see below |
| `target TARGET GROUP...` | run a book once more for another target, see below |
| `untraced`, `always`, `keep` | do not record reads, never skip, keep the private directory |
| `covers` | files that belong to the test although nothing imports them |
| `link WORDS` | libraries of the programs that the row names, except the reader of a book |
| `outside` | a compiler path outside the copy |

`parts N` splits a suite, book or command into the tests `NAME#1` to `NAME#N`, which run at the same
time and have their own proofs. `NAME` still selects all of them. A book gets `part=I/N` by itself
and runs every N-th case. Another program takes its share from the arguments `{part}` and `{parts}`
and must check that all parts together cover everything exactly once.

`target linux-x86 x86 quick` makes a second test `NAME@linux-x86` of a book, in these groups. The
reader then adds the target to every `tetra` command that names none, so the same cases build and
run 32-bit programs. A case that only fits one target says so in the line below its name, for
example `* linux-x64 the statements name 64-bit registers`. `{target}` and `{width}` (`-m32` or
`-m64`, for a C compiler) stand for the present target in the commands of a book. Prefer a neutral
case to a case for one target. A new book gets the field unless its subject exists only on x64.

`{tetra}`, `{seed}`, `{work}`, `{disk}`, `{checkout}`, `{home}`, `{name}` and `{program:FILE.t4}`
stand for the compiler under test, stage 1 of its build, the private directory, the checkout, the
home directory, the row name and a program built from that file. `{disk}` is a second private
directory that is always on a disk. Stage 1 has the behaviour of the sources, but its instructions
come from the stored seed. A test that compares both compilers therefore needs no new seed.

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
   generated code indexes. All checkouts share one pool of copies in `v/`. The core changes a copy
   in place, because a new one costs the disk about 200 MB of metadata. While a test uses a copy,
   a mark says that its state is unknown. After a kill, a restart or damage by a test the next user
   compares every file and repairs the changed ones.
2. **Build.** Seed, stage 1 and stage 2 build the compiler from the image, as `selfhost.sh` does.
   Equal sources reuse the earlier compiler, and equal inputs reuse a built test program. Builds run
   in memory, and only the finished file goes to the disk, with its checksum.
3. **Skip.** A pass proves a later test in three ways: equal inputs (N1), no change in what the
   passing test read (N2), or changed sources that gave the same compiler and programs (N3).
   Rows, tools, the kernel release, the tier and host files that the test read belong to the
   inputs. An unknown answer means that the test runs. `rules.entries` enables the rules. An audit
   that finds a failure behind a proof switches that rule off until a person deletes the mark.
4. **Run.** Every worker owns a copy with the declared inputs only. At most 8 tests run at once on
   the machine, over all checkouts. The private directory of a test lies in memory, see below. Tests
   that failed last time in this checkout, or whose own file changed, start first. Of the rest, half
   of the workers take the longest test and half the shortest, or after a change of the compiler the
   test that promises most for its time. An `exclusive` test comes last. Tests
   of all runs and searches start in the order in which they asked, see below. The core records
   which files a test opened, listed or missed. A traced test gets no io_uring, whose reads would
   stay unseen. A test without a tracer (`untraced`, `exclusive`) gets a shorter record: the kernel
   names the files that anybody opened in the copy. It serves `--affected` and proves nothing.
   Every test starts with the usual signal actions, even if a shell ignores SIGINT for the run. A
   test that changes its own input does not pass. A timeout stops the whole process group, and
   processes that a test leaves behind are stopped and reported. A test that needs more than
   five times its longest pass, and at least 30 seconds, ends as `incomplete`; `--keep-going` and
   complete runs give it its full `limit`.
5. **Record.** Results are on disk before they are printed. Tests that end within one second share
   one write. Locks belong to the kernel, so a
   killed core leaves nothing to repair: its run is `incomplete` and never counts as a pass.

A failure is reported as new, known or unstable, with the run that shows it and the changed files
that the test read. Images of the newest pass and failure of the last four users stay for `repro`,
`--own` and `bisect`. Other images leave after 24 newer ones, or when less than 60 GiB are free.
Runs keep their logs for 200 newer runs and their results for 600.

### Who starts next

All runs and searches of all checkouts share one queue for the 8 test slots. A place in it is a lock
of the kernel on one byte of `slots/queue`, so a killed run gives its place back at once.

- Without an `exclusive` test the first in the queue gets the next free slot.
- An `exclusive` test waits until all earlier tests have a slot and the running ones have ended.
  Later tests wait behind it. One of them may still start if it should end before the last of the
  running tests, so the free slots are not lost. The wait is as long as the running tests need, not
  as long as other people start new ones.
- A run that has only such a test left says so after two seconds and then once per minute: its
  results so far, the reasons of its failures and when the running tests should end.

### Memory instead of the disk

The compiler writes every output with `fsync`, so the short-lived files of tests would all reach the
disk. The private directory of a test is therefore `/dev/shm/tetra-verify-UID/N/w`.

- All runs of all checkouts share half of the memory that is available above 3 GiB. A test reserves
  what it needed last time, at least 16 MiB, and 256 MiB the first time. While it waits for its
  turn it reserves 16 MiB. Without room it works on the disk.
- Ten times per second the core looks whether a test outgrows its reservation. If no more memory is
  free, the core discards the attempt, says so, and starts the test again on the disk. It does the
  same if the file system in memory was full, and after a failure if less than 512 MiB of it were
  free or the output says `No space left on device`. The discarded attempt never decides.
- A deleted file counts while a process holds it open, if the user manager gives the test a control
  group. A deleted file that is only mapped does not count.
- A row that needs `fsync`, reflinks or another property of a real file system says `disk REASON`.
- A failed test keeps its directory: the core copies it to the record of the run on the disk. It
  says how many entries it could not copy, for example below 64 nested directories.
- The kernel frees the lock of a killed run. A janitor process, the end of every run and the start
  of the next one remove directories without a lock.

`TETRA_VERIFY_RAM` names another tmpfs directory with mode 0700, or is `off`. `TETRA_VERIFY_RAM_MIB`
lowers the common budget. If the store itself lies in memory, tests work in the store, unless
`TETRA_VERIFY_RAM` names a directory.

The written bytes are those that the kernel bills to the processes of a run, before compression. A
short-lived file may count although it never arrives. The bill includes metadata of the file system,
and there it is not exact. Who changes a block first after a commit of btrfs pays for it. Most
metadata follows only at the commit, which usually no process pays. The core therefore adds 16 KiB
for each file that it changes in a copy of the checkout. An `fsync` can also commit the whole file
system, and then its caller pays for what all other processes left open: in 400 equal runs, one
row of results cost up to 44 MB. So the total of a run is honest but not repeatable.

A limit of `writes` therefore judges only what the programs of the tests wrote between their start
and their end, in each repeat. The work of the core, for example a new compiler or its results, and
the estimate for the copies never count. A test program that calls `fsync` on a disk can still get
the bill for a commit, because the kernel has one counter for data and metadata. Leave room for
that in the limit, or let the test work in memory. The limits do not apply when a test had to use
the disk for lack of memory.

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
