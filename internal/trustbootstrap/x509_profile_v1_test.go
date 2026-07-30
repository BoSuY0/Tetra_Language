package trustbootstrap

import "testing"

func TestFrozenCertificateChainMatchesClosedProfile(t *testing.T) {
	fixture, err := LoadPublicFixture(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateFrozenCertificateChain(
		fixture.RootCertificateDER,
		fixture.Projection.IntermediateDER,
		fixture.Projection.LeafDER,
		fixture.Projection.ClusterUUID,
		fixture.Projection.NodeID,
		fixture.Context.ValidationTime,
	); err != nil {
		t.Fatal(err)
	}
}

func TestSerialDerivationIsPositiveNonzeroAndDeterministic(t *testing.T) {
	serial := DeriveSerial(
		"tetra.x509.serial.node-leaf.v1\x00",
		[]byte("frozen-public-input"),
	)
	if len(serial) != 16 || serial[0]&0x80 != 0 || serial[0] == 0 {
		t.Fatalf("serial is not a positive nonzero 16-byte DER content: %x", serial)
	}
	again := DeriveSerial(
		"tetra.x509.serial.node-leaf.v1\x00",
		[]byte("frozen-public-input"),
	)
	if string(serial) != string(again) {
		t.Fatal("serial derivation is nondeterministic")
	}
}
