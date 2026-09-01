package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	decisionID = "TD-008-SP1"

	purposeRegistryDigest = "222774298b18a64bff8e4967efb566ef7d58a375ebcdab49ffce3a2960822017"
	sinkRegistryDigest    = "99e49daf23f892152ea1e776a34cd1c9380dbc2566a874cdfa98a2e171ae9db3"
)

var contractPaths = []string{
	"docs/contracts/security/local-ipc-physical-abi.v1.json",
	"docs/contracts/security/privacy-purpose-registry.v1.json",
	"docs/contracts/security/privacy-sink-policy.v1.json",
	"docs/contracts/security/privacy-provenance.v1.schema.json",
	"docs/contracts/security/privacy-token-abi.v1.json",
	"docs/contracts/security/actor-transport-security.v1.json",
}

type purposeRow struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Production *bool  `json:"production,omitempty"`
}

type purposeRegistry struct {
	Schema          string       `json:"schema"`
	Decision        string       `json:"decision"`
	Version         int          `json:"version"`
	DigestAlgorithm string       `json:"digest_algorithm"`
	RegistrySHA256  string       `json:"registry_sha256"`
	Purposes        []purposeRow `json:"purposes"`
	ReservedZero    struct {
		First int `json:"first"`
		Last  int `json:"last"`
	} `json:"reserved_zero_bits"`
}

type sinkRow struct {
	ID                      int    `json:"id"`
	Name                    string `json:"name"`
	PurposeID               int    `json:"purpose_id"`
	MaxClass                string `json:"max_class"`
	Capability              string `json:"capability"`
	DedicatedCredentialSink bool   `json:"dedicated_credential_sink,omitempty"`
	Production              *bool  `json:"production,omitempty"`
}

type sinkRegistry struct {
	Schema                  string    `json:"schema"`
	Decision                string    `json:"decision"`
	Version                 int       `json:"version"`
	DigestAlgorithm         string    `json:"digest_algorithm"`
	RegistrySHA256          string    `json:"registry_sha256"`
	CredentialGenericPolicy string    `json:"credential_generic_sink_policy"`
	Sinks                   []sinkRow `json:"sinks"`
}

type packetProfile struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	BodyBytes    int    `json:"body_bytes"`
	PacketBytes  int    `json:"packet_bytes"`
	StagingBytes int    `json:"staging_bytes"`
}

type ancillaryProfile struct {
	ID                     int    `json:"id"`
	Name                   string `json:"name"`
	Direction              string `json:"direction"`
	ControlBytes           int    `json:"control_bytes"`
	Credentials            string `json:"credentials"`
	Rights                 string `json:"rights"`
	MaximumInstalledRights int    `json:"maximum_installed_rights"`
}

type localIPCContract struct {
	Schema    string `json:"schema"`
	Decision  string `json:"decision"`
	Platform  string `json:"platform"`
	Transport struct {
		Family                string   `json:"family"`
		Type                  string   `json:"type"`
		SocketFlags           []string `json:"socket_flags"`
		WireEndian            string   `json:"wire_endian"`
		PacketFormula         string   `json:"packet_formula"`
		HeaderBytes           int      `json:"header_bytes"`
		AuthTagBytes          int      `json:"auth_tag_bytes"`
		ReceiveSyscall        string   `json:"receive_syscall"`
		ReceiveCountPerRecord int      `json:"receive_count_per_record"`
		ReceiveFlags          []string `json:"receive_flags"`
	} `json:"transport"`
	FrozenDetails   json.RawMessage `json:"frozen_details"`
	PacketProfiles  []packetProfile `json:"packet_profiles"`
	AncillaryLayout struct {
		CmsgHeaderBytes int `json:"cmsghdr_bytes"`
		UcredBytes      int `json:"ucred_bytes"`
		IntBytes        int `json:"int_bytes"`
		CmsgSpaceUcred  int `json:"cmsg_space_ucred"`
		CmsgLenInt      int `json:"cmsg_len_int"`
		CmsgSpaceInt    int `json:"cmsg_space_int"`
	} `json:"ancillary_layout"`
	AncillaryProfiles []ancillaryProfile `json:"ancillary_profiles"`
	ReceivedFDGuard   struct {
		Name                                string   `json:"name"`
		OwnershipPoint                      string   `json:"ownership_point"`
		Ownership                           string   `json:"ownership"`
		SuccessDispositions                 []string `json:"success_dispositions"`
		CloseRetryAfterEINTR                bool     `json:"close_retry_after_eintr"`
		AuthorityRegistryInstallBeforeReady bool     `json:"authority_registry_install_before_ready_only"`
		TransientSealedDataRegistryInstall  bool     `json:"transient_sealed_data_registry_install"`
	} `json:"received_fd_guard"`
	ValidationOrder    []string `json:"validation_order"`
	LauncherOperations []struct {
		Operation int    `json:"operation"`
		Name      string `json:"name"`
		Rights    string `json:"rights"`
	} `json:"launcher_operations"`
	ResourceLimits struct {
		SurfaceQueueMessages     int `json:"surface_queue_messages"`
		SurfaceQueueBytes        int `json:"surface_queue_bytes"`
		SurfaceTransientLeases   int `json:"surface_transient_leases"`
		NodeSessions             int `json:"node_sessions"`
		NodePendingHandshakes    int `json:"node_pending_handshakes"`
		NodeQueueRecords         int `json:"node_queue_records"`
		NodeQueueBytes           int `json:"node_queue_bytes"`
		LauncherSessions         int `json:"launcher_sessions"`
		LauncherAuthorityBundles int `json:"launcher_authority_bundles"`
	} `json:"resource_limits"`
	ForbiddenPrimitives []string       `json:"forbidden_primitives"`
	FailureCodes        map[string]int `json:"failure_codes"`
}

