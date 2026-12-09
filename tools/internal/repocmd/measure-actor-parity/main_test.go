package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureParityAcceptsFrozenProfile(t *testing.T) {
	root := repositoryRoot(t)
	profile, err := loadFixtureProfile(
		root,
		filepath.Join(root, "docs/contracts/benchmarks/actor-parity.v1.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateFixtureProfile(root, profile); err != nil {
		t.Fatal(err)
	}
}

func TestFixtureParityRejectsSourceDigestDrift(t *testing.T) {
	root := repositoryRoot(t)
	profile := mustLoadProfile(t, root)
	profile.Languages[0].SourceSHA256 = strings.Repeat("0", 64)
	if err := validateFixtureProfile(root, profile); err == nil ||
		!strings.Contains(err.Error(), "source digest") {
		t.Fatalf("source digest drift was accepted: %v", err)
	}
}

func TestFixtureParityRejectsParameterDigestDrift(t *testing.T) {
	root := repositoryRoot(t)
	profile := mustLoadProfile(t, root)
	profile.Languages[1].Compiler.SHA256 = strings.Repeat("f", 64)
	if err := validateFixtureProfile(root, profile); err == nil ||
		!strings.Contains(err.Error(), "parameter digest") {
		t.Fatalf("compiler parameter drift was accepted: %v", err)
	}
}

func TestFixtureParityRejectsSemanticParameterDrift(t *testing.T) {
	root := repositoryRoot(t)
	profile := mustLoadProfile(t, root)
	profile.Workloads[1].Parameters[5].Value = "63"
	profile.Workloads[1].ParametersSHA256 = parameterBindingDigest(
		profile.Workloads[1].ID,
		profile.Workloads[1].Parameters,
	)
	profile.Workloads[1].ProtocolSHA256 = sha256Text(
		protocolDomain + profile.Workloads[1].ID + "\x00" +
			profile.Workloads[1].AlgorithmID + "\x00" +
			profile.Workloads[1].ParametersSHA256,
	)
	if err := validateFixtureProfile(root, profile); err == nil ||
		!strings.Contains(err.Error(), "semantic parameters") {
		t.Fatalf("semantic parameter drift was accepted: %v", err)
	}
}

func TestFixtureParityRejectsUnequalOutput(t *testing.T) {
	root := repositoryRoot(t)
	profile := mustLoadProfile(t, root)
	profile.Workloads[1].Output.ChecksumValue = 42
	profile.Workloads[1].Output.ChecksumSHA256 = sha256Text("42")
	if err := validateFixtureProfile(root, profile); err == nil ||
		!strings.Contains(err.Error(), "source manifest") {
		t.Fatalf("unequal output was accepted: %v", err)
	}
}

func TestFixtureParityRejectsLocalBenchmarkTier1Loop(t *testing.T) {
	source := []byte("for (int i = 0; i < 400000; i++) total += i % 7;")
	if err := rejectLocalBenchmarkTier1Reuse(source); err == nil {
		t.Fatal("local-benchmark-tier1 arithmetic loop was accepted")
	}
}

func TestNegativeRejectsUnpairedBlock(t *testing.T) {
	block := pairedBlock{
		Order: []string{"c", "tetra", "rust"},
		Runs: []measuredRun{
			{Language: "c", ChecksumSHA256: strings.Repeat("1", 64)},
			{Language: "tetra", ChecksumSHA256: strings.Repeat("1", 64)},
		},
	}
	if err := validatePairedBlock(block); err == nil {
		t.Fatal("incomplete paired block was accepted")
	}
}

func TestHistogramNearestRankP99(t *testing.T) {
	values := make([]uint64, 100)
	for index := range values {
		values[index] = uint64(index + 1)
	}
	got, err := nearestRank(values, 99, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got != 99 {
		t.Fatalf("p99 = %d, want 99", got)
	}
}

func mustLoadProfile(t *testing.T, root string) fixtureProfile {
	t.Helper()
	profile, err := loadFixtureProfile(
		root,
		filepath.Join(root, "docs/contracts/benchmarks/actor-parity.v1.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	return root
}
