//go:build linux

package admission

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestExactBootstrapRefusesWrongRunOrClock(t *testing.T) {
	root, spec := meterFixture(t)
	m, _, err := prepareExactMeter(root, spec)
	if err != nil {
		t.Fatal(err)
	}
	specHash, err := ExactMeterSpecSHA256(spec)
	if err != nil {
		t.Fatal(err)
	}
	goDigest := strings.Repeat("a", 64)
	sourceDigest := strings.Repeat("b", 64)
	bindingDigest := strings.Repeat("c", 64)
	verifierDigest := strings.Repeat("d", 64)
	expect := ExactBootstrapExpected{
		RunKey: "run", Job: "bootstrap", Lane: "prep", RunBindingSHA256: bindingDigest,
		KeeperSourceSHA256: sourceDigest, CommandSHA256: goDigest, ColdStartNS: 1, DeadlineNS: 100,
		Weight: 1, MemoryMiB: 2, JobCPUCapUsec: 2000,
	}
	ok, zero, psi := 0, uint64(0), 1.5
	proof := ExactBootstrapProof{
		Schema: ExactBootstrapSchema, RunKey: expect.RunKey, Job: expect.Job, Lane: expect.Lane,
		RunBindingSHA256: bindingDigest, KeeperSourceSHA256: sourceDigest, CommandSHA256: goDigest,
		SpecSHA256: specHash, VerifierSHA256: verifierDigest,
		ColdStartNS: 1, DeadlineNS: 100, AdmittedNS: 10, DrainedNS: 70,
		Weight: &expect.Weight, MemoryMiB: 2, JobCPUCapUsec: &expect.JobCPUCapUsec,
		MemAvailableBytes: 3 << 20, PressureAvg10: &psi, FreshControls: true,
		PayloadStartUsec: &zero, ExitCode: &ok,
	}
	receipt, err := validateExactBootstrap(m, expect, proof, 80)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Admitted != 1 || receipt.Released != 2 || receipt.MemoryHintBytes != 2<<20 ||
		receipt.Bootstrap.ColdStartNS != 1 || receipt.Bootstrap.DeadlineNS != 100 {
		t.Fatalf("invalid bootstrap receipt: %+v", receipt)
	}
	for label, mutate := range map[string]func(*ExactBootstrapProof){
		"other run":       func(p *ExactBootstrapProof) { p.RunKey = "other" },
		"other lane":      func(p *ExactBootstrapProof) { p.Lane = "q1" },
		"other source":    func(p *ExactBootstrapProof) { p.KeeperSourceSHA256 = verifierDigest },
		"other argv":      func(p *ExactBootstrapProof) { p.CommandSHA256 = verifierDigest },
		"other placement": func(p *ExactBootstrapProof) { p.SpecSHA256 = verifierDigest },
		"new clock":       func(p *ExactBootstrapProof) { p.ColdStartNS++ },
		"new cutoff":      func(p *ExactBootstrapProof) { p.DeadlineNS++ },
		"future drain":    func(p *ExactBootstrapProof) { p.DrainedNS = 81 },
		"missing charge":  func(p *ExactBootstrapProof) { p.PayloadStartUsec = nil },
		"dirty controls":  func(p *ExactBootstrapProof) { p.FreshControls = false },
		"missing exit":    func(p *ExactBootstrapProof) { p.ExitCode = nil },
		"missing PSI":     func(p *ExactBootstrapProof) { p.PressureAvg10 = nil },
		"below hint":      func(p *ExactBootstrapProof) { p.MemAvailableBytes-- },
	} {
		copy := proof
		mutate(&copy)
		if receipt, err := validateExactBootstrap(m, expect, copy, 80); err == nil || receipt != nil {
			t.Errorf("accepted %s", label)
		}
	}
	if _, err := validateExactBootstrap(m, expect, proof, 100); err == nil {
		t.Fatal("accepted expired clock")
	}
}

