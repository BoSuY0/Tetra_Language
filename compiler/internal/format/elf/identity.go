package elf

import "debug/elf"

func (img *Image) linuxX64Identity() (int, uint16) {
	if img.PositionIndependent {
		return 0, uint16(elf.ET_DYN)
	}
	return LinuxX64BaseVaddr, uint16(elf.ET_EXEC)
}
