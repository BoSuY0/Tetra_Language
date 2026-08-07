package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type capacityLeaseV2Corpus struct {
	Schema                 string                  `json:"schema"`
	SelectedTaskAttemptIDs []string                `json:"selected_task_attempt_ids"`
	CapacityBound          ResourceVectorV1        `json:"capacity_bound"`
	Positive               CapacityLeaseV2Document `json:"positive"`
	NegativeCases          []struct {
		Name      string `json:"name"`
		Operator  string `json:"operator"`
		ErrorCode string `json:"error_code"`
	} `json:"negative_cases"`
}

func TestCapacityLeaseV2Corpus(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	input, err := os.ReadFile(filepath.Join(filepath.Dir(file), "testdata", "capacity_lease_v2_vectors.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus capacityLeaseV2Corpus
	if err := json.Unmarshal(input, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != "tetra.v1.capacity-lease-v2-vectors.v1" {
		t.Fatalf("corpus schema = %q", corpus.Schema)
	}
	encodedPositive, err := json.Marshal(corpus.Positive)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeCapacityLeaseV2(encodedPositive)
	if err != nil {
		t.Fatalf("decode positive: %v", err)
	}
	if err := ValidateCapacityLeaseV2(decoded, corpus.SelectedTaskAttemptIDs, corpus.CapacityBound); err != nil {
		t.Fatalf("validate positive: %v", err)
	}

	for _, test := range corpus.NegativeCases {
		test := test
		t.Run(test.Name, func(t *testing.T) {
			receipt := corpus.Positive
			receipt.TaskAllocations = append([]TaskCapacityAllocationV1(nil), corpus.Positive.TaskAllocations...)
			order := append([]string(nil), corpus.SelectedTaskAttemptIDs...)
			bound := corpus.CapacityBound
			var validationErr error
			switch test.Operator {
			case "legacy_parallel_arrays":
				var legacy map[string]any
				if err := json.Unmarshal(encodedPositive, &legacy); err != nil {
					t.Fatal(err)
				}
				delete(legacy, "task_allocations")
				legacy["selected_task_attempt_ids"] = order
				legacy["per_task_vectors"] = []any{}
				legacy["cgroup_child_ids"] = []string{}
				legacy["project_quota_ids"] = []string{}
				input, err := json.Marshal(legacy)
				if err != nil {
					t.Fatal(err)
				}
				_, validationErr = DecodeCapacityLeaseV2(input)
			case "stale_v1":
				receipt.Schema = "tetra.v1.capacity-lease.v1"
				input, err := json.Marshal(receipt)
				if err != nil {
					t.Fatal(err)
				}
				_, validationErr = DecodeCapacityLeaseV2(input)
			case "duplicate_task":
				receipt.TaskAllocations[1].TaskAttemptID = receipt.TaskAllocations[0].TaskAttemptID
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "duplicate_cgroup":
				receipt.TaskAllocations[1].CgroupChildID = receipt.TaskAllocations[0].CgroupChildID
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "duplicate_quota":
				receipt.TaskAllocations[1].ProjectQuotaID = receipt.TaskAllocations[0].ProjectQuotaID
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "reorder":
				receipt.TaskAllocations[0], receipt.TaskAllocations[1] = receipt.TaskAllocations[1], receipt.TaskAllocations[0]
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "sum_overflow":
				receipt.TaskAllocations[0].ResourceVector.RSSBytes = math.MaxUint64
				receipt.TaskAllocations[1].ResourceVector.RSSBytes = 1
				bound = ResourceVectorV1{math.MaxUint64, math.MaxUint64, math.MaxUint64, math.MaxUint64}
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "reserved_mismatch":
				receipt.ReservedVector.PIDs++
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			case "bound_exceeded":
				bound.PIDs--
				validationErr = ValidateCapacityLeaseV2(receipt, order, bound)
			default:
				t.Fatalf("unsupported corpus operator %q", test.Operator)
			}
			if ErrorCode(validationErr) != test.ErrorCode {
				t.Fatalf("error = %v (%q), want %q", validationErr, ErrorCode(validationErr), test.ErrorCode)
			}
		})
	}
}
