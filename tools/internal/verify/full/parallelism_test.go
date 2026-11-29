package full

import (
	"context"
	"fmt"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestWholeSuiteParallelismMatchesWeight(t *testing.T) {
	for _, id := range []string{"merge.go", "cold.unsharded"} {
		for weight := 1; weight <= 3; weight++ {
			t.Run(fmt.Sprintf("%s/%d", id, weight), func(t *testing.T) {
				leg := inventoryLeg{ID: id, Kind: "go", CommandLines: []string{"true"},
					CompilerWeight: weight, CPUSeconds: 10, WallSeconds: 10, Validator: "none"}
				executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (
					verifyexec.Outcome, error,
				) {
					if job.CompilerWeight != weight ||
						!strings.Contains("\n"+strings.Join(job.Env, "\n")+"\n",
							fmt.Sprintf("\nGOFLAGS=-p=%d\n", weight)) {
						t.Fatalf("weight=%d environment=%v", job.CompilerWeight, job.Env)
					}
					_, err := fmt.Fprintln(job.Stdout,
						`{"Action":"run","Package":"tetra_language/p","Test":"TestA"}`)
					if err == nil {
						_, err = fmt.Fprintln(job.Stdout,
							`{"Action":"output","Package":"tetra_language/p","Test":"TestA",`+
								`"Output":"--- PASS: TestA (0.00s)\n"}`)
					}
					if err == nil {
						_, err = fmt.Fprintln(job.Stdout,
							`{"Action":"pass","Package":"tetra_language/p","Test":"TestA"}`)
					}
					if err == nil {
						_, err = fmt.Fprintln(job.Stdout, `{"Action":"pass","Package":"tetra_language/p"}`)
					}
					return verifyexec.Outcome{}, err
				})
				dir := t.TempDir()
				result, _, err := runLeg(context.Background(), executor, "run", dir, dir, dir,
					[]string{"GOFLAGS=-p=1"}, leg)
				if err != nil || result.Status != "passed" {
					t.Fatalf("result=%+v err=%v", result, err)
				}
			})
		}
	}
}

func TestPlanRejectsInvalidCompilerWeights(t *testing.T) {
	for _, weight := range []int{-1, 4} {
		t.Run(fmt.Sprint(weight), func(t *testing.T) {
			_, plan, _, _, _ := machineFixture(t)
			plan.Legs[0].CompilerWeight = weight
			if err := validatePlan(plan); err == nil || !strings.Contains(err.Error(), "weight") {
				t.Fatalf("invalid weight accepted: %v", err)
			}
		})
	}
}
