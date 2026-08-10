package policy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPrivacyClassAndPurposeJoinV1(t *testing.T) {
	left := MustPurposeMaskV1(1, 8, 11)
	right := MustPurposeMaskV1(8, 11, 12)
	got := JoinPrivacyValueV1(
		PrivacyValueV1{Class: PrivacySensitiveV1, Purposes: left},
		PrivacyValueV1{Class: PrivacySecretV1, Purposes: right},
	)
	if got.Class != PrivacySecretV1 {
		t.Fatalf("class = %v, want Secret", got.Class)
	}
	if got.Purposes != MustPurposeMaskV1(8, 11) {
		t.Fatalf("purposes = %x, want exact intersection", got.Purposes)
	}

	reserved := got.Purposes
	reserved[0] |= 1 << 24
	if err := reserved.Validate(); !errors.Is(err, ErrPrivacyReservedPurposeV1) {
		t.Fatalf("reserved purpose error = %v", err)
	}
	if _, err := PurposeMaskFromIDsV1(256); !errors.Is(err, ErrPrivacyPurposeIDV1) {
		t.Fatalf("purpose 256 error = %v", err)
	}
}

func TestPrivacyDescriptorV1ExactLayoutAndClosedDecode(t *testing.T) {
	d := PrivacyDescriptorV1{
		Class:            PrivacySecretV1,
		Flags:            PrivacyDescriptorDynamicV1 | PrivacyDescriptorImplicitFlowV1,
		Purposes:         MustPurposeMaskV1(1, 8, 11),
		SubjectID:        bytes16V1(0x11),
		ProvenanceDigest: bytes32V1(0x22),
		SinkPolicyDigest: PrivacySinkPolicyDigestBytesV1(),
	}
	raw, err := d.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	if len(raw) != PrivacyDescriptorBytesV1 {
		t.Fatalf("descriptor bytes = %d, want %d", len(raw), PrivacyDescriptorBytesV1)
	}
	if binary.LittleEndian.Uint16(raw[0:2]) != 1 || raw[2] != byte(PrivacySecretV1) ||
		binary.LittleEndian.Uint32(raw[4:8]) != 1 {
		t.Fatalf("descriptor fixed header = %x", raw[:8])
	}
	if !bytes.Equal(raw[40:56], d.SubjectID[:]) ||
		!bytes.Equal(raw[56:88], d.ProvenanceDigest[:]) ||
		!bytes.Equal(raw[88:120], d.SinkPolicyDigest[:]) ||
		!bytes.Equal(raw[120:128], make([]byte, 8)) {
		t.Fatalf("descriptor field layout drifted: %x", raw)
	}
	decoded, err := ParsePrivacyDescriptorV1(raw)
	if err != nil {
		t.Fatalf("ParsePrivacyDescriptorV1: %v", err)
	}
	if decoded != d {
		t.Fatalf("decoded = %#v, want %#v", decoded, d)
	}

	for name, mutate := range map[string]func([]byte){
		"version":  func(b []byte) { b[0] = 2 },
		"class":    func(b []byte) { b[2] = 5 },
		"flags":    func(b []byte) { b[3] = 0x80 },
		"registry": func(b []byte) { b[4] = 2 },
		"reserved purpose": func(b []byte) {
			b[11] |= 1
		},
		"zero subject":    func(b []byte) { copy(b[40:56], make([]byte, 16)) },
		"zero provenance": func(b []byte) { copy(b[56:88], make([]byte, 32)) },
		"sink digest":     func(b []byte) { b[88] ^= 1 },
		"reserved":        func(b []byte) { b[127] = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := append([]byte(nil), raw...)
			mutate(bad)
			if _, err := ParsePrivacyDescriptorV1(bad); err == nil {
				t.Fatalf("mutation %q accepted", name)
			}
		})
	}
}

