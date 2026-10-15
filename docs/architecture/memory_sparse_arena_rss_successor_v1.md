# Sparse memory arenas and resident measurement successor v1

## Authority and predecessors

The Wave 10c user decision requires stable resident-memory evidence without
changing allocator algorithms or weakening memory checks. This note succeeds
`island_aggregate_borrow_allocation_successor_v10.md` and
`memory_runtime_default_selection_successor_v1.md`. Their lifetime, native
provider, release, cap and route rules remain in force. Existing runtime ABI
layouts and frozen contracts do not change.

## Provider mapping policy

Before the provider writes or publishes a newly mapped sparse metadata arena,
it applies `madvise(address, mapped_bytes, MADV_NOHUGEPAGE)` to that exact range.
This covers allocator-authority, worker and domain arenas. It also covers
page-map, allocation-metadata, span-block metadata, remote-route and entry-owned
directory arenas. It does not cover payload spans,
Island payload backings or thread stacks. Their policies stay unchanged.

A failed mmap keeps its existing error path. A failed advice call must unmap
the unpublished arena and return the advice error through that same path.
If that cleanup unmap fails, a fatal trap ends the process. No caller can use
an arena for which the policy failed. A retry cannot find such an arena through
the published root. Existing capacity, lifecycle, lock and cleanup checks stay.

The policy changes only the backing-page choice for provider metadata. It does
not change a system THP setting, virtual capacity, allocation class, payload
layout, cache bound, decommit rule, owner count or release ABI. Under THP=always,
it prevents a sparse metadata write from faulting a whole huge page. See the
[kernel THP policy](https://docs.kernel.org/admin-guide/mm/transhuge.html).

## Measurement rule

A fresh native image is the measurement subject. The compiler and any test
helper's pre-exec address space are excluded. Sum the mapping `Rss` and `Pss`
fields from `/proc/PID/smaps`, or their kernel sum in `smaps_rollup`.
These are page-table snapshots. Use the Rss sum for existing resident bounds;
record Pss as a diagnostic. Do not substitute VmRSS, VmHWM or ru_maxrss.
The [kernel proc documentation](https://docs.kernel.org/filesystems/proc.html)
explains the difference between scalable RSS counters and page-table snapshots.

Read while the child is stopped at existing evidence checkpoints. For a native
loop without explicit stops, use syscall stops. Sample after exec, before and
after memory-changing syscalls, at explicit stops, and before process exit.
This includes the stop before unmap, decommit or protection changes, so storage
growth cannot disappear before observation. A retained growth remains visible
at a later memory or exit checkpoint. Require non-empty, valid measurements.

The observer can use a per-child seccomp notification filter to avoid stopping
at unrelated syscalls. A read-only native launcher installs that filter and
execs the original subject with its original arguments and environment. Start
measurement and apply the existing cap only after the authenticated subject
exec. The launcher is excluded. The original executable is never patched.
Memory calls still stop at entry and return. Concurrent subjects keep both
memory edges and every explicit thread stop. Forked groups stay tracked, and
an exit_group in one group does not end another group's measurements.
A recognized pre-exec filter-setup failure uses the complete per-syscall observer
that same observer without restarting the deadline. A subject failure cannot
be treated as a launcher failure. Every native exit and output check stays.

An exact non-growing case can omit a redundant return snapshot. A fresh image
starts with one thread and no memory locks. It must have attempted no clone,
clone3, fork, vfork, mlock, mlock2 or mlockall. These successful calls cannot add
resident pages between entry and return: `munmap`, `madvise(MADV_DONTNEED)`, and
`mprotect` with protection zero or read/write. Without memory locks, that
permission change does not populate pages. The same holds for an anonymous `mmap` with flags
0x22 or 0x32, fd -1, offset zero and protection zero or read/write. Those exact
flags exclude POPULATE, LOCKED and HUGETLB. The entry already bounds the return.
The helper must authenticate the x86-64 exit stop, matching result and complete
kernel `PTRACE_GET_SYSCALL_INFO` evidence. Unknown or short evidence keeps both
samples. Any task-creation, memory-lock or unproven mmap attempt permanently disables
this case. A fully matched kernel ENTRY record can also omit a non-fixed
anonymous mmap entry or a PROT_NONE entry. Neither operation can change residency,
so preceding writes remain measurable before the next discard or exit. Match
the syscall number and every argument in that complete 80-byte entry record.
Every entry that can remove resident pages, other return, explicit checkpoint
and final sample stays in place. No bound changes; no touch before discard is hidden.

Sample before an `exit_group` request resumes. Then drain terminal thread events.
Do not read registers from a thread that the request has already terminated.
Require the process's exact exit code and output as before.

Keep every existing absolute bound, paired-growth bound, virtual cap, deadline,
exit, output, release-counter and trust check. In particular, +512 KiB remains
+512 KiB. Advice and measurement grant no new source admission or ownership.

## Acceptance

Keep same-process smaps receipts for fresh before/after images. Record metadata
range flags and anonymous huge-page bytes under the unchanged host THP policy.
Check advice failure, cleanup failure and mmap failure without publishing a
bad arena. Trace one release per birth and no live owner at normal exit.
Run each RSS-bearing memory test ten times and report every failure by name.
