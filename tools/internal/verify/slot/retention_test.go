package slot

import (
	"reflect"
	"testing"
	"time"
)

func TestPlanRetention(t *testing.T) {
	now := time.Unix(100, 0)
	items := []RetentionItem{
		{ID: "old", Started: now, Bytes: 4},
		{ID: "pinned", Started: now.Add(time.Second), Bytes: 5, Protected: true},
		{ID: "next", Started: now.Add(2 * time.Second), Bytes: 3},
		{ID: "new", Started: now.Add(3 * time.Second), Bytes: 2},
	}
	for _, tc := range []struct {
		name    string
		limits  RetentionLimits
		removed []string
		count   int
		bytes   uint64
		over    bool
	}{
		{"within both", RetentionLimits{Count: 4, Bytes: 14}, nil, 4, 14, false},
		{"count", RetentionLimits{Count: 3, Bytes: 100}, []string{"old"}, 3, 10, false},
		{"size", RetentionLimits{Count: 10, Bytes: 7}, []string{"old", "next"}, 2, 7, false},
		{"protected exceeds bound", RetentionLimits{Count: 1, Bytes: 1},
			[]string{"old", "next", "new"}, 1, 5, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PlanRetention(items, tc.limits)
			if err != nil || !reflect.DeepEqual(got.Remove, tc.removed) || got.Count != tc.count ||
				got.Bytes != tc.bytes || got.OverLimit != tc.over {
				t.Fatalf("plan=%+v error=%v", got, err)
			}
		})
	}
}

func TestPlanRetentionRejectsInvalidInventory(t *testing.T) {
	for _, items := range [][]RetentionItem{
		{{ID: ""}},
		{{ID: "same"}, {ID: "same"}},
		{{ID: "a", Bytes: ^uint64(0)}, {ID: "b", Bytes: 1}},
	} {
		if _, err := PlanRetention(items, RetentionLimits{Count: 1, Bytes: 1}); err == nil {
			t.Fatalf("accepted invalid items: %+v", items)
		}
	}
	if _, err := PlanRetention(nil, RetentionLimits{}); err == nil {
		t.Fatal("accepted zero bounds")
	}
}