func TestPrivacyProvenanceV1CanonicalPreimageAndLimits(t *testing.T) {
	parentA := bytes32V1(0xa1)
	parentB := bytes32V1(0xb2)
	node := ProvenanceNodeV1{
		Kind:                 ProvenanceJoinV1,
		Class:                PrivacySecretV1,
		Flags:                ProvenanceImplicitFlowV1,
		Purposes:             MustPurposeMaskV1(8, 11),
		SubjectID:            bytes16V1(0x33),
		SourceLocationDigest: bytes32V1(0x44),
		Parents:              [][32]byte{parentB, parentA},
		Depth:                2,
	}
	digest, preimage, err := node.DigestV1()
	if err != nil {
		t.Fatalf("DigestV1: %v", err)
	}
	var want bytes.Buffer
	want.WriteString("tetra.privacy.provenance.v1\x00")
	_ = binary.Write(&want, binary.BigEndian, uint16(ProvenanceJoinV1))
	want.WriteByte(byte(PrivacySecretV1))
	want.WriteByte(byte(ProvenanceImplicitFlowV1))
	want.Write(node.Purposes.BytesBE())
	want.Write(node.SubjectID[:])
	_ = binary.Write(&want, binary.BigEndian, uint32(0))
	want.Write(node.SourceLocationDigest[:])
	_ = binary.Write(&want, binary.BigEndian, uint16(2))
	_ = binary.Write(&want, binary.BigEndian, uint16(0))
	want.Write(parentA[:])
	want.Write(parentB[:])
	if !bytes.Equal(preimage, want.Bytes()) {
		t.Fatalf("preimage = %x, want %x", preimage, want.Bytes())
	}
	if digest != sha256.Sum256(want.Bytes()) {
		t.Fatalf("digest mismatch")
	}

	duplicate := node
	duplicate.Parents = [][32]byte{parentA, parentA}
	if _, _, err := duplicate.DigestV1(); !errors.Is(err, ErrPrivacyProvenanceParentsV1) {
		t.Fatalf("duplicate parents error = %v", err)
	}
	tooDeep := node
	tooDeep.Depth = PrivacyProvenanceDepthMaxV1 + 1
	if _, _, err := tooDeep.DigestV1(); !errors.Is(err, ErrPrivacyProvenanceLimitV1) {
		t.Fatalf("depth error = %v", err)
	}
	tooWide := node
	tooWide.Parents = make([][32]byte, PrivacyProvenanceFanoutMaxV1+1)
	for i := range tooWide.Parents {
		tooWide.Parents[i][31] = byte(i + 1)
	}
	if _, _, err := tooWide.DigestV1(); !errors.Is(err, ErrPrivacyProvenanceLimitV1) {
		t.Fatalf("fanout error = %v", err)
	}
	missingLocation := node
	missingLocation.SourceLocationDigest = [32]byte{}
	if _, _, err := missingLocation.DigestV1(); !errors.Is(
		err,
		ErrPrivacyProvenanceUnknownV1,
	) {
		t.Fatalf("missing source location error = %v", err)
	}
}

func TestPrivacyProvenanceBalancedJoinV1IsDeterministicAndBounded(t *testing.T) {
	parents := make([]ProvenanceParentV1, 33)
	for i := range parents {
		parents[i] = ProvenanceParentV1{Digest: bytes32V1(byte(i + 1)), Depth: 1}
	}
	request := ProvenanceJoinRequestV1{
		Class:                PrivacySensitiveV1,
		Purposes:             MustPurposeMaskV1(11),
		SubjectID:            bytes16V1(0x51),
		SourceLocationDigest: bytes32V1(0x52),
		Parents:              parents,
	}
	first, err := BuildBalancedProvenanceJoinV1(request, PrivacyProvenanceFunctionNodesMaxV1)
	if err != nil {
		t.Fatalf("BuildBalancedProvenanceJoinV1: %v", err)
	}
	reversed := request
	reversed.Parents = append([]ProvenanceParentV1(nil), parents...)
	for i, j := 0, len(reversed.Parents)-1; i < j; i, j = i+1, j-1 {
		reversed.Parents[i], reversed.Parents[j] = reversed.Parents[j], reversed.Parents[i]
	}
	second, err := BuildBalancedProvenanceJoinV1(reversed, PrivacyProvenanceFunctionNodesMaxV1)
	if err != nil {
		t.Fatalf("reversed join: %v", err)
	}
	if first.Root != second.Root || len(first.Nodes) != len(second.Nodes) {
		t.Fatalf("balanced join is not deterministic: %#v %#v", first, second)
	}
	for _, n := range first.Nodes {
		if len(n.Parents) > PrivacyProvenanceFanoutMaxV1 || n.Depth > PrivacyProvenanceDepthMaxV1 {
			t.Fatalf("unbounded join node: %#v", n)
		}
	}
	if _, err := BuildBalancedProvenanceJoinV1(request, 1); !errors.Is(
		err,
		ErrPrivacyProvenanceLimitV1,
	) {
		t.Fatalf("node budget error = %v", err)
	}

	moduleMax := request
	moduleMax.Parents = provenanceParentsV1(PrivacyProvenanceModuleNodesMaxV1)
	if _, err := BuildBalancedProvenanceJoinV1(
		moduleMax,
		PrivacyProvenanceModuleNodesMaxV1,
	); !errors.Is(err, ErrPrivacyProvenanceLimitV1) {
		t.Fatalf("function node cap error = %v", err)
	}

	tooMany := request
	tooMany.Parents = provenanceParentsV1(PrivacyProvenanceModuleNodesMaxV1 + 1)
	if _, err := BuildBalancedProvenanceJoinV1(
		tooMany,
		PrivacyProvenanceModuleNodesMaxV1+1,
	); !errors.Is(err, ErrPrivacyProvenanceLimitV1) {
		t.Fatalf("module node cap error = %v", err)
	}
}

