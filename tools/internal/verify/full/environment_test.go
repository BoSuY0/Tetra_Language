package full

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify"
)

func TestDigestEnvironmentBindsValuesAndRejectsDuplicates(t *testing.T) {
	first, err := DigestEnvironment([]string{"PWD=/slot/1", "GOTMPDIR=/slot/1/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		env  []string
		same bool
		bad  bool
	}{
		{"order", []string{"GOTMPDIR=/slot/1/tmp", "PWD=/slot/1"}, true, false},
		{"slot", []string{"GOTMPDIR=/slot/2/tmp", "PWD=/slot/2"}, false, false},
		{"duplicate", []string{"PWD=/slot/1", "PWD=/slot/2"}, false, true},
		{"missing key", []string{"=value"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DigestEnvironment(tc.env)
			if (err != nil) != tc.bad || (!tc.bad && (got == first) != tc.same) {
				t.Fatalf("digest=%q err=%v", got, err)
			}
		})
	}
}

func TestFullRejectsIncorrectEnvironmentDigestBeforeJobs(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.EnvironmentDigest = func(SlotLease, []string) (string, error) {
		return "unbound", nil
	}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 2 || err == nil || !strings.Contains(err.Error(), "does not match") ||
		len(executor.jobs) != 0 || len(slots.lease.releases) != 1 || !slots.lease.releases[0] {
		t.Fatalf("code=%d err=%v jobs=%d releases=%v", code, err,
			len(executor.jobs), slots.lease.releases)
	}
}

func TestFullEnvironmentUsesStableUnnormalizedSlotPaths(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.BaseEnvironment = []string{"PATH=/usr/bin", "PWD=" + slots.lease.Path()}
	var digests []string
	opts.EnvironmentDigest = func(_ SlotLease, env []string) (string, error) {
		digest, err := DigestEnvironment(env)
		digests = append(digests, digest)
		return digest, err
	}
	executor := &fakeExecutor{}
	for _, cold := range []bool{true, false} {
		opts.Cold = cold
		if code, err := runPlan(context.Background(), opts,
			verify.Services{Executor: executor}, plan, raw); code != 0 || err != nil {
			t.Fatalf("cold=%t code=%d err=%v", cold, code, err)
		}
	}
	if len(digests) != 2 || digests[0] != digests[1] {
		t.Fatalf("same-slot digests = %v", digests)
	}
	anchor, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
	if err != nil || anchor.Receipt.EnvironmentDigest != digests[0] {
		t.Fatalf("cold anchor environment = %q: %v", anchor.Receipt.EnvironmentDigest, err)
	}
	want := "GOTMPDIR=" + filepath.Join(slots.lease.Path(), ".cache/verify-full/work/gotmp")
	for _, job := range executor.jobs {
		if !strings.Contains("\n"+strings.Join(job.Env, "\n")+"\n", "\n"+want+"\n") {
			t.Fatalf("job %s did not receive stable GOTMPDIR: %v", job.Name, job.Env)
		}
	}
}

type unavailableMaps struct{ fakeMaps }

func (unavailableMaps) Preflight(context.Context) error { return errors.New("unobserved input") }

func TestFullIgnoresMissingMapPreflight(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.Maps = &unavailableMaps{}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil || slots.acquired != 1 || len(executor.jobs) == 0 {
		t.Fatalf("code=%d err=%v acquired=%d jobs=%d", code, err, slots.acquired, len(executor.jobs))
	}
}