func TestExactBootstrapRequiresSealedProof(t *testing.T) {
	f, err := unix.MemfdCreate("exact-bootstrap-test", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		t.Fatal(err)
	}
	proof := os.NewFile(uintptr(f), "proof")
	defer proof.Close()
	if _, err := proof.WriteString(`{"schema":"test"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := readExactSealed(proof, 1024); err == nil {
		t.Fatal("accepted a mutable proof")
	}
	seals := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(proof.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		t.Fatal(err)
	}
	if data, err := readExactSealed(proof, 1024); err != nil || string(data) != `{"schema":"test"}` {
		t.Fatalf("sealed proof = %q, %v", data, err)
	}
	if _, err := readExactSealed(proof, 2); err == nil {
		t.Fatal("accepted an oversized proof")
	}
}

func TestExactBootstrapRequiresCurrentExecutable(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "expected")
	other := filepath.Join(dir, "other")
	data := []byte("executable identity fixture")
	for _, p := range []string{executable, other} {
		if err := os.WriteFile(p, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if err := verifyExactBinary(f, executable, digest); err != nil {
		t.Fatal(err)
	}
	if err := verifyExactBinary(f, other, digest); err == nil {
		t.Fatal("accepted an executable with the same digest but a different live identity")
	}
	if err := verifyExactBinary(f, executable, strings.Repeat("0", 64)); err == nil {
		t.Fatal("accepted a different digest")
	}
	if _, err := exactCgroupDescriptor(f); err == nil {
		t.Fatal("accepted an ordinary file as a cgroup descriptor")
	}
}

func TestExactBootstrapSocketCannotBeReusedOrSelfAuthenticated(t *testing.T) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	control := os.NewFile(uintptr(pair[0]), "control")
	defer control.Close()
	defer unix.Close(pair[1])
	if err := claimExactBootstrap(control); err != nil {
		t.Fatal(err)
	}
	copy, err := unix.Dup(pair[0])
	if err != nil {
		t.Fatal(err)
	}
	duplicate := os.NewFile(uintptr(copy), "duplicate-control")
	defer duplicate.Close()
	if err := claimExactBootstrap(duplicate); !errors.Is(err, errExactBootstrapUsed) {
		t.Fatalf("duplicate claim = %v", err)
	}
	var unused [6]*os.File
	for i := range unused {
		unused[i], err = os.Open("/dev/null")
		if err != nil {
			t.Fatal(err)
		}
		defer unused[i].Close()
	}
	l := ExactBootstrapLease{
		Control: control, Scope: unused[0], Payload: unused[1], Leaf: unused[2],
		KeeperSource: unused[3], Proof: unused[4], Verifier: unused[5],
	}
	if conn, _, err := authenticateExactBootstrap(l); err == nil {
		conn.Close()
		t.Fatal("accepted own socket rather than a live parent keeper")
	}
}

func TestExactBootstrapAcknowledgementBindsProof(t *testing.T) {
	sum := sha256.Sum256([]byte("sealed observation"))
	for _, mutate := range []bool{false, true} {
		client, keeper := net.Pipe()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer keeper.Close()
			var message [1 + sha256.Size]byte
			if n, err := keeper.Read(message[:]); err == nil && n == len(message) && message[0] == 'A' {
				message[0] = 'K'
				if mutate {
					message[1] ^= 1
				}
				_, _ = keeper.Write(message[:])
			}
		}()
		err := ackExactBootstrap(ctx, client, os.Getppid(), sum)
		cancel()
		client.Close()
		<-done
		if (err != nil) != mutate {
			t.Fatalf("altered hash = %t, error = %v", mutate, err)
		}
	}
}

func TestExactBootstrapReplaysAsFirstReservation(t *testing.T) {
	root, spec := meterFixture(t)
	m, hard, err := prepareExactMeter(root, spec)
	if err != nil {
		t.Fatal(err)
	}
	r := &verifyexec.ExactMeterReceipt{
		Job: "bootstrap", RunKey: "run", Lane: "prep", Phase: string(ExactWork), Admitted: 1,
		Released: 2, Weight: 2, MemoryHintBytes: 2 << 20, MemAvailableBytes: 8 << 20,
		Bootstrap: &verifyexec.ExactBootstrapEvidence{ProofSHA256: strings.Repeat("b", 64)},
	}
	m.seedBootstrap(exactCgroupRoot+"/test/payload", 100, r)
	m.summary.TotalCPUUsec, m.summary.ScopeRemoved = 100, true
	m.summary.QuietBarrier, m.summary.Events = 3, 3
	out := verifyexec.Outcome{
		ExactMeter: r, SwapAccounted: true,
		Exact: &verifyexec.ExactScope{
			Cgroup: "/test/payload/bootstrap", CPUUsec: 100, Removed: true,
			EffectiveCPUs: hard["prep"].mask, ReservedCPUs: hard["prep"].reserved,
			SwapEvents: map[string]uint64{"high": 0, "max": 0, "fail": 0},
		},
	}
	if m.cpuSum != 100 || m.summary.PeakWeight != 2 || m.summary.PeakHintBytes != 2<<20 {
		t.Fatal("bootstrap reservation was not seeded")
	}
	if err := verifyExactMeter(root, spec, m.summary, []verifyexec.Outcome{out}); err != nil {
		t.Fatal(err)
	}
	r.Bootstrap = nil
	if err := verifyExactMeter(root, spec, m.summary, []verifyexec.Outcome{out}); err == nil {
		t.Fatal("accepted a removed bootstrap binding")
	}
}