func provenanceParentsV1(count int) []ProvenanceParentV1 {
	parents := make([]ProvenanceParentV1, count)
	for index := range parents {
		binary.BigEndian.PutUint64(parents[index].Digest[24:], uint64(index+1))
		parents[index].Depth = 1
	}
	return parents
}

func TestRemotePrivacyEnvelopeV1ExactLayoutAndPolicy(t *testing.T) {
	e := RemotePrivacyEnvelopeV1{
		Class:            PrivacySensitiveV1,
		Flags:            RemotePrivacyDynamicV1 | RemotePrivacyImplicitFlowV1,
		Purposes:         MustPurposeMaskV1(8, 11),
		ProvenanceDigest: bytes32V1(0x61),
	}
	raw, err := e.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	if len(raw) != RemotePrivacyEnvelopeBytesV1 || binary.BigEndian.Uint16(raw[:2]) != 1 ||
		binary.BigEndian.Uint32(raw[4:8]) != 1 {
		t.Fatalf("remote envelope header/layout = %x", raw)
	}
	decoded, err := ParseRemotePrivacyEnvelopeV1(raw)
	if err != nil || decoded != e {
		t.Fatalf("decoded = %#v, err = %v", decoded, err)
	}
	wantIdentity := sha256.Sum256(append(
		[]byte("tetra.actor.remote-privacy-envelope.v1\x00"),
		raw...,
	))
	if got := e.IdentityV1(); got != wantIdentity {
		t.Fatalf("identity = %x, want %x", got, wantIdentity)
	}

	credential := e
	credential.Class = PrivacyCredentialV1
	if _, err := credential.MarshalBinary(); !errors.Is(err, ErrPrivacyClassDeniedV1) {
		t.Fatalf("credential error = %v", err)
	}
	missingRemote := e
	missingRemote.Purposes = MustPurposeMaskV1(8)
	if _, err := missingRemote.MarshalBinary(); !errors.Is(err, ErrPrivacyPurposeDeniedV1) {
		t.Fatalf("actor.remote error = %v", err)
	}
	if err := ValidateRemoteEncodedValueBytesV1(65457); err == nil {
		t.Fatalf("oversized MESSAGE value accepted")
	}
	if err := ValidateRemoteSpawnStateBytesV1(65137); err == nil {
		t.Fatalf("oversized SPAWN state accepted")
	}
}

