package main

import (
	"bytes"
	"strings"
	"testing"
)

func validQualificationContext(slot, seed string) (qualificationContext, qualificationReceipt) {
	digest := strings.Repeat("a", 64)
	context := qualificationContext{
		SelectionID:             strings.Repeat("b", 64),
		SelectionSHA256:         strings.Repeat("c", 64),
		CapabilityReceiptSHA256: strings.Repeat("d", 64),
		LeaseID:                 "lease-pair",
		AttemptID:               "attempt-pair",
		ProfileSHA256:           strings.Repeat("e", 64),
		Slot:                    slot,
		ObservationSHA256:       strings.Repeat("f", 64),
		BackendRegistrySHA256:   strings.Repeat("1", 64),
		Backend:                 "qemu-tcg-11.0.2",
		Seed:                    seed,
	}
	receipt := qualificationReceipt{
		Schema:                  "tetra.release.bootstrap-vmm-feasibility.v2",
		SelectionID:             context.SelectionID,
		SelectionSHA256:         context.SelectionSHA256,
		CapabilityReceiptSHA256: context.CapabilityReceiptSHA256,
		LeaseID:                 context.LeaseID,
		AttemptID:               context.AttemptID,
		ProfileID:               "dynamic-x86_64-bootstrap-host-pair-v2",
		ProfileSHA256:           context.ProfileSHA256,
		Slot:                    slot,
		ObservationSHA256:       context.ObservationSHA256,
		BackendRegistrySHA256:   context.BackendRegistrySHA256,
		Backend:                 context.Backend,
		Seed:                    seed,
		MachineID:               machineID,
		InstructionCount:        minimumRate,
		HostNanoseconds:         1_000_000_000,
		IntegerRate:             minimumRate,
		GuestPeakRSS:            guestBytes,
		CgroupMemoryPeak:        memoryMax,
		PageCacheCharge:         memoryHigh,
		OutputBytes:             outputBytes,
		ExitStatus:              0,
		BaseCutComplete:         true,
		Suffix: suffixResult{
			MaintainedBootstrapBuilt: true,
			DistTestsPassed:          true,
			HelloPassed:              true,
			HelloStdout:              "hello, world\n",
			Go11713Built:             true,
			StdCmdTestsPassed:        true,
			Go11713HelloPassed:       true,
		},
		TranscriptRootSHA256:    digest,
		NonpromotingTreeSHA256:  digest,
		IndependentDecodeAgrees: true,
		OutputDestroyed:         true,
		CacheDestroyed:          true,
		Nonpromoting:            true,
		Fixture:                 false,
	}
	receipt.ReceiptSHA256, _ = qualificationDigest(receipt)
	return context, receipt
}

func TestQualificationV2AcceptsBothSlotsAndSeeds(t *testing.T) {
	for _, slot := range []string{"HOST_0", "HOST_1"} {
		for _, seed := range []string{"a", "b"} {
			context, receipt := validQualificationContext(slot, seed)
			if err := validateQualification(receipt, context); err != nil {
				t.Fatalf("%s/%s: %v", slot, seed, err)
			}
		}
	}
}

func TestQualificationV2RejectsResourceDestructionAndDecodeMutations(t *testing.T) {
	context, baseline := validQualificationContext("HOST_0", "a")
	tests := map[string]func(*qualificationReceipt){
		"instruction-cap": func(value *qualificationReceipt) { value.InstructionCount = instructionCap + 1 },
		"wall-cap":        func(value *qualificationReceipt) { value.HostNanoseconds = wallSeconds*1_000_000_000 + 1 },
		"rate-floor": func(value *qualificationReceipt) {
			value.InstructionCount = minimumRate - 1
			value.IntegerRate = minimumRate - 1
		},
		"guest-ram":          func(value *qualificationReceipt) { value.GuestPeakRSS = guestBytes + 1 },
		"cgroup-memory":      func(value *qualificationReceipt) { value.CgroupMemoryPeak = memoryMax + 1 },
		"cache-charge":       func(value *qualificationReceipt) { value.PageCacheCharge = memoryMax + 1 },
		"output-cap":         func(value *qualificationReceipt) { value.OutputBytes = outputBytes + 1 },
		"memory-events":      func(value *qualificationReceipt) { value.MemoryEvents.OOMKill = 1 },
		"independent-decode": func(value *qualificationReceipt) { value.IndependentDecodeAgrees = false },
		"output-destruction": func(value *qualificationReceipt) { value.OutputDestroyed = false },
		"cache-destruction":  func(value *qualificationReceipt) { value.CacheDestroyed = false },
		"suffix":             func(value *qualificationReceipt) { value.Suffix.Go11713Built = false },
		"selection":          func(value *qualificationReceipt) { value.SelectionID = strings.Repeat("0", 64) },
		"observation":        func(value *qualificationReceipt) { value.ObservationSHA256 = strings.Repeat("0", 64) },
		"registry":           func(value *qualificationReceipt) { value.BackendRegistrySHA256 = strings.Repeat("0", 64) },
		"backend":            func(value *qualificationReceipt) { value.Backend = "bochs-3.0" },
		"receipt-digest":     func(value *qualificationReceipt) { value.ReceiptSHA256 = strings.Repeat("0", 64) },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			value := baseline
			mutate(&value)
			if name != "receipt-digest" {
				value.ReceiptSHA256, _ = qualificationDigest(value)
			}
			if err := validateQualification(value, context); err == nil {
				t.Fatal("mutated receipt accepted")
			}
		})
	}
}

func TestQualificationCLIRejectsLegacyAliases(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"--profile", "intel-qemu", "--seed", "a"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("legacy intel-qemu alias accepted")
	}
	err = run([]string{"--profile", "amd-bochs", "--seed", "b"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("legacy amd-bochs alias accepted")
	}
}

func TestQualificationSelfTestExercisesV2Only(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"--self-test"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"status":"self-test-pass"`) {
		t.Fatalf("unexpected self-test output: %s", stdout.String())
	}
}
