package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func repositoryFile(t *testing.T, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mutateJSON(t *testing.T, raw []byte, mutate func(map[string]any)) []byte {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	mutate(value)
	changed, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func TestVersionPolicyRepositoryProfile(t *testing.T) {
	raw := repositoryFile(t, "docs/release/v1_0/version_policy_v1.json")
	if err := validateVersionPolicy(raw); err != nil {
		t.Fatal(err)
	}
}

func TestVersionPolicyRejectsRC1AndMissingCounterRule(t *testing.T) {
	raw := repositoryFile(t, "docs/release/v1_0/version_policy_v1.json")
	rc1 := mutateJSON(t, raw, func(value map[string]any) {
		value["candidate"].(map[string]any)["format"] = "v1.0.0-rc1"
	})
	if err := validateVersionPolicy(rc1); err == nil {
		t.Fatal("rc1 spelling was accepted")
	}
	missing := mutateJSON(t, raw, func(value map[string]any) {
		delete(value["candidate"].(map[string]any), "counter")
	})
	if err := validateVersionPolicy(missing); err == nil {
		t.Fatal("missing candidate counter policy was accepted")
	}
}

func TestToolchainPinPolicyRejectsFloatingActionAndImage(t *testing.T) {
	raw := repositoryFile(t, "docs/release/v1_0/version_policy_v1.json")
	floatingAction := mutateJSON(t, raw, func(value map[string]any) {
		rows := value["toolchain_pin_policy"].(map[string]any)["workflow_actions"].([]any)
		rows[0].(map[string]any)["ref"] = "actions/checkout@v7"
	})
	if err := validateVersionPolicy(floatingAction); err == nil {
		t.Fatal("floating workflow Action was accepted")
	}
	floatingImage := mutateJSON(t, raw, func(value map[string]any) {
		rows := value["toolchain_pin_policy"].(map[string]any)["oci_images"].([]any)
		rows[0].(map[string]any)["digest"] = "latest"
	})
	if err := validateVersionPolicy(floatingImage); err == nil {
		t.Fatal("floating OCI image was accepted")
	}
}

func TestActorRuntimeProfileRepository(t *testing.T) {
	raw := repositoryFile(t, "docs/contracts/actors/actor-runtime-profile.v1.json")
	if err := validateActorRuntimeProfile(raw); err != nil {
		t.Fatal(err)
	}
}

func TestActorRuntimeProfileRejectsResourceAndDeliveryConflicts(t *testing.T) {
	raw := repositoryFile(t, "docs/contracts/actors/actor-runtime-profile.v1.json")
	resourceConflict := mutateJSON(t, raw, func(value map[string]any) {
		classes := value["resource_governor"].(map[string]any)["classes"].([]any)
		classes[0].(map[string]any)["committed_cap_bytes"] = float64(1)
	})
	if err := validateActorRuntimeProfile(resourceConflict); err == nil {
		t.Fatal("conflicting STACK cap was accepted")
	}
	deliveryConflict := mutateJSON(t, raw, func(value map[string]any) {
		value["delivery"].(map[string]any)["exactly_once_execution"] = true
	})
	if err := validateActorRuntimeProfile(deliveryConflict); err == nil {
		t.Fatal("exactly-once execution claim was accepted")
	}
}

func TestActorCapabilityProfileBindings(t *testing.T) {
	raw := repositoryFile(t, "docs/contracts/actors/actor-capability-manifest.v1.json")
	if err := validateCapabilityProfileBindings(raw); err != nil {
		t.Fatal(err)
	}
	missing := mutateJSON(t, raw, func(value map[string]any) {
		refs := value["validator_refs"].([]any)
		value["validator_refs"] = refs[:len(refs)-1]
	})
	if err := validateCapabilityProfileBindings(missing); err == nil {
		t.Fatal("missing profile validator binding was accepted")
	}
}
