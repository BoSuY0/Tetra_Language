# Cross-platform smoke tests

Run the commands from the repository root. The same `shared_cli.t4` fills the
integer and floating-point argument registers, then passes mixed-width values
on the stack. It also checks HTTP/1.1 request lines and console I/O. It does not
open a network connection.

```bash
mkdir -p .cache
out=$(mktemp -d "$PWD/.cache/platform-smoke-XXXXXXXX")
src=examples/cli/platforms/shared_cli.t4
for target in linux-x64 linux-arm64 macos-x64 macos-arm64; do
  ./tetra build --target "$target" -o "$out/$target" "$src"
done
./tetra build --target windows-x64 -o "$out/windows-x64.exe" "$src"
./tetra build --target wasm32-wasi -o "$out/wasi.wasm" "$src"
"$out/linux-x64"
qemu-aarch64 "$out/linux-arm64"   # if installed
wine "$out/windows-x64.exe"      # if installed
wasmtime run "$out/wasi.wasm"     # or: wasmer run "$out/wasi.wasm"
```

With no WASI runtime on `PATH`, use `node scripts/tools/wasi_run_module.mjs "$out/wasi.wasm"`.
The Linux artifact checks use `llvm-objdump`, `llvm-readobj` and `readelf`:

```bash
readelf -h -l -s "$out/linux-arm64"
for arch in arm64 x64; do
  llvm-objdump --macho --private-headers --chained-fixups --dylibs-used --syms \
    "$out/macos-$arch"
done
llvm-readobj --file-headers --sections --coff-basereloc --coff-imports --unwind \
  "$out/windows-x64.exe"
```

The ARM64 Mach-O test checks the packed stack argument offsets defined by
[Apple's ARM64 calling convention][arm64]. Linux ARM64 uses eight-byte
argument slots. Both keep the stack aligned to 16 bytes at a call.

[arm64]: https://developer.apple.com/documentation/xcode/writing-arm64-code-for-apple-platforms

The Windows service fixture shares an OS heap buffer with a native thread and
gets random bytes from BCrypt. It receives a UDP datagram on an ephemeral
loopback port. It checks both a user-posted packet and the completion packet
from the pending Winsock receive, including the byte count, key, and request.

```bash
./tetra build --target windows-x64 -o "$out/windows-native.exe" \
  examples/cli/platforms/windows_native.t4
wine "$out/windows-native.exe"
llvm-readobj --coff-imports --unwind --coff-basereloc "$out/windows-native.exe"
```

For a separate Wine prefix on a headless Linux host, run
`WINEPREFIX="$out/wine" xvfb-run -a wine "$out/windows-native.exe"`.

## Freestanding AArch64

```bash
./tetra build --target aarch64-freestanding -o "$out/arm-kernel.elf" \
  examples/os/tetra-os-mini/aarch64/kernel.t4
timeout 12s qemu-system-aarch64 -M virt,gic-version=2 -cpu cortex-a57 \
  -nographic -monitor none -serial stdio -kernel "$out/arm-kernel.elf"
```

Expect `Tetra ARM64 PL011 and GIC IRQ returned` and a clean PSCI shutdown.

## WASI process and file services

```bash
mkdir "$out/guest"
printf 'phase8-io\n' > "$out/guest/input.txt"
./tetra build --target wasm32-wasi -o "$out/wasi-commands.wasm" \
  examples/cli/platforms/wasi_commands.t4
wasmtime run --dir "$out/guest::." --env TETRA_WASI_SMOKE=known \
  "$out/wasi-commands.wasm" known-argument
printf 'phase8-ok\n' | cmp - "$out/guest/output.txt"
```

To run under Preview 2, get the [Wasmtime command adapter][adapter] for your
runtime. Run `wasm-tools` to wrap the core module as a command component:

```bash
bash scripts/tools/wasi_preview2.sh "$out/wasi-commands.wasm" \
  "$WASI_COMMAND_ADAPTER" "$out/wasi-component.wasm"
wasmtime run --dir "$out/guest::." --env TETRA_WASI_SMOKE=known \
  "$out/wasi-component.wasm" known-argument
printf 'phase8-ok\n' | cmp - "$out/guest/output.txt"
```

The Node runner accepts the same `--dir` and `--env` options before the module
path. It passes no environment variables or filesystem access by default.

[adapter]: https://github.com/bytecodealliance/wasmtime/releases

## Native CI commands

On Darwin, run on both x64 and ARM64. These commands exercise the native loader
and validate the signature and imports. Linux can check the file layout only.

```bash
bash scripts/dev/bootstrap.sh
case "$(uname -m)" in arm64) target=macos-arm64 ;; x86_64) target=macos-x64 ;; esac
mkdir -p .cache
out=$(mktemp -d "$PWD/.cache/platform-smoke-XXXXXXXX")
./tetra build --target "$target" -o "$out/shared" examples/cli/platforms/shared_cli.t4
otool -l -L "$out/shared"
codesign --verify --strict "$out/shared"
"$out/shared"
```

On Windows x64, run these PowerShell commands with the Windows compiler binary
and LLVM on `PATH`. Check the exit code after each executable.

```powershell
New-Item -ItemType Directory -Force .cache/platform-smoke
./tetra.exe build --target windows-x64 -o .cache/platform-smoke/shared.exe `
  examples/cli/platforms/shared_cli.t4
./tetra.exe build --target windows-x64 -o .cache/platform-smoke/windows-native.exe `
  examples/cli/platforms/windows_native.t4
llvm-readobj --coff-imports --unwind --coff-basereloc .cache/platform-smoke/windows-native.exe
./.cache/platform-smoke/shared.exe
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
./.cache/platform-smoke/windows-native.exe
exit $LASTEXITCODE
```
