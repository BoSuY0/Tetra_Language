# Flow expression and call syntax

- In a normal string, `\(expression)` formats one value through `lib.core.fmt.Display`.
  Write `\\(` for a literal backslash and opening parenthesis. Raw strings do not interpolate.
  Build with `--memory-runtime-v2` and declare `uses alloc, mem, io` in the function.
  The I/O effect permits a diagnostic if `Display` fails.
- `cfg?.server?.port ?? 8080` stops at the first absent value. The fallback runs only when
  the result is absent. A chain flattens an optional member into the result.
- In `guard let value = candidate else:`, the `else` block must return, throw,
  break, or continue on every path. The binding is available after the guard in the same block.
- Declare a default with `port: u16 = 443`. Pass an argument by name with `port: 9000`.
  Named arguments follow the parameters' declaration order. Defaults use the declaration's
  module and run only when omitted. A parameter with a default needs a concrete type.
- `0..<n` excludes `n`; `0..=n` includes it. Both produce an `IntRange` value.
  A `for` loop accepts either form or a stored `IntRange`.
- Put a trailing closure on the same line as its call: `apply(4) { it * 2 }`.
  The final parameter supplies the closure type. Use `it` for its one argument,
  or omit it for a callback with no arguments. The braces contain one expression.

`tetra fmt` and LSP formatting preserve these forms.
