ENTRY(tetra_broker_start_v1)

SECTIONS
{
  . = SIZEOF_HEADERS;
  .text : ALIGN(4096) { *(.text .text.*) }
  .rodata : ALIGN(4096) { *(.rodata .rodata.*) }
  .note.tetra.relink : ALIGN(4) { KEEP(*(.note.tetra.relink)) }
  .note.gnu.property : ALIGN(8) { KEEP(*(.note.gnu.property)) }
  .data.rel.ro : ALIGN(4096) { *(.data.rel.ro .data.rel.ro.*) }
  .data : ALIGN(4096) { *(.data .data.*) }
  .bss : ALIGN(4096) { *(.bss .bss.* COMMON) }
  /DISCARD/ : { *(.comment .note.GNU-stack) }
}
