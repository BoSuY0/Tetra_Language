# Programs for microcontrollers

Tetra builds complete images for two kinds of 32-bit chips. No other tool is needed.

| Target | Chips |
|---|---|
| `thumbv7em-freestanding` | Cortex-M4 and Cortex-M7 |
| `riscv32-freestanding` | 32-bit RISC-V with the M extension |

```sh
tetra build --target thumbv7em-freestanding --flash=0x08000000:128K --ram=8K blink.t4 -o blink.elf
```

The program starts at `main`. The image has the vector table, the start of the program and the
code. The start clears the global variables, because the RAM of a chip holds arbitrary values
after power-on. When `main` returns, the chip sleeps and still handles its interrupts. There is no
heap and there are no 64-bit integers.

## Describe the chip

The settings are optional. Without them the image fits the boards of the QEMU emulator:
`mps2-an386` for Cortex-M and `virt` for RISC-V.

| Flag | Meaning |
|---|---|
| `--flash=SIZE`, `--flash=ADDRESS:SIZE` | the memory for code and constants |
| `--ram=SIZE`, `--ram=ADDRESS:SIZE` | the memory for variables and the stack |
| `--interrupts=N` | the number of external interrupt lines |

Numbers are decimal or start with `0x`. A size can end with `K` or `M`. Without an address,
the flash starts at 0 and the RAM at `0x20000000` on Cortex-M. These addresses are right for most
Cortex-M chips, which also show their flash at address 0. RISC-V chips differ, so state both.

A project keeps the same settings in its `Capsule.t4`. A flag has priority over the project.

```text
target "thumbv7em-freestanding"

chip:
    flash "0x08000000:128K"
    ram "8K"
    interrupts "43"
```

The build fails if the program does not fit, and the message has the numbers:

```text
the program does not fit: it needs 962 bytes of flash, the chip has 512
the program does not fit: 224 bytes of variables and 132 bytes of stack need 356 bytes of RAM, \
the chip has 256
```

## See how much memory the program needs

A build prints the flash and the RAM in bytes. The RAM is everything that the program uses:

```text
Flash: 454 bytes
RAM: 92 bytes (variables 28, stack 64)
```

The stack is an upper bound for the deepest chain of calls. It includes function values, the
interrupt handlers, and the registers that a Cortex-M saves for a handler. A call of a function
value counts as a call of the largest function that the program uses as a value. Handlers that
cannot interrupt each other share their part of the stack. If the program changes interrupt
priorities, the sum of all handlers counts.

A recursive function has no such bound. State the most calls of it that are active at the same
time, with the first call included:

```tetra
@recursion(8)
func depth(value: Int) -> Int:
    if value == 0:
        return 0
    return 1 + depth(value - 1)
```

A call directly after `return` in a function without a frame takes no stack at all, but the
function needs its limit too. The compiler trusts the number and does not check it at run time.
If several functions call each other, state it on at least one function of every cycle. With a
stated `--flash` or `--ram`, a recursion without a limit is an error. Without them, the build
prints its name.

The stack lies at the start of the RAM and the variables follow it. If a stated limit is too low,
the stack leaves the RAM and the chip reports a fault. It does not overwrite variables. If the
stack has no bound, it starts at the end of the RAM and the variables lie at the start.

`asm` in the program must not move the stack pointer, because the compiler does not count it.

### What takes RAM

- A number, a `Bool`, a text or a function value takes four bytes, also as a field of a record.
- The elements of a fixed array take the size of their type: `[100]u8` takes 100 bytes.
- An array of records keeps small fields in small places, like a record in C.
- Constants and texts stay in the flash. So do the length and the address of an array.
- A variable that the program never uses takes nothing.

## Handle interrupts

`@interrupt` names the interrupt of a function without parameters and without a result. A number
is an external line from the manual of the chip. An exception of the core has a name.

```tetra
var beats: Int

@interrupt("SysTick")
func beat() -> void:
    beats += 1
```

| Target | Names | Lines |
|---|---|---|
| Cortex-M | `NMI`, `HardFault`, `MemManage`, `BusFault`, `UsageFault`, `SVCall`, `DebugMonitor`, `PendSV`, `SysTick` | 0 to 239 |
| RISC-V | `exception`, `software`, `timer`, `external` | 16 to 31 |

The program contains the handlers of every module that it imports. The hardware calls them, so the
program cannot. A handler and the rest of the program share global variables. A read or a write of
one variable cannot be interrupted, and a loop reads a variable again in every round. But
`beats += 1` outside of a handler can lose a change. Turn interrupts off for such a step.

`asm` accepts these instructions in an `unsafe` block:

| Target | Instructions |
|---|---|
| Cortex-M | `cpsid i`, `cpsie i`, `wfi`, `wfe`, `sev`, `nop`, `dsb sy`, `dmb sy`, `isb sy` |
| RISC-V | `wfi`, `nop`, `csrsi mstatus, 8`, `csrci mstatus, 8`, and `csrr`, `csrs`, `csrc` with `a0` |

```tetra
unsafe:
    asm("csrs mie, a0", in("a0", 128u32))
    asm("csrsi mstatus, 8")
```

The vector table of a Cortex-M image ends after the last entry that the program can use. The
compiler proves this from the constant addresses and values that the program writes to the
interrupt controller. Without a handler, the program starts with interrupts turned off and has
four entries. If the program writes to an address that is unknown to the compiler, the table has
128 entries, or the lines that `--interrupts` states. An entry without a handler stops the
program. A RISC-V image has a table only if it has a handler.