func TestPrivacySinkPolicyV1RejectsBeforeEffect(t *testing.T) {
	allowed := PrivacyValueV1{
		Class:      PrivacySensitiveV1,
		Purposes:   MustPurposeMaskV1(8),
		Provenance: bytes32V1(0x71),
	}
	called := false
	err := InvokePrivacySinkV1(9, "network.send", allowed, func() error {
		called = true
		return nil
	})
	if err != nil || !called {
		t.Fatalf("allowed sink err=%v called=%t", err, called)
	}

	for name, value := range map[string]PrivacyValueV1{
		"class":      {Class: PrivacySecretV1, Purposes: MustPurposeMaskV1(8), Provenance: bytes32V1(1)},
		"purpose":    {Class: PrivacySensitiveV1, Purposes: MustPurposeMaskV1(1), Provenance: bytes32V1(1)},
		"provenance": {Class: PrivacySensitiveV1, Purposes: MustPurposeMaskV1(8)},
		"credential": {Class: PrivacyCredentialV1, Purposes: MustPurposeMaskV1(8), Provenance: bytes32V1(1)},
	} {
		t.Run(name, func(t *testing.T) {
			called = false
			if err := InvokePrivacySinkV1(9, "network.send", value, func() error {
				called = true
				return nil
			}); err == nil {
				t.Fatalf("denied sink accepted")
			}
			if called {
				t.Fatalf("effect ran before %s denial", name)
			}
		})
	}

}

func TestPrivacyProductionPolicyExcludesNonPromotingFixtureBranches(t *testing.T) {
	if sink, ok := LookupPrivacySinkV1(24); ok {
		t.Fatalf("production registry exposes non-promoting sink: %#v", sink)
	}
	record := privacyRecordForConsumeTestV1()
	record.Issuer = PrivacyIssuerV1(3)
	if err := record.ValidateV1(); !errors.Is(err, ErrPrivacyTokenBindingV1) {
		t.Fatalf("production record accepted non-promoting issuer: %v", err)
	}
}

func TestConsentTokenAndRecordV1ExactABI(t *testing.T) {
	token := ConsentTokenV1(bytes16V1(0x81))
	if err := token.Validate(); err != nil {
		t.Fatalf("token validation: %v", err)
	}
	if err := (ConsentTokenV1{}).Validate(); !errors.Is(err, ErrPrivacyTokenUnknownV1) {
		t.Fatalf("zero token error = %v", err)
	}
	record := PrivacyTokenRecordV1{
		Token:                 token,
		State:                 PrivacyTokenIssuedV1,
		Issuer:                PrivacyIssuerHostGestureV1,
		SourceClass:           PrivacySecretV1,
		TargetClass:           PrivacySensitiveV1,
		PurposeID:             8,
		SinkID:                9,
		ProcessEpoch:          bytes16V1(0x82),
		PolicyEpoch:           7,
		IssuedMonoNS:          100_000_000,
		ExpiresMonoNS:         200_000_000,
		SubjectID:             bytes16V1(0x83),
		ProvenanceDigest:      bytes32V1(0x84),
		PurposeRegistryDigest: PrivacyPurposeRegistryDigestBytesV1(),
		SinkPolicyDigest:      PrivacySinkPolicyDigestBytesV1(),
		AuthorizationDigest:   bytes32V1(0x85),
		AuditSequence:         11,
		CallerActorSlot:       12,
		CallerRouteIndex:      13,
		CallerActorGeneration: 14,
	}
	raw, err := record.MarshalBinary()
	if err != nil {
		t.Fatalf("record MarshalBinary: %v", err)
	}
	if len(raw) != PrivacyTokenRecordBytesV1 ||
		binary.LittleEndian.Uint32(raw[16:20]) != uint32(PrivacyTokenIssuedV1) ||
		binary.LittleEndian.Uint64(raw[232:240]) != 14 ||
		!bytes.Equal(raw[240:256], make([]byte, 16)) {
		t.Fatalf("token record layout drifted: %x", raw)
	}
	decoded, err := ParsePrivacyTokenRecordV1(raw)
	if err != nil || decoded != record {
		t.Fatalf("decoded = %#v, err = %v", decoded, err)
	}
	bad := append([]byte(nil), raw...)
	bad[255] = 1
	if _, err := ParsePrivacyTokenRecordV1(bad); err == nil {
		t.Fatalf("nonzero token record reserved bytes accepted")
	}
	shortTTL := record
	shortTTL.ExpiresMonoNS = shortTTL.IssuedMonoNS + PrivacyTokenTTLMinNSV1 - 1
	if err := shortTTL.ValidateV1(); !errors.Is(err, ErrPrivacyTokenExpiredV1) {
		t.Fatalf("short TTL error = %v", err)
	}
	longTTL := record
	longTTL.ExpiresMonoNS = longTTL.IssuedMonoNS + PrivacyTokenTTLMaxNSV1 + 1
	if err := longTTL.ValidateV1(); !errors.Is(err, ErrPrivacyTokenExpiredV1) {
		t.Fatalf("long TTL error = %v", err)
	}
	targetAboveSink := record
	targetAboveSink.TargetClass = PrivacySecretV1
	if err := targetAboveSink.ValidateV1(); !errors.Is(err, ErrPrivacyClassDeniedV1) {
		t.Fatalf("target-above-sink error = %v", err)
	}
	credentialGeneric := record
	credentialGeneric.SourceClass = PrivacyCredentialV1
	if err := credentialGeneric.ValidateV1(); !errors.Is(err, ErrPrivacyClassDeniedV1) {
		t.Fatalf("generic credential error = %v", err)
	}
}

