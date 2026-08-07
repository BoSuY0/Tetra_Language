package trustbootstrap

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"hash"
)

const (
	credentialHeaderBytes  = 320
	credentialMaximumBytes = 8544
	credentialAlignment    = 8
)

func RecomputePublicBundleDigest(value PublicProjection) (string, error) {
	leafBytes := uint32(len(value.LeafDER))
	intermediateBytes := uint32(len(value.IntermediateDER))
	leafOffset := uint32(credentialHeaderBytes)
	intermediateOffset := align8(leafOffset + leafBytes)
	seedOffset := align8(intermediateOffset + intermediateBytes)
	if leafBytes == 0 || leafBytes > 4096 || intermediateBytes == 0 ||
		intermediateBytes > 4096 || value.SourceHeaderBytes != credentialHeaderBytes ||
		value.SeedOffset != seedOffset || value.SeedBytes != 32 ||
		value.SourceTotalBytes != seedOffset+32 ||
		value.SourceTotalBytes > credentialMaximumBytes {
		return "", errors.New("credential public layout mismatch")
	}
	clusterUUID, err := ParseCanonicalUUIDv4(value.ClusterUUID)
	if err != nil {
		return "", err
	}
	leafDigest := sha256.Sum256(value.LeafDER)
	intermediateDigest := sha256.Sum256(value.IntermediateDER)
	if hex.EncodeToString(leafDigest[:]) != value.LeafCertificateSHA256 ||
		hex.EncodeToString(intermediateDigest[:]) != value.IntermediateCertSHA256 {
		return "", errors.New("credential certificate digest mismatch")
	}
	leaf, err := x509.ParseCertificate(value.LeafDER)
	if err != nil {
		return "", err
	}
	if leaf.NotBefore.Unix() < 0 || leaf.NotAfter.Unix() < 0 ||
		uint64(leaf.NotBefore.Unix()) != value.NotBefore ||
		uint64(leaf.NotAfter.Unix()) != value.NotAfter {
		return "", errors.New("credential leaf validity binding mismatch")
	}
	spkiDigest := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	if hex.EncodeToString(spkiDigest[:]) != value.LeafSPKISHA256 {
		return "", errors.New("credential leaf SPKI digest mismatch")
	}
	publicRaw, err := decodeCanonicalBase64(value.LeafSPKIEd25519Base64, 32, 32)
	leafPublic, ok := leaf.PublicKey.(ed25519.PublicKey)
	if err != nil || !ok || !bytes.Equal(leafPublic, publicRaw) {
		return "", errors.New("credential leaf public key mismatch")
	}
	header := [credentialHeaderBytes]byte{}
	copy(header[0:8], []byte{'T', '4', 'T', 'L', 'S', 'C', '0', '1'})
	putU16(header[8:10], 1)
	putU16(header[10:12], credentialHeaderBytes)
	putU32(header[16:20], value.SourceTotalBytes)
	putU32(header[20:24], leafOffset)
	putU32(header[24:28], leafBytes)
	putU32(header[28:32], intermediateOffset)
	putU32(header[32:36], intermediateBytes)
	putU32(header[36:40], seedOffset)
	putU32(header[40:44], 32)
	copy(header[48:64], clusterUUID[:])
	putU32(header[64:68], value.NodeID)
	putU64(header[72:80], value.NodeEpoch)
	putU64(header[80:88], value.AuthorityEpoch)
	putU64(header[88:96], value.MembershipVersion)
	putU64(header[96:104], value.NotBefore)
	putU64(header[104:112], value.NotAfter)
	for offset, encoded := range map[int]string{
		112: value.BootstrapJCSSHA256,
		144: value.AuthorityManifestSHA256,
		176: value.LeafCertificateSHA256,
		208: value.IntermediateCertSHA256,
		240: value.LeafSPKISHA256,
		272: value.CredentialProfileSHA256,
	} {
		digest, err := decodeHex32(encoded)
		if err != nil {
			return "", err
		}
		copy(header[offset:offset+32], digest[:])
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.node-tls-credential-public.v1\x00"))
	digest.Write(header[:])
	digest.Write(value.LeafDER)
	writeZeros(digest, int(intermediateOffset-leafOffset-leafBytes))
	digest.Write(value.IntermediateDER)
	writeZeros(digest, int(seedOffset-intermediateOffset-intermediateBytes))
	writeZeros(digest, 32)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func align8(value uint32) uint32 {
	return (value + credentialAlignment - 1) &^ (credentialAlignment - 1)
}

func writeZeros(target hash.Hash, count int) {
	var zero [32]byte
	for count > 0 {
		current := count
		if current > len(zero) {
			current = len(zero)
		}
		target.Write(zero[:current])
		count -= current
	}
}

func putU16(target []byte, value uint16) {
	target[0], target[1] = byte(value>>8), byte(value)
}

func putU32(target []byte, value uint32) {
	target[0], target[1], target[2], target[3] =
		byte(value>>24), byte(value>>16), byte(value>>8), byte(value)
}

func putU64(target []byte, value uint64) {
	for index := 7; index >= 0; index-- {
		target[index] = byte(value)
		value >>= 8
	}
}
