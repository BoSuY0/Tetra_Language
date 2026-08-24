package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
	"tetra_language/tools/internal/v1roadmapexec/freeze"
	"tetra_language/tools/internal/v1roadmapexec/recovery"
	"tetra_language/tools/internal/v1roadmapexec/runner"
	"tetra_language/tools/internal/v1roadmapexec/scheduler"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == runner.InternalLaunchArg {
		if err := runner.InternalLaunchFromFDs(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(125)
		}
		os.Exit(0)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 1 && argv[0] == "policy" {
		return writePolicy(stdout, stderr)
	}
	if len(argv) == 7 && argv[0] == "execute-bootstrap-task" && argv[1] == "--task" &&
		argv[3] == "--private-stage" &&
		argv[5] == "--provisional-receipt" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		receipt, err := controller.ExecuteBootstrapTask(
			context.Background(),
			controller.BootstrapTaskOptions{
				RepoRoot:           repo,
				GitPath:            "/usr/bin/git",
				TaskID:             argv[2],
				PrivateStage:       argv[4],
				ProvisionalReceipt: argv[6],
			},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, receipt)
	}
	if len(argv) == 11 && argv[0] == "execute-task" && argv[1] == "--task" &&
		argv[3] == "--graph" &&
		argv[5] == "--task-io" &&
		argv[7] == "--proof-registry" &&
		argv[9] == "--private-stage" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		receipt, err := controller.ExecuteProductTask(
			context.Background(),
			controller.ProductTaskOptions{
				RepoRoot: repo, TaskID: argv[2], GraphPath: argv[4], TaskIOPath: argv[6],
				ProofPath: argv[8], PrivateStage: argv[10],
				InvocationArgv: append([]string{"v1-roadmap-exec"}, argv...),
			},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, receipt)
	}
	if len(argv) == 25 && argv[0] == "run-product-mutation-case" &&
		argv[1] == "--authority-manifest" &&
		argv[3] == "--task-graph" &&
		argv[5] == "--task-io" &&
		argv[7] == "--external-capabilities" &&
		argv[9] == "--proof-registry" &&
		argv[11] == "--evidence-contracts" &&
		argv[13] == "--proof-cases" &&
		argv[15] == "--task" &&
		argv[17] == "--case" &&
		argv[19] == "--private-stage" &&
		argv[21] == "--capability-receipt-root" &&
		argv[23] == "--raw-result" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		result, err := controller.RunProductMutationCase(
			context.Background(),
			controller.ProductMutationCaseOptions{
				RepoRoot: repo, AuthorityManifestPath: argv[2], TaskGraphPath: argv[4],
				TaskIOPath: argv[6], ExternalCapabilitiesPath: argv[8],
				ProofRegistryPath: argv[10], EvidenceContractsPath: argv[12],
				ProofCasesPath: argv[14], TaskID: argv[16], CaseID: argv[18],
				PrivateStage: argv[20], CapabilityReceiptRoot: argv[22], RawResult: argv[24],
			},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, result)
	}
	if len(argv) == 7 && argv[0] == "capture-bootstrap" && argv[1] == "--task" &&
		argv[3] == "--raw-root" &&
		argv[5] == "--out" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		out := argv[6]
		if !filepath.IsAbs(out) {
			out = filepath.Join(repo, filepath.FromSlash(out))
		}
		if argv[2] == "WK-EXE-06" {
			inputs := filepath.Join(
				repo,
				".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/bootstrap-trust-inputs.v1.json",
			)
			bundle, err := freeze.CaptureTrustBundleFiles(context.Background(), repo, inputs, out)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return writeCanonical(stdout, stderr, bundle)
		}
		envelope, err := controller.CaptureBootstrap(
			context.Background(),
			controller.CaptureBootstrapOptions{
				RepoRoot: repo,
				GitPath:  "/usr/bin/git",
				TaskID:   argv[2],
				RawRoot:  argv[4],
				Out:      out,
				Argv:     append([]string{"v1-roadmap-exec"}, argv...),
			},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, envelope)
	}
	if len(argv) == 9 && argv[0] == "run-bootstrap-mutation-corpus" && argv[1] == "--task" &&
		argv[3] == "--corpus" &&
		argv[5] == "--private-stage" &&
		argv[7] == "--raw-result" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		result, err := controller.RunBootstrapMutationCorpus(
			context.Background(),
			controller.MutationRunOptions{
				RepoRoot:     repo,
				GitPath:      "/usr/bin/git",
				TaskID:       argv[2],
				CorpusPath:   argv[4],
				PrivateStage: argv[6],
				RawResult:    argv[8],
			},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, result)
	}
	if len(argv) == 5 && argv[0] == "freeze" && argv[1] == "--capsule" &&
		argv[3] == "--verification-root" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		result, err := freeze.Run(
			context.Background(),
			freeze.Options{RepoRoot: repo, Capsule: argv[2], VerificationRoot: argv[4]},
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, result)
	}
	if len(argv) == 9 && argv[0] == "release-bootstrap-trust-ready" &&
		argv[1] == "--trust-inputs" &&
		argv[3] == "--trust-bundle" &&
		argv[5] == "--proof-seal" &&
		argv[7] == "--out" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		result, err := freeze.ReleaseTrustReadyFiles(repo, argv[2], argv[4], argv[6], argv[8])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, result)
	}
	if len(argv) == 9 && argv[0] == "acquire-bootstrap-trust-ready" &&
		argv[1] == "--trust-inputs" &&
		argv[3] == "--trust-bundle" &&
		argv[5] == "--proof-seal" &&
		argv[7] == "--receipt" {
		repo, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		result, err := freeze.AcquireTrustReadyFiles(repo, argv[2], argv[4], argv[6], argv[8])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeCanonical(stdout, stderr, result)
	}
	fmt.Fprintln(
		stderr,
		"usage: v1-roadmap-exec policy | execute-bootstrap-task --task WK-EXE-0N --private-stage ABS --provisional-receipt ABS | execute-task --task V1-NNN --graph PATH --task-io PATH --proof-registry PATH --private-stage ABS | run-product-mutation-case --authority-manifest PATH --task-graph PATH --task-io PATH --external-capabilities PATH --proof-registry PATH --evidence-contracts PATH --proof-cases PATH --task V1-NNN --case CASE --private-stage ABS --capability-receipt-root ABS --raw-result ABS | capture-bootstrap --task WK-EXE-0N --raw-root ABS --out PATH | run-bootstrap-mutation-corpus --task WK-EXE-05|06 --corpus PATH --private-stage ABS --raw-result ABS | freeze --capsule PATH --verification-root PATH | release-bootstrap-trust-ready --trust-inputs ABS --trust-bundle ABS --proof-seal ABS --out ABS | acquire-bootstrap-trust-ready --trust-inputs ABS --trust-bundle ABS --proof-seal ABS --receipt ABS",
	)
	return 2
}

func writePolicy(stdout, stderr io.Writer) int {
	payload := struct {
		Schema      string                       `json:"schema"`
		States      []controller.State           `json:"states"`
		Transitions []string                     `json:"transitions"`
		Profiles    map[string]scheduler.Profile `json:"profiles"`
		Outputs     []string                     `json:"transaction_outputs"`
	}{"tetra.v1.roadmap-exec-policy.v1", controller.States(), controller.Transitions(), scheduler.Profiles(), recovery.ActiveOutputPaths()}
	return writeCanonical(stdout, stderr, payload)
}

func writeCanonical(stdout, stderr io.Writer, payload any) int {
	encoded, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(append(jcs, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