func TestPrivacyTokenConsumeV1IsLinearAndDeniesBeforeSink(t *testing.T) {
	record := privacyRecordForConsumeTestV1()
	request := PrivacyConsumeRequestV1{
		Token:            record.Token,
		SourceClass:      record.SourceClass,
		TargetClass:      record.TargetClass,
		PurposeID:        record.PurposeID,
		SinkID:           record.SinkID,
		ProcessEpoch:     record.ProcessEpoch,
		PolicyEpoch:      record.PolicyEpoch,
		SubjectID:        record.SubjectID,
		ProvenanceDigest: record.ProvenanceDigest,
		Capability:       "network.send",
		NowMonoNS:        150_000_000,
	}
	domain := NewPrivacyPolicyDomainV1(9)
	if err := domain.RegisterIssuedV1(record); err != nil {
		t.Fatalf("RegisterIssuedV1: %v", err)
	}
	called := 0
	if err := domain.ConsumeV1(request, func() error {
		called++
		return nil
	}); err != nil {
		t.Fatalf("ConsumeV1: %v", err)
	}
	if called != 1 {
		t.Fatalf("sink calls = %d, want one", called)
	}
	if err := domain.ConsumeV1(request, func() error {
		called++
		return nil
	}); !errors.Is(err, ErrPrivacyTokenConsumedV1) {
		t.Fatalf("double consume error = %v", err)
	}
	if called != 1 {
		t.Fatalf("sink called after double consume: %d", called)
	}

	wrong := privacyRecordForConsumeTestV1()
	wrong.Token = ConsentTokenV1(bytes16V1(0x99))
	domain = NewPrivacyPolicyDomainV1(9)
	if err := domain.RegisterIssuedV1(wrong); err != nil {
		t.Fatalf("insert wrong binding fixture: %v", err)
	}
	wrongRequest := request
	wrongRequest.Token = wrong.Token
	wrongRequest.SubjectID[0] ^= 1
	called = 0
	if err := domain.ConsumeV1(wrongRequest, func() error {
		called++
		return nil
	}); !errors.Is(err, ErrPrivacyTokenBindingV1) {
		t.Fatalf("binding error = %v", err)
	}
	if called != 0 {
		t.Fatalf("sink ran before binding denial")
	}
}

func TestPrivacyTokenConsumeV1ExpiresIssuedTokenBeforeSink(t *testing.T) {
	record := privacyRecordForConsumeTestV1()
	domain := NewPrivacyPolicyDomainV1(record.PolicyEpoch)
	if err := domain.RegisterIssuedV1(record); err != nil {
		t.Fatalf("RegisterIssuedV1: %v", err)
	}
	request := privacyRequestForConsumeTestV1(record)
	request.NowMonoNS = record.ExpiresMonoNS
	called := false
	err := domain.ConsumeV1(request, func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrPrivacyTokenExpiredV1) || called {
		t.Fatalf("expired consume err=%v called=%t", err, called)
	}

	shard := &domain.shards[privacyPolicyShardIndexV1(record.Token)]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	for index := range shard.slots {
		slot := &shard.slots[index]
		if !slot.occupied || slot.tokenV1() != record.Token {
			continue
		}
		if got := PrivacyTokenStateV1(slot.state.Load()); got != PrivacyTokenExpiredV1 {
			t.Fatalf("expired token state = %d, want %d", got, PrivacyTokenExpiredV1)
		}
		if got := PrivacyTokenStateV1(binary.LittleEndian.Uint32(slot.raw[16:20])); got != PrivacyTokenExpiredV1 {
			t.Fatalf("published token state = %d, want %d", got, PrivacyTokenExpiredV1)
		}
		return
	}
	t.Fatalf("registered token disappeared")
}

