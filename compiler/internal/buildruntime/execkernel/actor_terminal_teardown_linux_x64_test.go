package execkernel

import (
	"os"
	"strings"
	"testing"
)

func TestActorTerminalCoordinatorLinuxX64DevelopmentPlanV1(t *testing.T) {
	var coordinator ActorTerminalCoordinatorLinuxX64V1
	if err := InitializeActorTerminalCoordinatorLinuxX64V1(&coordinator); err != nil {
		t.Fatalf("initialize coordinator: %v", err)
	}
	if err := ValidateActorTerminalCoordinatorLinuxX64V1(&coordinator); err != nil {
		t.Fatalf("validate coordinator: %v", err)
	}
	if coordinator.PhysicalID != 1 || coordinator.ScratchPoolCount != 1 ||
		coordinator.ScratchAlignment != 64 || coordinator.RawSidecarOwnerCount != 1 ||
		coordinator.CleanupAttempts != 3 {
		t.Fatalf("coordinator ownership changed: %#v", coordinator)
	}
	if coordinator.ActualHandleMask != 0x15 || coordinator.SyntheticBoundaryMask != 0x1f ||
		coordinator.DevelopmentVerdict != "DEVELOPMENT_NONPROMOTABLE" ||
		coordinator.PromotionVerdict {
		t.Fatalf("coordinator evidence boundary changed: %#v", coordinator)
	}
	for index, rank := range coordinator.GroupRanks {
		if want := uint32(index + 1); rank != want {
			t.Fatalf("group rank %d = %d, want %d", index, rank, want)
		}
	}
	lastStep := coordinator.Steps[len(coordinator.Steps)-1]
	if lastStep != ActorTerminalStepMemoryRootTeardownV1 {
		t.Fatalf("last coordinator step = %d", lastStep)
	}
}

func TestActorTerminalCoordinatorLinuxX64RejectsPlanShortcutsV1(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ActorTerminalCoordinatorLinuxX64V1)
	}{
		{"second physical owner", func(c *ActorTerminalCoordinatorLinuxX64V1) { c.PhysicalID = 2 }},
		{"second scratch pool", func(c *ActorTerminalCoordinatorLinuxX64V1) { c.ScratchPoolCount = 2 }},
		{"scratch misalignment", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.ScratchAlignment = 8
		}},
		{"second unmap owner", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.RawSidecarOwnerCount = 2
		}},
		{"fourth cleanup attempt", func(c *ActorTerminalCoordinatorLinuxX64V1) { c.CleanupAttempts = 4 }},
		{"actual full mask", func(c *ActorTerminalCoordinatorLinuxX64V1) { c.ActualHandleMask = 0x1f }},
		{"synthetic promotion", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.PromotionVerdict = true
		}},
		{"verdict drift", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.DevelopmentVerdict = "PROMOTABLE"
		}},
		{"group reorder", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.GroupRanks[0], c.GroupRanks[1] = c.GroupRanks[1], c.GroupRanks[0]
		}},
		{"direct idle", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.Steps[2] = ActorTerminalStepTaskJoinIdleV1
		}},
		{"early root teardown", func(c *ActorTerminalCoordinatorLinuxX64V1) {
			c.Steps[3] = ActorTerminalStepMemoryRootTeardownV1
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var coordinator ActorTerminalCoordinatorLinuxX64V1
			if err := InitializeActorTerminalCoordinatorLinuxX64V1(&coordinator); err != nil {
				t.Fatal(err)
			}
			test.mutate(&coordinator)
			if err := ValidateActorTerminalCoordinatorLinuxX64V1(&coordinator); err == nil {
				t.Fatal("invalid coordinator plan was accepted")
			}
		})
	}
}

func TestActorTerminalCoordinatorLinuxX64OwnsOneFixedScratchV1(t *testing.T) {
	var coordinator ActorTerminalCoordinatorLinuxX64V1
	if err := InitializeActorTerminalCoordinatorLinuxX64V1(&coordinator); err != nil {
		t.Fatal(err)
	}
	if len(coordinator.Scratch) != 16_384 ||
		len(coordinator.Scratch[13_504:13_568]) != 64 ||
		len(coordinator.Scratch[13_568:]) != 2_816 {
		t.Fatal("coordinator scratch partition changed")
	}
}

func TestActorTerminalCoordinatorLinuxX64ProductionFileHasNoDynamicPoolV1(t *testing.T) {
	raw, err := os.ReadFile("actor_terminal_teardown_linux_x64.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, forbidden := range []string{"make(", "append(", "new(", "map["} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("production coordinator contains dynamic allocation form %q", forbidden)
		}
	}
}
