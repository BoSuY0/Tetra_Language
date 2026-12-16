# Static checks

## Integer contracts

```t4
type Port = u16 where value >= 1

func transfer(amount: u64 where amount > 0 && amount <= 1000) -> u64:
    return amount
```

Use a refined alias on a parameter, result, or immutable local. Use a direct
call so the checker can see the contract. The checker intersects integer
ranges, including the bounds of the underlying type. A guard on an immutable
local can establish a tighter range. An unknown range or possible overflow
cannot establish the contract. The compiler does not insert a runtime check.

```sh
./tetra run examples/cli/contracts/main.t4
./tetra prove examples/cli/contracts/main.t4
```

`prove` checks the entry module after type checking. It also requires proof
that each divisor for division or remainder is nonzero. If it cannot inspect
a construct or there are no obligations, it reports that instead of success.

## Capsule permissions

List only the operations the project needs in `Capsule.t4`:

```t4 capsule
manifest "tetra.capsule.v1"
capsule Client:
    id "tetra://examples/client"
    version "0.1.0"
    entry "main.t4"
    allow:
        io
        fs.read("./data")
        env.read("PORT")
        net.connect("127.0.0.1:443")
        ffi.deny
```

Scoped operations require a statically known target. A file permission covers
the named path and its descendants. A dependency cannot request permissions
outside those of its parent. A lock does not grant additional permissions.
Dependencies cannot use foreign calls, assembly, raw system calls or unsafe
blocks by default. To delegate that access, the root must explicitly name
the dependency, for example `ffi.allow("tetra://helper")`. A dependency can
still deny foreign access. These are source checks, not an OS sandbox.

## Private data

Use `secret.seal(value)` in a `let` binding. The private value is opaque.
Strings, byte slices and records with byte fields get private backing storage.
A drop wipes the bytes and value slots before releasing storage. An explicit
`drop` consumes the binding. Otherwise the scope drops it on exit.

Use `declassify(value, token)` with the function's `consent(token)` parameter,
`uses privacy` and the `privacy` clause. A local copy of declassified bytes
stays in scope. The original input and any permitted output are separate from
the private copy. The compiler does not erase them.

```sh
./tetra check examples/cli/privacy/main.t4
```

Execution of the example requires an authenticated Linux x64 consent broker.
The test suite supplies a test issuer for grant and denial cases. The compiler
does not issue consent.

## Editor fixes

`tetra lsp` can suggest a valid integer literal, the missing effect, a
`consume` annotation for a consent parameter, or a single scoped permission
for the editable root capsule. Review a permission change before applying it.
The editor does not suggest foreign delegation.
