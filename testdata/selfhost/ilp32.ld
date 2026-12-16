ENTRY(kernel_main)
SECTIONS {
  . = 0x100000;
  .text : { *(.text*) }
  . = ALIGN(4096);
  .bss : { *(.bss*) }
}
