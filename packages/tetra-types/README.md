# tetra-types

Exact values for Tetra programs: decimals and money, dates and time zones, identifiers, a
linear-time regex engine and form checks. Everything is Tetra code on the core library. No
operation uses floating point. A function returns the exact result or refuses with one
`types.reject` reason. A reason never repeats the refused value.

| Module | Holds | Limits |
|---|---|---|
| `types.decimal` | Decimals, seven rounding modes, checked overflow | 38 digits, scale up to 38 |
| `types.money` | Amounts in minor units; two currencies never mix | ISO 4217 list one |
| `types.time` | Date, time, duration, instant with nanoseconds | Years 0000 to 9999 |
| `types.rfc3339` | RFC 3339 text | 64 input bytes, 9 fraction digits |
| `types.zone` | TZif files (RFC 9636), POSIX rules, clock changes | 64 KiB a file |
| `types.uuid` | UUID versions 4 and 7 (RFC 9562) | 36-character form only |
| `types.slug` | ASCII slugs from Latin and Ukrainian text | 128 bytes, 4096 of input |
| `types.email` | Dot-atom addresses with a host name | 254 bytes, 64 before `@` |
| `types.url` | Absolute `http` and `https` URLs of RFC 3986 | 2048 bytes |
| `types.host` | DNS names, IPv4 and IPv6 literals | 253 bytes, 63 a label |
| `types.regex` | Regular expressions without backtracking | 1024 pattern bytes, 4096 steps |
| `types.fields` | Several problems of one form as safe JSON | 32 listed problems |

`Instant` is a reserved word of the compiler, so the instant type is `time.Moment`.

## Use

Programs in `examples` call every public function. Each prints its values, compares them with
the values the source claims, and ends with status 0 only if all agree.

| Example | Shows |
|---|---|
| `numbers.t4` | Rounding, currency conversion, splitting a bill without losing a cent |
| `calendar.t4` | Month arithmetic, RFC 3339, daylight saving changes in Kyiv |
| `identifiers.t4` | UUIDs, hosts, URLs, email addresses, slugs |
| `patterns.t4` | Search, groups, whole-text validation, a hostile pattern |
| `forms.t4` | All wrong fields of a form in one answer |

Build and run one from the repository root:

```sh
./tetra build -O2 -I . -I packages/tetra-types -o numbers packages/tetra-types/examples/numbers.t4
./numbers
```

## Rules worth knowing

- **Skipped and repeated local times.** `zone.resolve` refuses both unless the caller picks
  `earlier`, `later` or `compatible`. `zone.status_of` tells which case it is.
- **Leap seconds.** `rfc3339.parse` refuses `23:59:60`. `parse_leap` can map it to the next day.
- **Regex syntax.** Literals, classes, groups, alternation, anchors, word boundaries, counted
  and lazy repeats. Backreferences and lookaround are refused at compile time. Classes such
  as `\w` are ASCII. Matching takes at most text length times program size steps. A step in a
  class of n ranges looks at log2(n) of them. The worst tested pattern takes about 0.2 ms a byte,
  so limit the text as well if strangers choose the pattern.
- **Regex and Perl.** The match is the one Perl finds. Only if a repeated part can match the
  empty text may its end and groups differ, as in RE2.
- **Email.** Quoted local parts, IP literals and unencoded international text are refused. A
  valid address may still not exist.
- **URL.** User information, raw non-ASCII bytes and odd IPv4 spellings are refused, because
  parsers disagree on them. Decode and normalize the path before comparing it with a rule.
- **Owners.** A zone, regex, report or UUID generator has one owner. Close it once.

## Checks

```sh
./tetra test --require-tests packages/tetra-types
```

The drivers compare the package with other implementations. Build one like an example, with
the listed library, and run it in an empty directory.

| Driver | Compared with | Link | Default |
|---|---|---|---|
| `decimal_postgres.t4` | PostgreSQL `numeric` | `-l ssl -l crypto` | 100000 operations |
| `zone_glibc.t4` | glibc for every zone of `/usr/share/zoneinfo` | | 200 instants a zone |
| `codecs.t4` | Round trips; `inet_pton` and the libcurl URL parser | `-l curl` | 200000 per codec |
| `regex_pcre2.t4` | PCRE2 on the shared syntax; hostile patterns | `-l pcre2-8` | 100000 patterns |

`fuzz.t4` and `faults.t4` of tetra-auth also cover this package. `decimal_postgres.t4` starts its
own server from `/usr/bin` in the current directory.
`gaps` holds minimal programs for compiler limits that shaped this code.