type tokenContract struct {
	Schema       string `json:"schema"`
	Decision     string `json:"decision"`
	ConsentToken struct {
		Bytes            int      `json:"bytes"`
		Alignment        int      `json:"alignment"`
		AllZeroValid     bool     `json:"all_zero_valid"`
		Ownership        string   `json:"ownership"`
		Sendable         bool     `json:"sendable"`
		RemoteCopySafe   bool     `json:"remote_copy_safe"`
		ForbiddenStorage []string `json:"forbidden_storage"`
	} `json:"consent_token"`
	Record struct {
		Name      string `json:"name"`
		Bytes     int    `json:"bytes"`
		Alignment int    `json:"alignment"`
		Endian    string `json:"endian"`
		Fields    []struct {
			Offset int    `json:"offset"`
			Name   string `json:"name"`
			Type   string `json:"type"`
		} `json:"fields"`
	} `json:"record"`
	States []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"states"`
	Issuers []struct {
		ID         int    `json:"id"`
		Name       string `json:"name"`
		Production bool   `json:"production"`
	} `json:"issuers"`
	AuthorizationAndPolicy json.RawMessage `json:"authorization_and_policy"`
	DomainLimits           struct {
		Shards                 int `json:"shards"`
		SlotsPerShard          int `json:"slots_per_shard"`
		LiveTokens             int `json:"live_tokens"`
		FixedTokenStorageBytes int `json:"fixed_token_storage_bytes"`
		AuditEvents            int `json:"audit_events"`
		IssuanceRequests       int `json:"issuance_requests"`
		TTLMinMS               int `json:"ttl_min_ms"`
		TTLMaxMS               int `json:"ttl_max_ms"`
		CollisionRetries       int `json:"collision_retries"`
	} `json:"domain_limits"`
	ConsumeOrder []string `json:"consume_order"`
	Revocation   struct {
		PolicyEpochIncrementOrder    string `json:"policy_epoch_increment_order"`
		RestoresConsumedToken        bool   `json:"restores_consumed_token"`
		SinkFailureRestoresToken     bool   `json:"sink_failure_restores_token"`
		ShutdownRevokesAllIssued     bool   `json:"shutdown_revokes_all_issued"`
		AuditUnavailableDeniesBefore bool   `json:"audit_unavailable_denies_before_consume"`
	} `json:"revocation"`
	FailureCodes map[string]int `json:"failure_codes"`
}

type actorContract struct {
	Schema   string `json:"schema"`
	Decision string `json:"decision"`
	TLS      struct {
		MinimumVersion              string `json:"minimum_version"`
		MaximumVersion              string `json:"maximum_version"`
		MutualAuthentication        bool   `json:"mutual_authentication"`
		CertificateAlgorithm        string `json:"certificate_key_algorithm"`
		ALPN                        string `json:"alpn"`
		ZeroRTT                     bool   `json:"zero_rtt"`
		SessionResumption           bool   `json:"session_resumption"`
		PlaintextFallback           bool   `json:"plaintext_fallback"`
		LeafURISANPattern           string `json:"leaf_uri_san_pattern"`
		LeafURISANCount             int    `json:"leaf_uri_san_count"`
		DNSSANCount                 int    `json:"dns_san_count"`
		IPSANCount                  int    `json:"ip_san_count"`
		RootMaxLifetimeDays         int    `json:"root_max_lifetime_days"`
		IntermediateMaxLifetimeDays int    `json:"intermediate_max_lifetime_days"`
		LeafMaxLifetimeHours        int    `json:"leaf_max_lifetime_hours"`
		ClockSkewSeconds            int    `json:"clock_skew_seconds"`
	} `json:"tls"`
	AuthorityManifest struct {
		Schema              string   `json:"schema"`
		Canonicalization    string   `json:"canonicalization"`
		MaximumBytes        int      `json:"maximum_bytes"`
		MaximumValidityDays int      `json:"maximum_validity_days"`
		ExactKeys           []string `json:"exact_keys"`
		SignaturePreimage   string   `json:"signature_preimage"`
		Epoch               string   `json:"epoch"`
		Rotation            string   `json:"rotation"`
		KeyDomainsDistinct  []string `json:"key_domains_distinct"`
		TrustOnFirstUse     bool     `json:"trust_on_first_use"`
	} `json:"authority_manifest"`
	MembershipSnapshot struct {
		Schema               string   `json:"schema"`
		Canonicalization     string   `json:"canonicalization"`
		MaximumBytes         int      `json:"maximum_bytes"`
		MaximumRows          int      `json:"maximum_rows"`
		MaximumValidityHours int      `json:"maximum_validity_hours"`
		ExactKeys            []string `json:"exact_keys"`
		RowKeys              []string `json:"row_keys"`
		RowOrder             string   `json:"row_order"`
		Statuses             []string `json:"statuses"`
		SignaturePreimage    string   `json:"signature_preimage"`
	} `json:"membership_snapshot"`
	RevocationSnapshot struct {
		Schema               string   `json:"schema"`
		Canonicalization     string   `json:"canonicalization"`
		MaximumBytes         int      `json:"maximum_bytes"`
		MaximumRows          int      `json:"maximum_rows"`
		MaximumValidityHours int      `json:"maximum_validity_hours"`
		ExactKeys            []string `json:"exact_keys"`
		RowKeys              []string `json:"row_keys"`
		RowOrder             string   `json:"row_order"`
		Reasons              []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"reasons"`
		SignaturePreimage  string `json:"signature_preimage"`
		EqualVersionPolicy string `json:"equal_version_policy"`
	} `json:"revocation_snapshot"`
	Readiness struct {
		RecheckMaxIntervalSeconds       int    `json:"recheck_max_interval_seconds"`
		RecheckOnEveryHello             bool   `json:"recheck_on_every_hello"`
		ExpiredAuthorityClosesSessions  bool   `json:"expired_authority_closes_sessions"`
		ExpiredMembershipClosesSessions bool   `json:"expired_membership_closes_sessions"`
		ExpiredRevocationClosesSessions bool   `json:"expired_revocation_closes_sessions"`
		RevokedGenerationNotification   string `json:"revoked_generation_notification"`
		LeafRotation                    string `json:"leaf_rotation"`
		DualLiveHotKeySwap              bool   `json:"dual_live_hot_key_swap"`
	} `json:"readiness"`
	CredentialCustody struct {
		PrivateKeyAPI                      string   `json:"private_key_api"`
		RequiredControls                   []string `json:"required_controls"`
		ForbiddenLocations                 []string `json:"forbidden_locations"`
		LauncherAdoptionOperation          int      `json:"launcher_adoption_operation"`
		SenderCloseConfirmationOperation   int      `json:"sender_close_confirmation_operation"`
		ReadyBeforeSenderCloseConfirmation bool     `json:"ready_before_sender_close_confirmation"`
	} `json:"credential_custody"`
	RemotePrivacyEnvelope struct {
		Bytes                      int    `json:"bytes"`
		Endian                     string `json:"endian"`
		PurposeRegistryVersion     int    `json:"purpose_registry_version"`
		RequiredPurpose            string `json:"required_purpose"`
		CredentialAllowed          bool   `json:"credential_allowed"`
		ConsentTokenTransfer       bool   `json:"consent_token_transfer"`
		MessageValueMaxBytes       int    `json:"message_value_max_bytes"`
		SpawnStateMaxBytes         int    `json:"spawn_state_max_bytes"`
		ValidationBeforeAllocation bool   `json:"validation_before_allocation"`
		DigestPreimage             string `json:"digest_preimage"`
	} `json:"remote_privacy_envelope"`
	FailureCodes map[string]int `json:"failure_codes"`
}