func TestPrivacyPolicyDomainV1UsesClosedShardAndAuditBounds(t *testing.T) {
	domain := NewPrivacyPolicyDomainV1(9)
	if len(domain.shards) != PrivacyPolicyShardCountV1 ||
		len(domain.shards[0].slots) != PrivacyPolicySlotsPerShardV1 ||
		len(domain.audit) != PrivacyPolicyAuditEventsMaxV1 ||
		PrivacyPolicyTokenStorageBytesV1 != 1024*1024 {
		t.Fatalf("policy domain bounds drifted")
	}

	records := privacyRecordsForOneShardV1(t, PrivacyPolicySlotsPerShardV1+1)
	for index := 0; index < PrivacyPolicySlotsPerShardV1; index++ {
		if err := domain.RegisterIssuedV1(records[index]); err != nil {
			t.Fatalf("register shard slot %d: %v", index, err)
		}
	}
	if err := domain.RegisterIssuedV1(records[PrivacyPolicySlotsPerShardV1]); !errors.Is(
		err,
		ErrPrivacyTokenLimitV1,
	) {
		t.Fatalf("full shard error = %v", err)
	}

	domain = NewPrivacyPolicyDomainV1(9)
	record := privacyRecordForConsumeTestV1()
	if err := domain.RegisterIssuedV1(record); err != nil {
		t.Fatalf("RegisterIssuedV1: %v", err)
	}
	domain.auditCount = PrivacyPolicyAuditEventsMaxV1
	called := false
	err := domain.ConsumeV1(privacyRequestForConsumeTestV1(record), func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrPrivacyAuditUnavailableV1) || called {
		t.Fatalf("audit saturation err=%v called=%t", err, called)
	}
	shard := &domain.shards[privacyPolicyShardIndexV1(record.Token)]
	for index := range shard.slots {
		slot := &shard.slots[index]
		if slot.occupied && slot.tokenV1() == record.Token &&
			PrivacyTokenStateV1(slot.state.Load()) != PrivacyTokenIssuedV1 {
			t.Fatalf("audit denial consumed token: state=%d", slot.state.Load())
		}
	}
}

