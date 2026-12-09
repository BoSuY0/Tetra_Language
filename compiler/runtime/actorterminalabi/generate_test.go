package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestActorTerminalArtifactsMatchRepositoryV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	contract, schema, err := generateActorTerminalArtifactsV1()
	if err != nil {
		t.Fatalf("generate Actor terminal artifacts: %v", err)
	}

	checks := []struct {
		path string
		want []byte
	}{
		{"docs/contracts/actors/actor-terminal-proof.v1.json", contract},
		{"docs/contracts/actors/actor-terminal-proof.v1.schema.json", schema},
	}
	for _, check := range checks {
		got, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(check.path)))
		if readErr != nil {
			t.Fatalf("read %s: %v", check.path, readErr)
		}
		if !bytes.Equal(got, check.want) {
			t.Fatalf("%s is stale; run the Actor terminal ABI generator", check.path)
		}
	}
}

func TestActorTerminalContractArithmeticAndRowsV1(t *testing.T) {
	contract := canonicalActorTerminalContractV1()
	if err := validateActorTerminalContractV1(contract); err != nil {
		t.Fatalf("validate canonical contract: %v", err)
	}

	if got, want := len(contract.Records), 9; got != want {
		t.Fatalf("record count = %d, want %d", got, want)
	}
	if got, want := contract.Inventory.TotalEntries, uint64(37); got != want {
		t.Fatalf("inventory entries = %d, want %d", got, want)
	}
	if got, want := contract.Inventory.TotalCensusRecords, uint64(1_074_614); got != want {
		t.Fatalf("census records = %d, want %d", got, want)
	}
	if got, want := contract.Resources.FixedRecordBytes, uint64(7_232); got != want {
		t.Fatalf("fixed bytes = %d, want %d", got, want)
	}
	if got, want := contract.Resources.BinaryPayloadMax, uint64(275_580_992); got != want {
		t.Fatalf("payload max = %d, want %d", got, want)
	}
	if contract.Evidence.ActualHandleMask != 0x15 ||
		contract.Evidence.SyntheticBoundaryMask != 0x1f || contract.Evidence.PromotionVerdict {
		t.Fatalf("development evidence boundary changed: %#v", contract.Evidence)
	}
}

func TestActorTerminalContractRejectsSemanticDriftV1(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*actorTerminalContractV1)
	}{
		{"record offset", func(c *actorTerminalContractV1) { c.Records[0].Fields[1].Offset++ }},
		{"scratch control", func(c *actorTerminalContractV1) { c.Scratch.SidecarControlOffset++ }},
		{"scratch alignment", func(c *actorTerminalContractV1) { c.Scratch.Alignment = 8 }},
		{"scratch tail", func(c *actorTerminalContractV1) { c.Scratch.RequiredZeroTailBytes-- }},
		{"fourth attempt", func(c *actorTerminalContractV1) { c.TaskJoin.CleanupAttempts = 4 }},
		{"third compatible loss", func(c *actorTerminalContractV1) { c.TaskJoin.CompatibleLosses = 3 }},
		{"sidecar generation", func(c *actorTerminalContractV1) { c.Sidecar.Generation = 2 }},
		{"second owner", func(c *actorTerminalContractV1) { c.Sidecar.RawMunmapOwnerCount = 2 }},
		{"governor charge", func(c *actorTerminalContractV1) { c.Governor.StateTaskCharge++ }},
		{"payload cap plus one", func(c *actorTerminalContractV1) { c.Resources.BinaryPayloadMax++ }},
		{"actual full mask", func(c *actorTerminalContractV1) { c.Evidence.ActualHandleMask = 0x1f }},
		{"promotion", func(c *actorTerminalContractV1) { c.Evidence.PromotionVerdict = true }},
		{"kind32 digest", func(c *actorTerminalContractV1) {
			c.Digests.ActorRuntimeIntegrated = zeroDigestV1
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			contract := canonicalActorTerminalContractV1()
			test.mutate(&contract)
			if err := validateActorTerminalContractV1(contract); err == nil {
				t.Fatal("mutated contract was accepted")
			}
		})
	}
}

func TestActorTerminalContractParserIsStrictAndIndependentV1(t *testing.T) {
	contractBytes, _, err := generateActorTerminalArtifactsV1()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseActorTerminalContractV1(contractBytes)
	if err != nil {
		t.Fatalf("parse canonical contract: %v", err)
	}
	if err := validateActorTerminalContractV1(parsed); err != nil {
		t.Fatalf("replay canonical contract: %v", err)
	}

	duplicate := bytes.Replace(
		contractBytes,
		[]byte(`{`),
		[]byte(`{"schema":"duplicate","schema":"duplicate",`),
		1,
	)
	if _, err := parseActorTerminalContractV1(duplicate); err == nil {
		t.Fatal("duplicate JSON key was accepted")
	}
}

func TestActorTerminalGeneratorWritesOnlyDeclaredContractsV1(t *testing.T) {
	root := t.TempDir()
	if err := writeActorTerminalArtifactsV1(root); err != nil {
		t.Fatalf("write generated contracts: %v", err)
	}
	paths := []string{
		"docs/contracts/actors/actor-terminal-proof.v1.json",
		"docs/contracts/actors/actor-terminal-proof.v1.schema.json",
	}
	for _, relative := range paths {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
			t.Fatalf("generated output %s: %v", relative, err)
		}
	}
}
