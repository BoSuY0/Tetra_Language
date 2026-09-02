#include "textflag.h"

TEXT tetra_c7_receipt_readback_before_fstat(SB), NOSPLIT|NOFRAME, $0-0
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	SYSCALL
	RET

TEXT tetra_c7_receipt_readback_pread64(SB), NOSPLIT|NOFRAME, $0-0
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	SYSCALL
	RET

TEXT tetra_c7_receipt_readback_after_fstat(SB), NOSPLIT|NOFRAME, $0-0
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	SYSCALL
	RET

TEXT tetra_c7_receipt_readback_get_seals(SB), NOSPLIT|NOFRAME, $0-0
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	BYTE $0x90
	SYSCALL
	RET

TEXT ·controlSealReceiptReadbackBeforeFstatRawV2(SB), NOSPLIT, $0-24
	MOVQ fd+0(FP), DI
	MOVQ stat+8(FP), SI
	XORQ DX, DX
	XORQ R10, R10
	XORQ R8, R8
	XORQ R9, R9
	MOVQ $5, AX
	CALL tetra_c7_receipt_readback_before_fstat(SB)
	MOVQ AX, result+16(FP)
	RET

TEXT ·controlSealReceiptReadbackPread64RawV2(SB), NOSPLIT, $0-40
	MOVQ fd+0(FP), DI
	MOVQ buffer+8(FP), SI
	MOVQ length+16(FP), DX
	MOVQ offset+24(FP), R10
	XORQ R8, R8
	XORQ R9, R9
	MOVQ $17, AX
	CALL tetra_c7_receipt_readback_pread64(SB)
	MOVQ AX, result+32(FP)
	RET

TEXT ·controlSealReceiptReadbackAfterFstatRawV2(SB), NOSPLIT, $0-24
	MOVQ fd+0(FP), DI
	MOVQ stat+8(FP), SI
	XORQ DX, DX
	XORQ R10, R10
	XORQ R8, R8
	XORQ R9, R9
	MOVQ $5, AX
	CALL tetra_c7_receipt_readback_after_fstat(SB)
	MOVQ AX, result+16(FP)
	RET

TEXT ·controlSealReceiptReadbackFcntlRawV2(SB), NOSPLIT, $0-32
	MOVQ fd+0(FP), DI
	MOVQ command+8(FP), SI
	MOVQ argument+16(FP), DX
	XORQ R10, R10
	XORQ R8, R8
	XORQ R9, R9
	MOVQ $72, AX
	CALL tetra_c7_receipt_readback_get_seals(SB)
	MOVQ AX, result+24(FP)
	RET

TEXT ·controlSealReceiptReadbackBeforeFstatAddressV2(SB), NOSPLIT|NOFRAME, $0-8
	LEAQ tetra_c7_receipt_readback_before_fstat(SB), AX
	MOVQ AX, result+0(FP)
	RET

TEXT ·controlSealReceiptReadbackPread64AddressV2(SB), NOSPLIT|NOFRAME, $0-8
	LEAQ tetra_c7_receipt_readback_pread64(SB), AX
	MOVQ AX, result+0(FP)
	RET

TEXT ·controlSealReceiptReadbackAfterFstatAddressV2(SB), NOSPLIT|NOFRAME, $0-8
	LEAQ tetra_c7_receipt_readback_after_fstat(SB), AX
	MOVQ AX, result+0(FP)
	RET

TEXT ·controlSealReceiptReadbackFcntlAddressV2(SB), NOSPLIT|NOFRAME, $0-8
	LEAQ tetra_c7_receipt_readback_get_seals(SB), AX
	MOVQ AX, result+0(FP)
	RET