func TestPrivacyPolicyDomainV1ConcurrentConsumeHasOneLinearization(t *testing.T) {
	record := privacyRecordForConsumeTestV1()
	domain := NewPrivacyPolicyDomainV1(record.PolicyEpoch)
	if err := domain.RegisterIssuedV1(record); err != nil {
		t.Fatalf("RegisterIssuedV1: %v", err)
	}
	request := privacyRequestForConsumeTestV1(record)
	var sinkCalls atomic.Int32
	var successes atomic.Int32
	var wg sync.WaitGroup
	for index := 0; index < 32; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := domain.ConsumeV1(request, func() error {
				sinkCalls.Add(1)
				return nil
			})
			if err == nil {
				successes.Add(1)
				return
			}
			if !errors.Is(err, ErrPrivacyTokenConsumedV1) {
				t.Errorf("concurrent consume error = %v", err)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 || sinkCalls.Load() != 1 {
		t.Fatalf("successes=%d sink calls=%d, want 1/1", successes.Load(), sinkCalls.Load())
	}
	if domain.auditCount != 32 {
		t.Fatalf("audit events = %d, want 32", domain.auditCount)
	}
}

func TestPrivacyPolicyDomainV1RevocationPrecedesSink(t *testing.T) {
	record := privacyRecordForConsumeTestV1()
	domain := NewPrivacyPolicyDomainV1(record.PolicyEpoch)
	if err := domain.RegisterIssuedV1(record); err != nil {
		t.Fatalf("RegisterIssuedV1: %v", err)
	}
	domain.RevokeAllV1()
	called := false
	err := domain.ConsumeV1(privacyRequestForConsumeTestV1(record), func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrPrivacyTokenRevokedV1) || called {
		t.Fatalf("revoked consume err=%v called=%t", err, called)
	}
}

func TestMissingIndirectPrivacySummaryV1FailsClosed(t *testing.T) {
	summary := MissingIndirectPrivacySummaryV1()
	if summary.Result.Class != PrivacyCredentialV1 || !summary.Result.Purposes.IsEmpty() ||
		summary.Result.Provenance != UnknownDispatchProvenanceDigestV1() ||
		!summary.HasObservableEffects ||
		summary.ObservableEffects.Class != PrivacyCredentialV1 ||
		!summary.ObservableEffects.Purposes.IsEmpty() ||
		summary.ObservableEffects.Provenance != UnknownDispatchProvenanceDigestV1() {
		t.Fatalf("missing dispatch summary = %#v", summary)
	}
	if err := summary.ValidateV1(); err != nil {
		t.Fatalf("missing dispatch summary validation: %v", err)
	}
	bad := summary
	bad.ObservableEffects.Flags = 0
	if err := bad.ValidateV1(); !errors.Is(err, ErrPrivacyProvenanceUnknownV1) {
		t.Fatalf("missing dispatch dynamic flag error = %v", err)
	}
	if _, err := summary.DigestV1(); err != nil {
		t.Fatalf("missing dispatch summary digest: %v", err)
	}
}

func privacyRecordForConsumeTestV1() PrivacyTokenRecordV1 {
	return PrivacyTokenRecordV1{
		Token:                 ConsentTokenV1(bytes16V1(0x91)),
		State:                 PrivacyTokenIssuedV1,
		Issuer:                PrivacyIssuerHostGestureV1,
		SourceClass:           PrivacySecretV1,
		TargetClass:           PrivacySensitiveV1,
		PurposeID:             8,
		SinkID:                9,
		ProcessEpoch:          bytes16V1(0x92),
		PolicyEpoch:           9,
		IssuedMonoNS:          100_000_000,
		ExpiresMonoNS:         200_000_000,
		SubjectID:             bytes16V1(0x93),
		ProvenanceDigest:      bytes32V1(0x94),
		PurposeRegistryDigest: PrivacyPurposeRegistryDigestBytesV1(),
		SinkPolicyDigest:      PrivacySinkPolicyDigestBytesV1(),
		AuthorizationDigest:   bytes32V1(0x95),
		AuditSequence:         1,
	}
}

func privacyRequestForConsumeTestV1(record PrivacyTokenRecordV1) PrivacyConsumeRequestV1 {
	return PrivacyConsumeRequestV1{
		Token:            record.Token,
		SourceClass:      record.SourceClass,
		TargetClass:      record.TargetClass,
		PurposeID:        record.PurposeID,
		SinkID:           record.SinkID,
		ProcessEpoch:     record.ProcessEpoch,
		PolicyEpoch:      record.PolicyEpoch,
		SubjectID:        record.SubjectID,
		ProvenanceDigest: record.ProvenanceDigest,
		Capability:       "network.send",
		NowMonoNS:        150_000_000,
	}
}

func privacyRecordsForOneShardV1(t *testing.T, count int) []PrivacyTokenRecordV1 {
	t.Helper()
	out := make([]PrivacyTokenRecordV1, 0, count)
	targetShard := -1
	for candidate := uint64(1); len(out) < count; candidate++ {
		record := privacyRecordForConsumeTestV1()
		binary.BigEndian.PutUint64(record.Token[8:], candidate)
		shard := privacyPolicyShardIndexV1(record.Token)
		if targetShard < 0 {
			targetShard = shard
		}
		if shard == targetShard {
			out = append(out, record)
		}
		if candidate > 1_000_000 {
			t.Fatalf("could not find %d tokens for shard %d", count, targetShard)
		}
	}
	return out
}

func bytes16V1(fill byte) [16]byte {
	var out [16]byte
	for i := range out {
		out[i] = fill
	}
	return out
}

func bytes32V1(fill byte) [32]byte {
	var out [32]byte
	for i := range out {
		out[i] = fill
	}
	return out
}