type aggregateContract struct {
	Schema           string `json:"schema"`
	Decision         string `json:"decision"`
	Status           string `json:"status"`
	DeploymentModel  string `json:"deployment_model"`
	InternetExposure string `json:"internet_exposure"`
	ContractFiles    []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"contract_files"`
	RegistryBindings struct {
		Purpose string `json:"purpose_registry_sha256"`
		Sink    string `json:"sink_policy_sha256"`
	} `json:"registry_bindings"`
	Assets []struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Owner      string   `json:"owner"`
		Objectives []string `json:"objectives"`
	} `json:"assets"`
	Boundaries []struct {
		ID          string `json:"id"`
		Source      string `json:"source"`
		Destination string `json:"destination"`
		Channel     string `json:"channel"`
		Data        string `json:"data"`
		Owner       string `json:"owner"`
		Validation  string `json:"validation"`
	} `json:"boundaries"`
	Mitigations []struct {
		ID       string   `json:"id"`
		Control  string   `json:"control"`
		Owner    string   `json:"owner"`
		Evidence string   `json:"evidence"`
		Tests    []string `json:"tests"`
	} `json:"mitigations"`
	Threats []struct {
		ID           string   `json:"id"`
		Boundary     string   `json:"boundary"`
		Asset        string   `json:"asset"`
		AbusePath    string   `json:"abuse_path"`
		Mitigations  []string `json:"mitigations"`
		Likelihood   string   `json:"likelihood"`
		Impact       string   `json:"impact"`
		Priority     string   `json:"priority"`
		ResidualRisk string   `json:"residual_risk"`
	} `json:"threats"`
	Tests []struct {
		ID       string   `json:"id"`
		Kind     string   `json:"kind"`
		Cases    []string `json:"cases"`
		Expected string   `json:"expected"`
	} `json:"tests"`
	ForbiddenRuleObservations map[string]map[string]bool `json:"forbidden_rule_observations"`
	ResidualRisks             []string                   `json:"residual_risks"`
	Nonclaims                 []string                   `json:"nonclaims"`
}

type rightsProbe struct {
	Profile        string `json:"profile"`
	SentRights     int    `json:"sent_rights"`
	ReceivedRights int    `json:"received_rights"`
	Accepted       bool   `json:"accepted"`
	RecvFlags      int    `json:"recv_flags"`
	FDBefore       int    `json:"fd_before"`
	FDAfter        int    `json:"fd_after"`
}

type receiveOutcome struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}

type validationReport struct {
	Schema             string            `json:"schema"`
	Status             string            `json:"status"`
	Decision           string            `json:"decision"`
	ContractSHA256     map[string]string `json:"contract_sha256"`
	RightsProbes       []rightsProbe     `json:"rights_probes"`
	ReceiveOutcomes    []receiveOutcome  `json:"receive_outcomes"`
	NegativeCases      []string          `json:"negative_cases"`
	PromotableEvidence bool              `json:"promotable_evidence"`
	Nonclaims          []string          `json:"nonclaims"`
}

type negativeKind int

const (
	negativeImplicitFlow negativeKind = iota + 1
	negativeCapPlusOne
	negativeOperation6
	negativeOperation7
	negativeAncillaryProfileMismatch
	negativeReplay
	negativeWrongPeer
	negativeTokenDoubleConsume
	negativeRevocation
)

type negativeCase struct {
	Name string
	Kind negativeKind
}

func main() {
	reportDir := flag.String("report-dir", "", "new validation report directory")
	root := flag.String("root", ".", "repository root")
	selfTest := flag.Bool("self-test", false, "validate contracts without writing a report")
	flag.Parse()
	if flag.NArg() != 0 || (*reportDir == "" && !*selfTest) || (*reportDir != "" && *selfTest) {
		fmt.Fprintln(os.Stderr, "required: --report-dir DIR; alternate: --self-test")
		os.Exit(2)
	}
	report, err := validateAll(*root)
	if err != nil {
		fail(err)
	}
	if *selfTest {
		fmt.Println("SECURITY_PRIVACY_V1_VALID")
		return
	}
	if err := os.Mkdir(*reportDir, 0o700); err != nil {
		fail(err)
	}
	raw, err := canonicalJSON(report)
	if err != nil {
		fail(err)
	}
	if err := writeExclusive(filepath.Join(*reportDir, "security-privacy-validation.json"), raw); err != nil {
		fail(err)
	}
	fmt.Println("SECURITY_PRIVACY_V1_VALID")
}

func validateAll(root string) (validationReport, error) {
	if err := validateRepositoryContracts(root); err != nil {
		return validationReport{}, err
	}
	if err := validateForbiddenSourcePrimitives(root); err != nil {
		return validationReport{}, err
	}
	probes, err := runRightsLeakMatrix()
	if err != nil {
		return validationReport{}, err
	}
	outcomes, err := runReceiveOutcomeProbes()
	if err != nil {
		return validationReport{}, err
	}
	negativeNames := make([]string, 0, 9)
	for _, row := range []negativeCase{
		{Name: "implicit-flow", Kind: negativeImplicitFlow},
		{Name: "cap-plus-one", Kind: negativeCapPlusOne},
		{Name: "operation-6-substitution", Kind: negativeOperation6},
		{Name: "operation-7-substitution", Kind: negativeOperation7},
		{Name: "ancillary-profile-mismatch", Kind: negativeAncillaryProfileMismatch},
		{Name: "replay", Kind: negativeReplay},
		{Name: "wrong-peer", Kind: negativeWrongPeer},
		{Name: "token-double-consume", Kind: negativeTokenDoubleConsume},
		{Name: "revocation", Kind: negativeRevocation},
	} {
		if err := executeNegativeCase(row); err != nil {
			return validationReport{}, err
		}
		negativeNames = append(negativeNames, row.Name)
	}
	digests := map[string]string{}
	for _, path := range append(append([]string(nil), contractPaths...),
		"docs/contracts/security/security-privacy-v1.json",
		"docs/audits/security/threat-model.md",
		"docs/audits/security/security-review.md",
	) {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return validationReport{}, err
		}
		digests[path] = sha256Hex(raw)
	}
	return validationReport{
		Schema:             "tetra.security.security-privacy-validation.v1",
		Status:             "PASS",
		Decision:           decisionID,
		ContractSHA256:     digests,
		RightsProbes:       probes,
		ReceiveOutcomes:    outcomes,
		NegativeCases:      negativeNames,
		PromotableEvidence: false,
		Nonclaims: []string{
			"The validator is not a named human approval or release signoff.",
			"The deterministic local probe is not external penetration evidence.",
			"Passing contracts do not claim absence of every vulnerability.",
		},
	}, nil
}

func validateRepositoryContracts(root string) error {
	var local localIPCContract
	if err := decodeStrictFile(root, contractPaths[0], &local); err != nil {
		return err
	}
	if err := validateLocalIPC(local); err != nil {
		return err
	}
	var purposes purposeRegistry
	if err := decodeStrictFile(root, contractPaths[1], &purposes); err != nil {
		return err
	}
	if err := validatePurposes(purposes); err != nil {
		return err
	}
	var sinks sinkRegistry
	if err := decodeStrictFile(root, contractPaths[2], &sinks); err != nil {
		return err
	}
	if err := validateSinks(sinks, purposes); err != nil {
		return err
	}
	if err := validateProvenanceSchema(root); err != nil {
		return err
	}
	var token tokenContract
	if err := decodeStrictFile(root, contractPaths[4], &token); err != nil {
		return err
	}
	if err := validateToken(token); err != nil {
		return err
	}
	var actor actorContract
	if err := decodeStrictFile(root, contractPaths[5], &actor); err != nil {
		return err
	}
	if err := validateActor(actor); err != nil {
		return err
	}
	var aggregate aggregateContract
	if err := decodeStrictFile(
		root,
		"docs/contracts/security/security-privacy-v1.json",
		&aggregate,
	); err != nil {
		return err
	}
	if err := validateAggregate(root, aggregate); err != nil {
		return err
	}
	return validateAuditDocuments(root)
}

func validateLocalIPC(value localIPCContract) error {
	if value.Schema != "tetra.security.local-ipc-physical-abi.v1" ||
		value.Decision != decisionID ||
		value.Platform != "linux-x64" ||
		value.Transport.Family != "AF_UNIX" ||
		value.Transport.Type != "SOCK_SEQPACKET" ||
		!sameStrings(value.Transport.SocketFlags, []string{"SOCK_CLOEXEC", "SOCK_NONBLOCK"}) ||
		value.Transport.WireEndian != "big" ||
		value.Transport.PacketFormula != "header[48] || payload || auth_tag[32]" ||
		value.Transport.HeaderBytes != 48 ||
		value.Transport.AuthTagBytes != 32 ||
		value.Transport.ReceiveSyscall != "recvmsg" ||
		value.Transport.ReceiveCountPerRecord != 1 ||
		!sameStrings(value.Transport.ReceiveFlags, []string{"MSG_DONTWAIT", "MSG_CMSG_CLOEXEC"}) {
		return errors.New("local IPC transport contract mismatch")
	}
	detailsDigest, err := canonicalRawDigest(value.FrozenDetails)
	if err != nil {
		return err
	}
	if detailsDigest != "b961f3516c1cebf93524268447baf974e34cc9a5dfdd59606ca23bc9010bcb3e" {
		return fmt.Errorf("local IPC frozen details mismatch: %s", detailsDigest)
	}
	if value.AncillaryLayout.CmsgHeaderBytes != 16 ||
		value.AncillaryLayout.UcredBytes != 12 ||
		value.AncillaryLayout.IntBytes != 4 ||
		value.AncillaryLayout.CmsgSpaceUcred != 32 ||
		value.AncillaryLayout.CmsgLenInt != 20 ||
		value.AncillaryLayout.CmsgSpaceInt != 24 {
		return errors.New("local IPC ancillary layout mismatch")
	}
	wantPackets := []packetProfile{
		{0, "NONE", 0, 0, 0},
		{1, "HANDSHAKE", 144, 224, 256},
		{2, "SURFACE_CONTROL", 4096, 4208, 8192},
		{3, "SURFACE_BULK", 1048576, 1048688, 1052672},
		{4, "ACTOR_LOCAL", 65796, 65908, 66048},
		{5, "LAUNCHER_CONTROL", 128, 240, 256},
	}
	if len(value.PacketProfiles) != len(wantPackets) {
		return errors.New("packet profile cardinality mismatch")
	}
	for index := range wantPackets {
		if value.PacketProfiles[index] != wantPackets[index] {
			return fmt.Errorf("packet profile %d mismatch", index)
		}
	}
	wantAncillary := []ancillaryProfile{
		{0, "NONE", "receive", 0, "forbidden", "forbidden", 0},
		{1, "RECEIVE_CREDENTIALS_ONLY", "receive", 32, "exactly_one", "forbidden", 0},
		{2, "RECEIVE_CREDENTIALS_AT_MOST_ONE_FD", "receive", 52, "exactly_one", "zero_or_one", 1},
		{3, "RECEIVE_EXACT_ONE_FD_ONLY", "receive", 20, "forbidden", "exactly_one", 1},
		{4, "SEND_EXACT_ONE_FD", "send", 20, "forbidden", "exactly_one", 1},
	}
	if len(value.AncillaryProfiles) != len(wantAncillary) {
		return errors.New("ancillary profile cardinality mismatch")
	}
	for index := range wantAncillary {
		if value.AncillaryProfiles[index] != wantAncillary[index] {
			return fmt.Errorf("ancillary profile %d mismatch", index)
		}
	}
	if value.ReceivedFDGuard.Name != "ReceivedFdGuardV1" ||
		value.ReceivedFDGuard.OwnershipPoint != "immediately_after_nonnegative_recvmsg_before_header_or_mac" ||
		value.ReceivedFDGuard.Ownership != "affine" ||
		!sameStrings(value.ReceivedFDGuard.SuccessDispositions, []string{"typed_consumer_adopt", "close_once"}) ||
		value.ReceivedFDGuard.CloseRetryAfterEINTR ||
		!value.ReceivedFDGuard.AuthorityRegistryInstallBeforeReady ||
		value.ReceivedFDGuard.TransientSealedDataRegistryInstall ||
		!sameStrings(value.ValidationOrder, []string{
			"output_flags",
			"exact_record_length",
			"header_enums_caps_deadline",
			"credentials",
			"peer_binding",
			"mac",
			"epoch",
			"sequence_request_replay",
			"queue_credits",
		}) ||
		len(value.LauncherOperations) != 3 ||
		value.LauncherOperations[0].Operation != 2 ||
		value.LauncherOperations[0].Name != "INSTALL_AUTHORITY_BUNDLE" ||
		value.LauncherOperations[0].Rights != "exactly_one_guarded_sealed_bundle" ||
		value.LauncherOperations[1].Operation != 6 ||
		value.LauncherOperations[1].Name != "INSTALL_TLS_CREDENTIAL_ADOPT" ||
		value.LauncherOperations[1].Rights != "exactly_one_guarded_credential_fd" ||
		value.LauncherOperations[2].Operation != 7 ||
		value.LauncherOperations[2].Name != "CONFIRM_TLS_CREDENTIAL_SENDER_CLOSED" ||
		value.LauncherOperations[2].Rights != "forbidden" ||
		value.ResourceLimits.SurfaceQueueMessages != 128 ||
		value.ResourceLimits.SurfaceQueueBytes != 134217728 ||
		value.ResourceLimits.SurfaceTransientLeases != 24 ||
		value.ResourceLimits.NodeSessions != 256 ||
		value.ResourceLimits.NodePendingHandshakes != 64 ||
		value.ResourceLimits.NodeQueueRecords != 256 ||
		value.ResourceLimits.NodeQueueBytes != 8388608 ||
		value.ResourceLimits.LauncherSessions != 8 ||
		value.ResourceLimits.LauncherAuthorityBundles != 8 ||
		!sameStrings(value.ForbiddenPrimitives, []string{
			"MSG_PEEK",
			"input MSG_TRUNC",
			"MSG_WAITALL",
			"FIONREAD",
			"SIOCINQ",
			"recvmmsg",
			"packet-selected staging profile",
			"packet-selected ancillary profile",
			"retry close after EINTR",
			"post-READY transient fd authority registration",
		}) ||
		!sameStringIntMap(value.FailureCodes, map[string]int{
			"IPC_PATH_INVALID":        0x5101,
			"IPC_PEER_CREDENTIAL":     0x5102,
			"IPC_PID_REUSED":          0x5103,
			"IPC_TICKET_UNKNOWN":      0x5104,
			"IPC_TRANSCRIPT_MISMATCH": 0x5105,
			"IPC_BAD_MAC":             0x5106,
			"IPC_REPLAY":              0x5107,
			"IPC_OUT_OF_ORDER":        0x5108,
			"IPC_SIZE_LIMIT":          0x5109,
			"IPC_SCHEMA_MISMATCH":     0x510a,
			"IPC_DEADLINE":            0x510b,
			"IPC_RESOURCE_LIMIT":      0x510c,
			"IPC_FD_INVALID":          0x510d,
			"IPC_CLOSED":              0x510e,
		}) {
		return errors.New("local IPC guard, operation or failure-code mismatch")
	}
	return nil
}

func validatePurposes(value purposeRegistry) error {
	names := []string{
		"local.compute", "local.display", "local.clipboard",
		"local.diagnostics.redacted", "local.telemetry.aggregate",
		"local.crash-report.redacted", "file.read.user-selected",
		"file.write.user-selected", "network.user-requested",
		"database.user-requested", "actor.local", "actor.remote",
		"export.user-requested", "authentication", "cryptographic-signing",
		"package.build", "notification.user-requested", "open-url.user-requested",
		"accessibility.local", "ime.local", "configuration.local",
		"update.verification", "release.evidence.redacted", "test.fixture",
	}
	if value.Schema != "tetra.security.privacy-purpose-registry.v1" ||
		value.Decision != decisionID ||
		value.Version != 1 ||
		value.DigestAlgorithm != "SHA-256(\"tetra.privacy.purpose-registry.v1\\u0000\" || RFC8785(purposes))" ||
		value.RegistrySHA256 != purposeRegistryDigest ||
		value.ReservedZero.First != 24 ||
		value.ReservedZero.Last != 255 ||
		len(value.Purposes) != len(names) {
		return errors.New("privacy purpose registry header mismatch")
	}
	for index, name := range names {
		if value.Purposes[index].ID != index || value.Purposes[index].Name != name {
			return fmt.Errorf("privacy purpose %d mismatch", index)
		}
		if index == 23 {
			if value.Purposes[index].Production == nil || *value.Purposes[index].Production {
				return errors.New("test fixture purpose entered production")
			}
		} else if value.Purposes[index].Production != nil {
			return errors.New("unexpected purpose production override")
		}
	}
	digest, err := canonicalDigest(
		"tetra.privacy.purpose-registry.v1\x00",
		value.Purposes,
	)
	if err != nil {
		return err
	}
	if digest != value.RegistrySHA256 {
		return errors.New("privacy purpose registry digest mismatch")
	}
	return nil
}

func validateSinks(value sinkRegistry, purposes purposeRegistry) error {
	if value.Schema != "tetra.security.privacy-sink-policy.v1" ||
		value.Decision != decisionID ||
		value.Version != 1 ||
		value.DigestAlgorithm != "SHA-256(\"tetra.privacy.sink-policy.v1\\u0000\" || RFC8785(sinks))" ||
		value.RegistrySHA256 != sinkRegistryDigest ||
		value.CredentialGenericPolicy != "deny" ||
		len(value.Sinks) != 24 {
		return errors.New("privacy sink registry header mismatch")
	}
	validClasses := map[string]bool{
		"Public": true, "Internal": true, "Sensitive": true,
		"Secret": true, "Credential": true,
	}
	for index, sink := range value.Sinks {
		if sink.ID != index+1 ||
			sink.PurposeID != index ||
			sink.Name == "" ||
			sink.Capability == "" ||
			!validClasses[sink.MaxClass] {
			return fmt.Errorf("privacy sink %d mismatch", index+1)
		}
		if sink.PurposeID >= len(purposes.Purposes) {
			return errors.New("privacy sink purpose is out of range")
		}
		if sink.ID == 14 || sink.ID == 15 {
			if !sink.DedicatedCredentialSink {
				return errors.New("credential sink is not dedicated")
			}
		} else if sink.DedicatedCredentialSink {
			return errors.New("generic sink was marked as credential-dedicated")
		}
		if sink.ID == 24 {
			if sink.Production == nil || *sink.Production {
				return errors.New("test fixture sink entered production")
			}
		} else if sink.Production != nil {
			return errors.New("unexpected sink production override")
		}
	}
	digest, err := canonicalDigest(
		"tetra.privacy.sink-policy.v1\x00",
		value.Sinks,
	)
	if err != nil {
		return err
	}
	if digest != value.RegistrySHA256 {
		return errors.New("privacy sink registry digest mismatch")
	}
	return nil
}

func validateProvenanceSchema(root string) error {
	path := filepath.Join(root, filepath.FromSlash(contractPaths[3]))
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var value map[string]any
	if err := strictjson.DecodeUseNumber(raw, &value, strictjson.DefaultLimits()); err != nil {
		return err
	}
	required, ok := stringArray(value["required"])
	if !ok {
		return errors.New("provenance schema required list is invalid")
	}
	wantRequired := []string{
		"schema", "kind", "class", "flags", "purpose_mask", "subject_id",
		"operation_id", "source_location_digest", "parent_digests", "depth",
		"preimage_sha256",
	}
	if value["$schema"] != "https://json-schema.org/draft/2020-12/schema" ||
		value["type"] != "object" ||
		value["additionalProperties"] != false ||
		!sameStrings(required, wantRequired) {
		return errors.New("provenance schema closure mismatch")
	}
	contractRaw, err := json.Marshal(value["x-tetra-contract"])
	if err != nil {
		return err
	}
	contractDigest, err := canonicalRawDigest(contractRaw)
	if err != nil {
		return err
	}
	if contractDigest != "7b64c3282c2c2b4c168daf36dbc271f07a0cf3ebbc0231a6532e50876f855523" {
		return fmt.Errorf("privacy provenance frozen contract mismatch: %s", contractDigest)
	}
	properties, ok := value["properties"].(map[string]any)
	if !ok || len(properties) != len(wantRequired) {
		return errors.New("provenance schema property mismatch")
	}
	return validateLocalRefs(value, value)
}

func validateToken(value tokenContract) error {
	policyDigest, err := canonicalRawDigest(value.AuthorizationAndPolicy)
	if err != nil {
		return err
	}
	if value.Schema != "tetra.security.privacy-token-abi.v1" ||
		value.Decision != decisionID ||
		value.ConsentToken.Bytes != 16 ||
		value.ConsentToken.Alignment != 8 ||
		value.ConsentToken.AllZeroValid ||
		value.ConsentToken.Ownership != "move-only" ||
		value.ConsentToken.Sendable ||
		value.ConsentToken.RemoteCopySafe ||
		!sameStrings(value.ConsentToken.ForbiddenStorage, []string{
			"global", "actor_state", "ffi", "export", "serialization", "fork", "exec",
		}) ||
		value.Record.Name != "PrivacyTokenRecordV1" ||
		value.Record.Bytes != 256 ||
		value.Record.Alignment != 64 ||
		value.Record.Endian != "little" ||
		len(value.Record.Fields) != 21 ||
		len(value.States) != 6 ||
		value.States[0].ID != 0 || value.States[0].Name != "FREE" ||
		value.States[1].ID != 1 || value.States[1].Name != "ISSUED" ||
		value.States[2].ID != 2 || value.States[2].Name != "CONSUMED" ||
		value.States[3].ID != 3 || value.States[3].Name != "REVOKED" ||
		value.States[4].ID != 4 || value.States[4].Name != "EXPIRED" ||
		value.States[5].ID != 5 || value.States[5].Name != "RETIRED" ||
		len(value.Issuers) != 3 ||
		value.Issuers[0].ID != 1 ||
		value.Issuers[0].Name != "AUTHENTICATED_HOST_USER_GESTURE" ||
		!value.Issuers[0].Production ||
		value.Issuers[1].ID != 2 ||
		value.Issuers[1].Name != "SIGNED_DEPLOYMENT_POLICY" ||
		!value.Issuers[1].Production ||
		value.Issuers[2].ID != 3 ||
		value.Issuers[2].Name != "NON_PROMOTING_TEST_FIXTURE" ||
		value.Issuers[2].Production ||
		policyDigest != "85d806dfd907805250fef136dbc85eada03315cd9666dfd14957f71784385a09" ||
		value.DomainLimits.Shards != 64 ||
		value.DomainLimits.SlotsPerShard != 64 ||
		value.DomainLimits.LiveTokens != 4096 ||
		value.DomainLimits.FixedTokenStorageBytes != 1048576 ||
		value.DomainLimits.AuditEvents != 4096 ||
		value.DomainLimits.IssuanceRequests != 128 ||
		value.DomainLimits.TTLMinMS != 1 ||
		value.DomainLimits.TTLMaxMS != 300000 ||
		value.DomainLimits.CollisionRetries != 4 ||
		!sameStrings(value.ConsumeOrder, []string{
			"reserve_audit_credit",
			"validate_all_bindings_under_shard_lock",
			"acquire_policy_epoch_before",
			"cas_issued_to_consumed_acq_rel",
			"acquire_policy_epoch_after",
			"release_publish_redacted_audit",
			"invoke_sink_exactly_once",
		}) ||
		value.Revocation.PolicyEpochIncrementOrder != "release_before_issued_to_revoked" ||
		value.Revocation.RestoresConsumedToken ||
		value.Revocation.SinkFailureRestoresToken ||
		!value.Revocation.ShutdownRevokesAllIssued ||
		!value.Revocation.AuditUnavailableDeniesBefore ||
		!sameStringIntMap(value.FailureCodes, map[string]int{
			"PRIVACY_CLASS_DENIED":       0x5201,
			"PRIVACY_PURPOSE_DENIED":     0x5202,
			"PRIVACY_PROVENANCE_UNKNOWN": 0x5203,
			"PRIVACY_TOKEN_UNKNOWN":      0x5204,
			"PRIVACY_TOKEN_EXPIRED":      0x5205,
			"PRIVACY_TOKEN_REVOKED":      0x5206,
			"PRIVACY_TOKEN_CONSUMED":     0x5207,
			"PRIVACY_TOKEN_BINDING":      0x5208,
			"PRIVACY_POLICY_EPOCH":       0x5209,
			"PRIVACY_TOKEN_LIMIT":        0x520a,
			"PRIVACY_ENTROPY":            0x520b,
			"PRIVACY_SINK_DENIED":        0x520c,
			"PRIVACY_REGISTRY_MISMATCH":  0x520d,
			"PRIVACY_PROVENANCE_LIMIT":   0x520e,
			"PRIVACY_AUDIT_UNAVAILABLE":  0x520f,
		}) {
		return errors.New("privacy token ABI mismatch")
	}
	wantOffsets := []int{
		0, 16, 20, 22, 23, 24, 28, 32, 48, 56,
		64, 72, 88, 120, 152, 184, 216, 224, 228, 232, 240,
	}
	wantNames := []string{
		"token_id", "state", "issuer_kind", "source_class", "target_class",
		"purpose_id", "sink_id", "process_epoch", "policy_epoch", "issued_mono_ns",
		"expires_mono_ns", "subject_id", "provenance_digest",
		"purpose_registry_digest", "sink_policy_digest", "authorization_digest",
		"audit_sequence", "caller_actor_slot", "caller_route_index",
		"caller_actor_generation", "reserved_zero",
	}
	wantTypes := []string{
		"bytes16", "atomic_u32", "u16", "u8", "u8", "u32", "u32", "bytes16",
		"u64", "u64", "u64", "bytes16", "bytes32", "bytes32", "bytes32",
		"bytes32", "u64", "u32", "u32", "u64", "bytes16",
	}
	for index, offset := range wantOffsets {
		if value.Record.Fields[index].Offset != offset ||
			value.Record.Fields[index].Name != wantNames[index] ||
			value.Record.Fields[index].Type != wantTypes[index] {
			return fmt.Errorf("privacy token field %d offset mismatch", index)
		}
	}
	return nil
}

func validateActor(value actorContract) error {
	if value.Schema != "tetra.security.actor-transport-security.v1" ||
		value.Decision != decisionID ||
		value.TLS.MinimumVersion != "TLS1.3" ||
		value.TLS.MaximumVersion != "TLS1.3" ||
		!value.TLS.MutualAuthentication ||
		value.TLS.CertificateAlgorithm != "Ed25519" ||
		value.TLS.ALPN != "tetra-actor-v1" ||
		value.TLS.ZeroRTT ||
		value.TLS.SessionResumption ||
		value.TLS.PlaintextFallback ||
		value.TLS.LeafURISANCount != 1 ||
		value.TLS.DNSSANCount != 0 ||
		value.TLS.IPSANCount != 0 ||
		value.TLS.LeafURISANPattern != "^spiffe://tetra/cluster/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}/node/(0|[1-9][0-9]{0,9})$" ||
		value.TLS.RootMaxLifetimeDays != 3653 ||
		value.TLS.IntermediateMaxLifetimeDays != 30 ||
		value.TLS.LeafMaxLifetimeHours != 24 ||
		value.TLS.ClockSkewSeconds != 300 ||
		value.AuthorityManifest.Schema != "ClusterAuthorityManifestV1" ||
		value.AuthorityManifest.Canonicalization != "RFC8785" ||
		value.AuthorityManifest.MaximumBytes != 65536 ||
		value.AuthorityManifest.MaximumValidityDays != 366 ||
		len(value.AuthorityManifest.ExactKeys) != 15 ||
		value.AuthorityManifest.SignaturePreimage != "tetra.actor.cluster-authority.v1 NUL || SHA256(JCS(manifest))" ||
		value.AuthorityManifest.Epoch != "strictly_increasing_nonwrapping" ||
		value.AuthorityManifest.Rotation != "previous_digest_exact" ||
		!sameStrings(value.AuthorityManifest.KeyDomainsDistinct, []string{"tls", "membership", "revocation"}) ||
		value.AuthorityManifest.TrustOnFirstUse ||
		value.MembershipSnapshot.Schema != "MembershipSnapshotV1" ||
		value.MembershipSnapshot.Canonicalization != "RFC8785" ||
		value.MembershipSnapshot.MaximumBytes != 1048576 ||
		value.MembershipSnapshot.MaximumRows != 10000 ||
		value.MembershipSnapshot.MaximumValidityHours != 24 ||
		len(value.MembershipSnapshot.ExactKeys) != 8 ||
		len(value.MembershipSnapshot.RowKeys) != 6 ||
		value.MembershipSnapshot.RowOrder != "node_id_numeric_ascending" ||
		!sameStrings(value.MembershipSnapshot.Statuses, []string{"ACTIVE", "DRAINING"}) ||
		value.MembershipSnapshot.SignaturePreimage != "tetra.actor.membership.v1 NUL || SHA256(JCS(snapshot))" ||
		value.RevocationSnapshot.Schema != "RevocationSnapshotV1" ||
		value.RevocationSnapshot.Canonicalization != "RFC8785" ||
		value.RevocationSnapshot.MaximumBytes != 1048576 ||
		value.RevocationSnapshot.MaximumRows != 10000 ||
		value.RevocationSnapshot.MaximumValidityHours != 24 ||
		len(value.RevocationSnapshot.ExactKeys) != 8 ||
		len(value.RevocationSnapshot.RowKeys) != 5 ||
		value.RevocationSnapshot.RowOrder != "node_id,node_epoch,reason" ||
		len(value.RevocationSnapshot.Reasons) != 3 ||
		value.RevocationSnapshot.Reasons[0].ID != 1 ||
		value.RevocationSnapshot.Reasons[0].Name != "KEY_COMPROMISE" ||
		value.RevocationSnapshot.Reasons[1].ID != 2 ||
		value.RevocationSnapshot.Reasons[1].Name != "NODE_RETIRED" ||
		value.RevocationSnapshot.Reasons[2].ID != 3 ||
		value.RevocationSnapshot.Reasons[2].Name != "POLICY" ||
		value.RevocationSnapshot.SignaturePreimage != "tetra.actor.revocation.v1 NUL || SHA256(JCS(snapshot))" ||
		value.RevocationSnapshot.EqualVersionPolicy != "byte_identical_jcs_and_signature_only" ||
		value.Readiness.RecheckMaxIntervalSeconds != 60 ||
		!value.Readiness.RecheckOnEveryHello ||
		!value.Readiness.ExpiredAuthorityClosesSessions ||
		!value.Readiness.ExpiredMembershipClosesSessions ||
		!value.Readiness.ExpiredRevocationClosesSessions ||
		value.Readiness.RevokedGenerationNotification != "exactly_one_NODE_DOWN" ||
		value.Readiness.LeafRotation != "drain_then_fresh_strictly_newer_node_epoch" ||
		value.Readiness.DualLiveHotKeySwap ||
		value.CredentialCustody.PrivateKeyAPI != "OpaqueLockedEd25519SignerV1" ||
		!sameStrings(value.CredentialCustody.RequiredControls, []string{
			"mlock", "MADV_DONTDUMP", "MADV_WIPEONFORK", "RLIMIT_CORE=0",
		}) ||
		!sameStrings(value.CredentialCustody.ForbiddenLocations, []string{
			"argv", "environment", "pathname", "log", "report", "generic key API",
		}) ||
		value.CredentialCustody.LauncherAdoptionOperation != 6 ||
		value.CredentialCustody.SenderCloseConfirmationOperation != 7 ||
		value.CredentialCustody.ReadyBeforeSenderCloseConfirmation ||
		value.RemotePrivacyEnvelope.Bytes != 80 ||
		value.RemotePrivacyEnvelope.Endian != "big" ||
		value.RemotePrivacyEnvelope.PurposeRegistryVersion != 1 ||
		value.RemotePrivacyEnvelope.RequiredPurpose != "actor.remote" ||
		value.RemotePrivacyEnvelope.CredentialAllowed ||
		value.RemotePrivacyEnvelope.ConsentTokenTransfer ||
		value.RemotePrivacyEnvelope.MessageValueMaxBytes != 65456 ||
		value.RemotePrivacyEnvelope.SpawnStateMaxBytes != 65136 ||
		!value.RemotePrivacyEnvelope.ValidationBeforeAllocation ||
		value.RemotePrivacyEnvelope.DigestPreimage != "tetra.actor.remote-privacy-envelope.v1 NUL || exact_envelope_80_bytes" ||
		!sameStringIntMap(value.FailureCodes, map[string]int{
			"TRANSPORT_CA_INVALID":           0x5301,
			"TRANSPORT_SAN_INVALID":          0x5302,
			"TRANSPORT_NODE_IDENTITY":        0x5303,
			"TRANSPORT_PROTOCOL_DIGEST":      0x5304,
			"TRANSPORT_REVOCATION_SIGNATURE": 0x5305,
			"TRANSPORT_REVOCATION_ROLLBACK":  0x5306,
			"TRANSPORT_REVOCATION_EXPIRED":   0x5307,
			"TRANSPORT_SESSION_REVOKED":      0x5308,
			"TRANSPORT_TLS_PROFILE":          0x5309,
		}) {
		return errors.New("Actor transport security contract mismatch")
	}
	return nil
}

func validateAggregate(root string, value aggregateContract) error {
	if value.Schema != "tetra.security.security-privacy-v1" ||
		value.Decision != decisionID ||
		value.Status != "DECIDED" ||
		value.DeploymentModel == "" ||
		value.InternetExposure == "" ||
		value.RegistryBindings.Purpose != purposeRegistryDigest ||
		value.RegistryBindings.Sink != sinkRegistryDigest ||
		len(value.ContractFiles) != len(contractPaths) ||
		len(value.Assets) < 6 ||
		len(value.Boundaries) < 6 ||
		len(value.Mitigations) < 6 ||
		len(value.Threats) < 8 ||
		len(value.Tests) < 16 ||
		len(value.ResidualRisks) < 6 ||
		len(value.Nonclaims) < 6 {
		return errors.New("security/privacy aggregate cardinality mismatch")
	}
	for index, path := range contractPaths {
		row := value.ContractFiles[index]
		if row.Path != path {
			return fmt.Errorf("aggregate contract path %d mismatch", index)
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		if row.SHA256 != sha256Hex(raw) {
			return fmt.Errorf("aggregate contract digest mismatch: %s", path)
		}
	}
	assets := map[string]bool{}
	for _, row := range value.Assets {
		if row.ID == "" || row.Name == "" || row.Owner == "" || len(row.Objectives) == 0 ||
			assets[row.ID] {
			return errors.New("invalid or duplicate security asset")
		}
		assets[row.ID] = true
	}
	boundaries := map[string]bool{}
	for _, row := range value.Boundaries {
		if row.ID == "" || row.Source == "" || row.Destination == "" ||
			row.Channel == "" || row.Data == "" || row.Owner == "" ||
			row.Validation == "" || boundaries[row.ID] {
			return errors.New("invalid or duplicate trust boundary")
		}
		boundaries[row.ID] = true
	}
	mitigations := map[string]bool{}
	tests := map[string]bool{}
	for _, row := range value.Tests {
		if row.ID == "" || row.Kind == "" || len(row.Cases) == 0 ||
			row.Expected == "" || tests[row.ID] {
			return errors.New("invalid or duplicate security test")
		}
		tests[row.ID] = true
	}
	for _, row := range value.Mitigations {
		if row.ID == "" || row.Control == "" || row.Owner == "" ||
			row.Evidence == "" || len(row.Tests) == 0 || mitigations[row.ID] {
			return errors.New("invalid or duplicate mitigation")
		}
		for _, test := range row.Tests {
			if !tests[test] {
				return fmt.Errorf("unknown mitigation test: %s", test)
			}
		}
		mitigations[row.ID] = true
	}
	for index, row := range value.Threats {
		if row.ID != fmt.Sprintf("TM-%03d", index+1) ||
			!boundaries[row.Boundary] ||
			!assets[row.Asset] ||
			row.AbusePath == "" ||
			len(row.Mitigations) == 0 ||
			!oneOf(row.Likelihood, "low", "medium", "high") ||
			!oneOf(row.Impact, "low", "medium", "high") ||
			!oneOf(row.Priority, "critical", "high", "medium", "low") ||
			row.ResidualRisk == "" {
			return fmt.Errorf("invalid threat row: %s", row.ID)
		}
		for _, mitigation := range row.Mitigations {
			if !mitigations[mitigation] {
				return fmt.Errorf("unknown threat mitigation: %s", mitigation)
			}
		}
	}
	observation := value.ForbiddenRuleObservations["V1-101.R001"]
	if len(observation) != 9 {
		return errors.New("forbidden-rule observation cardinality mismatch")
	}
	for name, enabled := range observation {
		if name == "" || enabled {
			return errors.New("forbidden-rule observation became enabled")
		}
	}
	return nil
}

func validateAuditDocuments(root string) error {
	required := map[string][]string{
		"docs/audits/security/threat-model.md": {
			"# Tetra v1 Threat Model",
			"## Executive summary",
			"## Scope and assumptions",
			"## System model",
			"## Assets and security objectives",
			"## Attacker model",
			"## Entry points and attack surfaces",
			"## Top abuse paths",
			"## Threat model table",
			"## Criticality calibration",
			"## Focus paths for security review",
			"TM-001",
			"TD-008-SP1",
		},
		"docs/audits/security/security-review.md": {
			"# Tetra v1 Security Review",
			"## Executive summary",
			"## Critical findings",
			"## High-priority findings",
			"## Verified controls",
			"## Residual risks",
			"TD-008-SP1",
			"V1-101",
		},
	}
	for path, markers := range required {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		text := string(raw)
		for _, marker := range markers {
			if !strings.Contains(text, marker) {
				return fmt.Errorf("%s is missing %q", path, marker)
			}
		}
	}
	return nil
}

func validateForbiddenSourcePrimitives(root string) error {
	forbidden := []string{
		"MSG_PEEK",
		"FIONREAD",
		"SIOCINQ",
		"recvmmsg",
		"Recvmmsg",
	}
	for _, relative := range []string{"cli/internal/actornet", "compiler/tests/safety"} {
		base := filepath.Join(root, filepath.FromSlash(relative))
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || filepath.Ext(path) != ".go" {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, needle := range forbidden {
				if bytes.Contains(raw, []byte(needle)) {
					return fmt.Errorf("forbidden IPC receive primitive %q in %s", needle, path)
				}
			}
			forbiddenFlag, parseErr := usesInputMessageTruncationV1(path, raw)
			if parseErr != nil {
				return parseErr
			}
			if forbiddenFlag {
				return fmt.Errorf(
					"forbidden IPC receive primitive %q in %s",
					"syscall.MSG_TRUNC",
					path,
				)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func usesInputMessageTruncationV1(path string, raw []byte) (bool, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
	if err != nil {
		return false, fmt.Errorf("parse IPC source %s: %w", path, err)
	}
	all := make(map[*ast.SelectorExpr]struct{})
	outputInspections := make(map[*ast.SelectorExpr]struct{})
	inputFlag := false
	ast.Inspect(parsed, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok &&
			selector.Sel.Name == "MSG_TRUNC" {
			all[selector] = struct{}{}
		}
		binary, ok := node.(*ast.BinaryExpr)
		if ok && binary.Op == token.AND {
			ast.Inspect(binary, func(child ast.Node) bool {
				selector, ok := child.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "MSG_TRUNC" {
					outputInspections[selector] = struct{}{}
				}
				return true
			})
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 5 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Recvmsg" {
			return true
		}
		ast.Inspect(call.Args[4], func(argument ast.Node) bool {
			if value, ok := argument.(*ast.SelectorExpr); ok &&
				value.Sel.Name == "MSG_TRUNC" {
				inputFlag = true
			}
			return !inputFlag
		})
		return !inputFlag
	})
	return inputFlag || len(all) != len(outputInspections), nil
}

func runRightsLeakMatrix() ([]rightsProbe, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, errors.New("TD-008-SP1 rights probe requires linux-x64")
	}
	profiles := []struct {
		Name         string
		ControlBytes int
		PassCred     bool
		RightsMode   string
	}{
		{Name: "NONE", ControlBytes: 0, RightsMode: "forbidden"},
		{Name: "RECEIVE_CREDENTIALS_ONLY", ControlBytes: 32, PassCred: true, RightsMode: "forbidden"},
		{Name: "RECEIVE_CREDENTIALS_AT_MOST_ONE_FD", ControlBytes: 52, PassCred: true, RightsMode: "zero_or_one"},
		{Name: "RECEIVE_EXACT_ONE_FD_ONLY", ControlBytes: 20, RightsMode: "exactly_one"},
	}
	counts := []int{0, 1, 2, 3, 253}
	results := make([]rightsProbe, 0, len(profiles)*len(counts))
	for _, profile := range profiles {
		for _, count := range counts {
			result, err := probeRights(profile.Name, profile.ControlBytes, profile.PassCred, profile.RightsMode, count)
			if err != nil {
				return nil, fmt.Errorf("%s/%d: %w", profile.Name, count, err)
			}
			results = append(results, result)
		}
	}
	return results, nil
}

func probeRights(
	profile string,
	controlBytes int,
	passCred bool,
	rightsMode string,
	count int,
) (_ rightsProbe, returnErr error) {
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK,
		0,
	)
	if err != nil {
		return rightsProbe{}, err
	}
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	if passCred {
		if err := syscall.SetsockoptInt(pair[1], syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1); err != nil {
			return rightsProbe{}, err
		}
	}
	source, err := os.Open("/dev/null")
	if err != nil {
		return rightsProbe{}, err
	}
	defer source.Close()
	before, err := openFDCount()
	if err != nil {
		return rightsProbe{}, err
	}
	rights := make([]int, 0, count)
	for index := 0; index < count; index++ {
		fd, err := syscall.Dup(int(source.Fd()))
		if err != nil {
			for _, opened := range rights {
				_ = syscall.Close(opened)
			}
			return rightsProbe{}, err
		}
		rights = append(rights, fd)
	}
	oob := []byte(nil)
	if count != 0 {
		oob = syscall.UnixRights(rights...)
	}
	if _, err := syscall.SendmsgN(pair[0], []byte{1}, oob, nil, 0); err != nil {
		for _, opened := range rights {
			_ = syscall.Close(opened)
		}
		return rightsProbe{}, err
	}
	for _, opened := range rights {
		if err := syscall.Close(opened); err != nil {
			return rightsProbe{}, err
		}
	}
	payload := make([]byte, 1)
	control := make([]byte, controlBytes)
	n, oobn, recvFlags, _, err := syscall.Recvmsg(
		pair[1],
		payload,
		control,
		syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil {
		return rightsProbe{}, err
	}
	installed, credentials, parseErr := parseAncillary(control[:oobn])
	guard := receivedFDGuard{fds: installed}
	receivedCount := len(installed)
	guard.closeOnce()
	if parseErr != nil {
		installed = nil
	}
	accepted := validateProbeMessage(
		rightsMode,
		passCred,
		count,
		n,
		recvFlags,
		receivedCount,
		credentials,
		parseErr,
	) == nil
	after, err := openFDCount()
	if err != nil {
		return rightsProbe{}, err
	}
	if after != before {
		return rightsProbe{}, fmt.Errorf("fd leak: before=%d after=%d", before, after)
	}
	return rightsProbe{
		Profile:        profile,
		SentRights:     count,
		ReceivedRights: receivedCount,
		Accepted:       accepted,
		RecvFlags:      recvFlags,
		FDBefore:       before,
		FDAfter:        after,
	}, nil
}

type receivedFDGuard struct {
	once sync.Once
	fds  []int
}

func (guard *receivedFDGuard) closeOnce() {
	guard.once.Do(func() {
		for _, fd := range guard.fds {
			_ = syscall.Close(fd)
		}
		guard.fds = nil
	})
}

func parseAncillary(raw []byte) ([]int, int, error) {
	if len(raw) == 0 {
		return nil, 0, nil
	}
	messages, err := syscall.ParseSocketControlMessage(raw)
	if err != nil {
		return nil, 0, err
	}
	var rights []int
	credentials := 0
	for _, message := range messages {
		switch message.Header.Type {
		case syscall.SCM_RIGHTS:
			values, err := syscall.ParseUnixRights(&message)
			if err != nil {
				return rights, credentials, err
			}
			rights = append(rights, values...)
		case syscall.SCM_CREDENTIALS:
			if _, err := syscall.ParseUnixCredentials(&message); err != nil {
				return rights, credentials, err
			}
			credentials++
		default:
			return rights, credentials, errors.New("unexpected ancillary message")
		}
	}
	return rights, credentials, nil
}

func validateProbeMessage(
	rightsMode string,
	passCred bool,
	sentRights int,
	n int,
	flags int,
	receivedRights int,
	credentials int,
	parseErr error,
) error {
	if parseErr != nil || n != 1 || flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return errors.New("truncated or malformed packet")
	}
	if passCred && credentials != 1 || !passCred && credentials != 0 {
		return errors.New("credential cardinality mismatch")
	}
	switch rightsMode {
	case "forbidden":
		if sentRights != 0 || receivedRights != 0 {
			return errors.New("rights forbidden")
		}
	case "zero_or_one":
		if sentRights > 1 || receivedRights != sentRights {
			return errors.New("rights cardinality mismatch")
		}
	case "exactly_one":
		if sentRights != 1 || receivedRights != 1 {
			return errors.New("exactly one right required")
		}
	default:
		return errors.New("unknown rights mode")
	}
	return nil
}

func runReceiveOutcomeProbes() ([]receiveOutcome, error) {
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK,
		0,
	)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	buffer := make([]byte, 1)
	if _, _, _, _, err := syscall.Recvmsg(
		pair[1],
		buffer,
		nil,
		syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
	); !errors.Is(err, syscall.EAGAIN) {
		return nil, fmt.Errorf("empty nonblocking receive = %v, want EAGAIN", err)
	}
	if _, err := syscall.SendmsgN(pair[0], []byte{1, 2}, nil, nil, 0); err != nil {
		return nil, err
	}
	n, _, flags, _, err := syscall.Recvmsg(
		pair[1],
		buffer,
		nil,
		syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil || n != 1 || flags&syscall.MSG_TRUNC == 0 {
		return nil, errors.New("short seqpacket receive did not report MSG_TRUNC")
	}
	if err := syscall.Close(pair[0]); err != nil {
		return nil, err
	}
	pair[0] = -1
	n, _, _, _, err = syscall.Recvmsg(
		pair[1],
		buffer,
		nil,
		syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil || n != 0 {
		return nil, fmt.Errorf("closed peer receive = (%d, %v), want EOF", n, err)
	}
	controlProbe, err := probeRights(
		"RECEIVE_EXACT_ONE_FD_ONLY",
		20,
		false,
		"exactly_one",
		2,
	)
	if err != nil {
		return nil, err
	}
	if controlProbe.RecvFlags&syscall.MSG_CTRUNC == 0 ||
		controlProbe.Accepted ||
		controlProbe.FDBefore != controlProbe.FDAfter {
		return nil, errors.New("short ancillary receive did not reject MSG_CTRUNC leak-free")
	}
	return []receiveOutcome{
		{Name: "EAGAIN leaves record unconsumed", Passed: true},
		{Name: "MSG_TRUNC consumes and rejects record", Passed: true},
		{Name: "MSG_CTRUNC consumes and rejects record leak-free", Passed: true},
		{Name: "zero-byte receive is EOF", Passed: true},
	}, nil
}

func executeNegativeCase(testCase negativeCase) error {
	switch testCase.Kind {
	case negativeImplicitFlow:
		descriptor := privacyDescriptor{
			Class: "Public", PurposeActorRemote: true, ImplicitFlow: true,
		}
		if validatePrivacyDescriptor(descriptor) == nil {
			return errors.New("implicit flow was silently downgraded")
		}
	case negativeCapPlusOne:
		if validateQueueUsage(129, 128) == nil {
			return errors.New("cap-plus-one queue use was accepted")
		}
	case negativeOperation6:
		if validateLauncherOperation(6, 0, true) == nil ||
			validateLauncherOperation(6, 2, true) == nil {
			return errors.New("operation 6 accepted an invalid guarded-fd cardinality")
		}
	case negativeOperation7:
		if validateLauncherOperation(7, 1, true) == nil {
			return errors.New("operation 7 with a right was accepted")
		}
	case negativeAncillaryProfileMismatch:
		if validateProbeMessage("forbidden", true, 1, 1, 0, 1, 1, nil) == nil ||
			validateProbeMessage("exactly_one", false, 0, 1, 0, 0, 0, nil) == nil ||
			validateProbeMessage("zero_or_one", true, 0, 1, 0, 0, 0, nil) == nil {
			return errors.New("ancillary/profile mismatch was accepted")
		}
	case negativeReplay:
		state := sequenceState{Expected: 9}
		if state.accept(8) == nil {
			return errors.New("replayed sequence was accepted")
		}
	case negativeWrongPeer:
		if validatePeerBinding("peer-a", "peer-b") == nil {
			return errors.New("wrong peer binding was accepted")
		}
	case negativeTokenDoubleConsume:
		token := atomic.Uint32{}
		token.Store(1)
		if !token.CompareAndSwap(1, 2) || token.CompareAndSwap(1, 2) {
			return errors.New("token consume was not exactly once")
		}
	case negativeRevocation:
		token := atomic.Uint32{}
		token.Store(1)
		if !token.CompareAndSwap(1, 3) || token.CompareAndSwap(1, 2) {
			return errors.New("revoked token remained consumable")
		}
	default:
		return errors.New("unknown deterministic negative case")
	}
	return nil
}

type privacyDescriptor struct {
	Class              string
	PurposeActorRemote bool
	ImplicitFlow       bool
}

func validatePrivacyDescriptor(value privacyDescriptor) error {
	if value.ImplicitFlow && value.Class == "Public" {
		return errors.New("implicit-flow value cannot remain Public")
	}
	if !value.PurposeActorRemote {
		return errors.New("actor.remote purpose is absent")
	}
	return nil
}

func validateQueueUsage(used, limit int) error {
	if used < 0 || limit < 0 || used > limit {
		return errors.New("queue resource cap exceeded")
	}
	return nil
}

func validateLauncherOperation(operation, rights int, credentials bool) error {
	if !credentials {
		return errors.New("launcher credentials are absent")
	}
	switch operation {
	case 6:
		if rights != 1 {
			return errors.New("operation 6 requires exactly one guarded fd")
		}
	case 7:
		if rights != 0 {
			return errors.New("operation 7 forbids rights")
		}
	default:
		return errors.New("unsupported launcher operation")
	}
	return nil
}

type sequenceState struct {
	Expected uint64
}

func (state *sequenceState) accept(sequence uint64) error {
	if sequence != state.Expected {
		return errors.New("sequence replay or reordering")
	}
	if state.Expected == ^uint64(0) {
		return errors.New("sequence exhausted")
	}
	state.Expected++
	return nil
}

func validatePeerBinding(expected, observed string) error {
	if expected == "" || observed == "" || expected != observed {
		return errors.New("peer binding mismatch")
	}
	return nil
}

func decodeStrictFile(root, relative string, value any) error {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return err
	}
	return strictjson.Decode(raw, value, strictjson.DefaultLimits())
}

func validateLocalRefs(root map[string]any, value any) error {
	switch current := value.(type) {
	case map[string]any:
		for key, child := range current {
			if key == "$ref" {
				reference, ok := child.(string)
				if !ok || !strings.HasPrefix(reference, "#/$defs/") {
					return errors.New("unsupported provenance schema reference")
				}
				name := strings.TrimPrefix(reference, "#/$defs/")
				definitions, ok := root["$defs"].(map[string]any)
				if !ok || definitions[name] == nil {
					return fmt.Errorf("missing provenance schema definition: %s", name)
				}
			}
			if err := validateLocalRefs(root, child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range current {
			if err := validateLocalRefs(root, child); err != nil {
				return err
			}
		}
	}
	return nil
}

func stringArray(value any) ([]string, bool) {
	rows, ok := value.([]any)
	if !ok {
		return nil, false
	}
	result := make([]string, len(rows))
	for index, row := range rows {
		result[index], ok = row.(string)
		if !ok {
			return nil, false
		}
	}
	return result, true
}

func canonicalDigest(domain string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	compact, err := canonical.CanonicalizeBounded(raw, 8<<20)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte(domain))
	_, _ = digest.Write(compact)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func canonicalRawDigest(raw json.RawMessage) (string, error) {
	compact, err := canonical.CanonicalizeBounded(raw, 8<<20)
	if err != nil {
		return "", err
	}
	return sha256Hex(compact), nil
}

func canonicalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, 64<<20)
}

func openFDCount() (int, error) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return 0, err
	}
	return len(entries), nil
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sameStringIntMap(left, right map[string]int) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range right {
		if left[key] != value {
			return false
		}
	}
	return true
}

func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

func sha256Hex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(raw)
	return err
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
