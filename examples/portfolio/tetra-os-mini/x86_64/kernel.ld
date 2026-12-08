ENTRY(_start)
PHDRS {
    text PT_LOAD FLAGS(5);
    data PT_LOAD FLAGS(6);
}
SECTIONS {
    . = 1M;
    .multiboot : { KEEP(*(.multiboot)) } :text
    .text : { *(.text.boot) *(.text.irq) *(.text .text.*) } :text
    .rodata : { *(.rodata .rodata.*) } :text
    . = ALIGN(4K);
    .data : { *(.data.boot) *(.data .data.*) } :data
    .bss : { *(.bss .bss.*) } :data
    ASSERT(. < 0x180000, "boot image overlaps the interrupt flag")
    .flag 0x180000 (NOLOAD) : { . += 1; } :data
    .slab 0x181000 (NOLOAD) : { . += 4K; } :data
}
