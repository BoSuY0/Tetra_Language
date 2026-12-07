package macho

import (
	"crypto/sha256"
	"encoding/binary"
)

const (
	signatureHeaderSize = 20
	codeDirectorySize   = 88
	signaturePageSize   = 4096
	signatureIdentity   = "tetra.executable\x00"
)

func signatureSize(code int) int {
	slots := alignUp(code, signaturePageSize) / signaturePageSize
	return alignUp(signatureHeaderSize+codeDirectorySize+len(signatureIdentity)+slots*sha256.Size, 16)
}

// adHocSignature covers every byte before LC_CODE_SIGNATURE's data offset.
// The loader verifies these page hashes; there is no certificate or private key.
func adHocSignature(code []byte, executableBytes int) []byte {
	out := make([]byte, signatureSize(len(code)))
	slots := alignUp(len(code), signaturePageSize) / signaturePageSize
	hashOff := codeDirectorySize + len(signatureIdentity)
	dirBytes := hashOff + slots*sha256.Size
	be := binary.BigEndian
	be.PutUint32(out, 0xfade0cc0) // CSMAGIC_EMBEDDED_SIGNATURE
	be.PutUint32(out[4:], uint32(signatureHeaderSize+dirBytes))
	be.PutUint32(out[8:], 1)
	be.PutUint32(out[16:], signatureHeaderSize) // sole slot is CSSLOT_CODEDIRECTORY
	dir := out[signatureHeaderSize:]
	fields := []uint32{
		0xfade0c02, uint32(dirBytes), 0x20400, 0x20002, // CS_LINKER_SIGNED | CS_ADHOC
		uint32(hashOff), codeDirectorySize, 0, uint32(slots), uint32(len(code)),
	}
	for i, value := range fields {
		be.PutUint32(dir[4*i:], value)
	}
	dir[36], dir[37], dir[39] = sha256.Size, 2, 12 // SHA-256, log2 of the page size.
	be.PutUint64(dir[72:], uint64(executableBytes))
	be.PutUint64(dir[80:], 1) // CS_EXECSEG_MAIN_BINARY
	copy(dir[codeDirectorySize:], signatureIdentity)
	for i := range slots {
		at := i * signaturePageSize
		hash := sha256.Sum256(code[at:min(at+signaturePageSize, len(code))])
		copy(dir[hashOff+i*sha256.Size:], hash[:])
	}
	return out
}
