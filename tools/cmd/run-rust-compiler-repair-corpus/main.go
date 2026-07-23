package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	decisionID     = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	commandRowID   = "a46034c8f155a4b4a3e5e75eca4eae5cc588a889533646695a064f82e28c7adc"
	sysOpenat2     = 437
	sysMemfdCreate = 319
	sysExecveat    = 322
	atEmptyPath    = 0x1000
	maxCorpusBytes = 256 << 20
)

type options struct {
	cellFD, treeFD, stage2FD, stage3FD int
	llvmFD, corpusFD, resultFD         int
	jobs                               int
}

type openHow struct{ Flags, Mode, Resolve uint64 }

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(o.resultFD); err != nil {
		return err
	}
	cellRaw, err := contract.ReadFD(o.cellFD, 256<<20)
	if err != nil {
		return fail(o, "RUST_REPAIR_INCLUSION_MISSING", err, nil)
	}
	cell, err := contract.ValidateDocument(cellRaw, contract.SchemaPrefix+"native-build-receipt.v2.schema.json", 256<<20)
	if err != nil {
		return fail(o, "RUST_REPAIR_INCLUSION_MISSING", err, nil)
	}
	corpusRaw, err := contract.ReadFD(o.corpusFD, maxCorpusBytes)
	if err != nil {
		return fail(o, "RUST_REPAIR_FILE_MISMATCH", err, &cell)
	}
	corpus, err := contract.ValidateDocument(corpusRaw, contract.SchemaPrefix+"rust-repair-corpus.v1.schema.json", maxCorpusBytes)
	if err != nil {
		return fail(o, "RUST_REPAIR_FILE_MISMATCH", err, &cell)
	}
	receipt, err := executeCorpus(o, cell, corpus)
	if err != nil {
		return fail(o, classify(err), err, &cell)
	}
	receiptRaw := contract.Canonical(receipt)
	if _, err := contract.ValidateDocument(receiptRaw, contract.SchemaPrefix+"rust-repair-receipt.v1.schema.json", 16<<20); err != nil {
		return fail(o, "RUST_REPAIR_REGRESSION_FAILED", fmt.Errorf("output receipt contract violation: %w", err), &cell)
	}
	return contract.WriteNewFD(o.resultFD, receiptRaw)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("run-rust-compiler-repair-corpus", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.cellFD, "cell-receipt-fd", -1, "")
	flags.IntVar(&o.treeFD, "source-tree-fd", -1, "")
	flags.IntVar(&o.stage2FD, "stage2-rustc-fd", -1, "")
	flags.IntVar(&o.stage3FD, "stage3-rustc-fd", -1, "")
	flags.IntVar(&o.llvmFD, "cell-llvm-bin-root-fd", -1, "")
	flags.IntVar(&o.corpusFD, "corpus-fd", -1, "")
	flags.IntVar(&o.resultFD, "result-fd", -1, "")
	flags.IntVar(&o.jobs, "jobs", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("RUST_REPAIR_INCLUSION_MISSING: invalid argument grammar")
	}
	if o.cellFD != 3 || o.treeFD != 4 || o.stage2FD != 5 || o.stage3FD != 6 ||
		o.llvmFD != 7 || o.corpusFD != 8 || o.resultFD != 9 || o.jobs != 1 {
		return o, errors.New("RUST_REPAIR_INCLUSION_MISSING: descriptor profile mismatch")
	}
	return o, nil
}

func executeCorpus(o options, cell, corpus contract.Document) (map[string]any, error) {
	if err := requireDirectoryFD(o.treeFD, "source tree"); err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_FILE_MISMATCH: %w", err)
	}
	if err := requireDirectoryFD(o.llvmFD, "LLVM bin root"); err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_INCLUSION_MISSING: %w", err)
	}
	stageDigests := make(map[string]string)
	for name, fd := range map[string]int{"STAGE2": o.stage2FD, "STAGE3": o.stage3FD} {
		digest, err := executableDigest(fd)
		if err != nil {
			return nil, fmt.Errorf("RUST_REPAIR_INCLUSION_MISSING: %s: %w", name, err)
		}
		stageDigests[name] = digest
	}
	if err := contract.VerifyCount(corpus.Value, "file_binding_count", "file_bindings", 5); err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_FILE_MISMATCH: %w", err)
	}
	if err := contract.VerifyCount(corpus.Value, "test_row_count", "test_rows", 5); err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: %w", err)
	}
	bindings, _ := contract.Array(corpus.Value, "file_bindings")
	bindingByID := make(map[string]map[string]any, len(bindings))
	for _, raw := range bindings {
		binding, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("RUST_REPAIR_FILE_MISMATCH: file binding is not an object")
		}
		id, _ := contract.String(binding, "binding_id")
		path, _ := contract.String(binding, "path")
		content, err := readTreeFile(o.treeFD, path, 4<<20)
		if err != nil {
			return nil, fmt.Errorf("RUST_REPAIR_FILE_MISMATCH: %s: %w", path, err)
		}
		expectedBytes, _ := contract.Integer(binding, "bytes")
		expectedSHA, _ := contract.String(binding, "sha256")
		if len(content) != expectedBytes || contract.SHA256(content) != expectedSHA {
			return nil, fmt.Errorf("RUST_REPAIR_FILE_MISMATCH: %s identity mismatch", path)
		}
		bindingByID[id] = binding
	}
	tests, _ := contract.Array(corpus.Value, "test_rows")
	llvmResults := make([]any, 0, 4)
	stage2Results := make([]any, 0, 1)
	stage3Results := make([]any, 0, 1)
	var stage2Stdout, stage3Stdout string
	for _, raw := range tests {
		test, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("RUST_REPAIR_REGRESSION_FAILED: test row is not an object")
		}
		kind, _ := contract.String(test, "kind")
		bindingID, _ := contract.String(test, "source_binding")
		binding := bindingByID[bindingID]
		if binding == nil {
			return nil, errors.New("RUST_REPAIR_FILE_MISMATCH: test source binding absent")
		}
		path, _ := contract.String(binding, "path")
		content, err := readTreeFile(o.treeFD, path, 4<<20)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "LLVM_RUN_PIPELINE":
			stdout, stderr, exit, err := runLLVMPipeline(o, path)
			if err != nil || exit != 0 || !matchesExpectedOutput(test, stdout, stderr) {
				return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: LLVM pipeline: %s: %w", stderr, err)
			}
			llvmResults = append(llvmResults, resultRow(len(llvmResults), test, "LLVM", "LLVM_FD_ROOT", exit, stdout, stderr, "PIPELINE_PASS"))
		case "STAGE2_STAGE3_EXECUTION":
			var stderr string
			var exit int
			stage2Stdout, stderr, exit, err = compileAndRun(o.stage2FD, o.treeFD, path)
			if err != nil || exit != 0 || !matchesExpectedOutput(test, stage2Stdout, stderr) {
				return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: stage2: %s: %w", stderr, err)
			}
			stage3Stdout, stderr, exit, err = compileAndRun(o.stage3FD, o.treeFD, path)
			if err != nil || exit != 0 || !matchesExpectedOutput(test, stage3Stdout, stderr) {
				return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: stage3: %s: %w", stderr, err)
			}
			stage2Results = append(stage2Results, resultRow(0, test, "STAGE2", stageDigests["STAGE2"], 0, stage2Stdout, "", "EXACT_STDOUT"))
			stage3Results = append(stage3Results, resultRow(0, test, "STAGE3", stageDigests["STAGE3"], 0, stage3Stdout, "", "EXACT_STDOUT"))
		default:
			if err := semanticSourceCheck(kind, content); err != nil {
				return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: %w", err)
			}
			llvmResults = append(llvmResults, resultRow(len(llvmResults), test, "SOURCE", "INTERNAL:"+contract.ExecutableSHA256(), 0, "", "", "SOURCE_INVARIANT_PASS"))
		}
	}
	if len(llvmResults) != 4 || len(stage2Results) != 1 || len(stage3Results) != 1 || stage2Stdout != stage3Stdout {
		return nil, errors.New("RUST_REPAIR_REGRESSION_FAILED: result family cardinality or cross-stage equality mismatch")
	}
	cellID, err := contract.String(cell.Value, "cell")
	if err != nil || len(cellID) != 64 {
		return nil, errors.New("RUST_REPAIR_INCLUSION_MISSING: build receipt cell ID absent")
	}
	sourceTree, _ := contract.Object(corpus.Value, "source_tree")
	sourceRow, _ := contract.Object(sourceTree, "source_row")
	rustSource, _ := contract.String(sourceRow, "source_id")
	repairCommitSet, _ := contract.String(corpus.Value, "repair_commit_set")
	llvmGitlink, _ := contract.String(corpus.Value, "llvm_gitlink")
	llvmParts := strings.Split(llvmGitlink, ":")
	if len(llvmParts) != 4 {
		return nil, errors.New("RUST_REPAIR_COMMIT_MISMATCH: LLVM gitlink chain malformed")
	}
	receipt := map[string]any{
		"schema":      contract.SchemaPrefix + "rust-repair-receipt.v1.schema.json",
		"rust_source": rustSource, "rust_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452",
		"repair_commit_set": repairCommitSet, "llvm_gitlink": llvmGitlink, "llvm_tree": llvmParts[2],
		"file_bindings": bindings, "rust_ir_invariant": "FIRST_SCALAR_RANGE_EXACTLY_[0,3)",
		"regression_corpus": corpus.ObjectID, "llvm_results": llvmResults,
		"stage2_results": stage2Results, "stage3_results": stage3Results,
		"cross_stage_equality": []any{"STDOUT_SHA256=" + contract.SHA256([]byte(stage2Stdout)), "STAGE2_EQUALS_STAGE3"},
		"cell_id":              cellID,
		"limits":               contract.LimitProfile("RUST_REPAIR_EXECUTION_V1", 16<<20),
		"nonclaims":            contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION", "NO_PRODUCT_QUALIFICATION"}),
	}
	receipt["receipt_id"] = contract.ObjectID("tetra.release.rust-repair-receipt.v1", receipt)
	return receipt, nil
}

func semanticSourceCheck(kind string, content []byte) error {
	switch kind {
	case "SOURCE_STRUCTURE":
		if !bytes.Contains(content, []byte("DAGCombiner")) || !bytes.Contains(content, []byte("isGuaranteedNotToBePoison")) {
			return errors.New("DAGCombiner repair structure absent")
		}
	case "RUST_IR_SCALAR_RANGE":
		if !bytes.Contains(content, []byte(`range\(i16 0, 3\)`)) {
			return errors.New("first scalar [0,3) range assertion absent")
		}
	case "RUST_ABI_BOOL_RANGE":
		if !bytes.Contains(content, []byte("WrappingRange { start: 0, end: 1 }")) {
			return errors.New("bool-like 0 through 1 range absent")
		}
	default:
		return fmt.Errorf("unrecognized corpus test kind %s", kind)
	}
	return nil
}

func runLLVMPipeline(o options, sourcePath string) (string, string, int, error) {
	source, err := openBeneath(o.treeFD, sourcePath, syscall.O_RDONLY)
	if err != nil {
		return "", "", -1, err
	}
	defer source.Close()
	llc, err := openTool(o.llvmFD, "llc")
	if err != nil {
		return "", "", -1, err
	}
	defer llc.Close()
	fileCheck, err := openTool(o.llvmFD, "FileCheck")
	if err != nil {
		return "", "", -1, err
	}
	defer fileCheck.Close()
	llcOut, llcErr, exit, err := execDescriptor(llc, []string{"llc", "/proc/self/fd/4", "-mtriple=x86_64-unknown-linux-gnu", "-o", "-"}, []*os.File{source}, nil)
	if err != nil || exit != 0 {
		return llcOut, llcErr, exit, err
	}
	checkOut, checkErr, exit, err := execDescriptor(fileCheck, []string{"FileCheck", "/proc/self/fd/4"}, []*os.File{source}, strings.NewReader(llcOut))
	return checkOut, checkErr, exit, err
}

func compileAndRun(rustcFD, treeFD int, sourcePath string) (string, string, int, error) {
	source, err := openBeneath(treeFD, sourcePath, syscall.O_RDONLY)
	if err != nil {
		return "", "", -1, err
	}
	defer source.Close()
	rustc := os.NewFile(uintptr(rustcFD), "rustc")
	if rustc == nil {
		return "", "", -1, errors.New("rustc descriptor invalid")
	}
	output, err := memfd("tetra-rust-repair")
	if err != nil {
		return "", "", -1, err
	}
	defer output.Close()
	if err := output.Chmod(0o700); err != nil {
		return "", "", -1, err
	}
	args := []string{"rustc", "/proc/self/fd/4", "-Copt-level=3", "-Ccodegen-units=1", "-Cdebuginfo=0", "-Cpanic=abort", "-Ctarget-cpu=x86-64-v2", "--edition=2024", "-o", "/proc/self/fd/5"}
	_, stderr, exit, err := execDescriptor(rustc, args, []*os.File{source, output}, nil)
	if err != nil || exit != 0 {
		return "", stderr, exit, err
	}
	return execDescriptor(output, []string{"tetra-rust-repair"}, nil, nil)
}

func execDescriptor(target *os.File, argv []string, extra []*os.File, stdin io.Reader) (string, string, int, error) {
	command := exec.Command("/proc/self/exe", "__tetra_execveat", argv[0])
	command.Args = append(command.Args, argv[1:]...)
	command.ExtraFiles = append([]*os.File{target}, extra...)
	command.Env = []string{"LC_ALL=C", "LANG=C", "TZ=UTC", "HOME=/nonexistent", "PATH=", "SOURCE_DATE_EPOCH=1783990773"}
	command.Stdin = stdin
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	exit := 0
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			exit = exitError.ExitCode()
		} else {
			exit = -1
		}
	}
	return stdout.String(), stderr.String(), exit, err
}

func execveatHelper(argv []string) error {
	if len(argv) == 0 {
		return errors.New("execveat argv absent")
	}
	path := []byte{0}
	args, err := cStrings(argv)
	if err != nil {
		return err
	}
	environment, err := cStrings(os.Environ())
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(sysExecveat, 3, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&args[0])), uintptr(unsafe.Pointer(&environment[0])), atEmptyPath, 0)
	return errno
}

func cStrings(values []string) ([]*byte, error) {
	result := make([]*byte, len(values)+1)
	for index, value := range values {
		pointer, err := syscall.BytePtrFromString(value)
		if err != nil {
			return nil, err
		}
		result[index] = pointer
	}
	return result, nil
}

func resultRow(ordinal int, test map[string]any, stage, tool string, exit int, stdout, stderr, semantic string) map[string]any {
	testID, _ := contract.String(test, "row_id")
	body := map[string]any{
		"ordinal": ordinal, "test_row_id": testID, "stage": stage, "tool_binding": tool,
		"exit_status": exit, "stdout": streamDescriptor(stdout), "stderr": streamDescriptor(stderr),
		"semantic_result": semantic, "result": "PASS",
	}
	body["row_id"] = contract.ObjectID("tetra.release.rust-repair-result-row.v1", body)
	return body
}

func streamDescriptor(value string) string {
	return fmt.Sprintf("SHA256=%s;BYTES=%d", contract.SHA256([]byte(value)), len(value))
}

func matchesExpectedOutput(test map[string]any, stdout, stderr string) bool {
	expectedStdout, err := contract.Array(test, "expected_stdout")
	if err != nil {
		return false
	}
	expectedStderr, err := contract.Array(test, "expected_stderr")
	if err != nil {
		return false
	}
	return strings.Join(stringItems(expectedStdout), "") == stdout && strings.Join(stringItems(expectedStderr), "") == stderr
}

func stringItems(values []any) []string {
	result := make([]string, len(values))
	for index, value := range values {
		item, ok := value.(string)
		if !ok {
			return nil
		}
		result[index] = item
	}
	return result
}

func readTreeFile(rootFD int, path string, limit int) ([]byte, error) {
	file, err := openBeneath(rootFD, path, syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil || len(raw) > limit {
		return nil, errors.New("source file byte limit exceeded")
	}
	return raw, nil
}

func openTool(rootFD int, name string) (*os.File, error) {
	for _, path := range []string{name, "bin/" + name} {
		file, err := openBeneath(rootFD, path, syscall.O_RDONLY)
		if err == nil {
			return file, nil
		}
	}
	return nil, fmt.Errorf("LLVM tool %s absent", name)
}

func openBeneath(directoryFD int, relative string, flags int) (*os.File, error) {
	if relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, "..") || strings.IndexByte(relative, 0) >= 0 {
		return nil, errors.New("unsafe relative path")
	}
	path := append([]byte(relative), 0)
	how := openHow{Flags: uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW), Resolve: 0x08 | 0x04 | 0x02}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(directoryFD), uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, relative), nil
}

func requireDirectoryFD(fd int, name string) error {
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		return errors.New(name + " descriptor invalid")
	}
	info, err := file.Stat()
	if err != nil || !info.IsDir() {
		return errors.New(name + " is not a directory")
	}
	return nil
}

func executableDigest(fd int) (string, error) {
	file := os.NewFile(uintptr(fd), "executable")
	if file == nil {
		return "", errors.New("executable descriptor invalid")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", errors.New("descriptor is not a regular executable")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	hash := contract.SHA256
	raw, err := io.ReadAll(io.LimitReader(file, 1<<30))
	if err != nil {
		return "", err
	}
	return hash(raw), nil
}

func memfd(name string) (*os.File, error) {
	raw := append([]byte(name), 0)
	fd, _, errno := syscall.Syscall(sysMemfdCreate, uintptr(unsafe.Pointer(&raw[0])), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, name), nil
}

func classify(err error) string {
	classes := []string{"RUST_REPAIR_COMMIT_MISMATCH", "RUST_REPAIR_FILE_MISMATCH", "RUST_REPAIR_INCLUSION_MISSING", "RUST_REPAIR_REGRESSION_FAILED"}
	sort.Strings(classes)
	for _, class := range classes {
		if strings.Contains(err.Error(), class) {
			return class
		}
	}
	return "RUST_REPAIR_REGRESSION_FAILED"
}

func fail(o options, class string, cause error, cell *contract.Document) error {
	inputSet := contract.SHA256([]byte(cause.Error()))
	if cell != nil {
		inputSet = contract.OrderedDigest("tetra.release.rust-repair-receipt.v1.input-ids", []any{cell.ObjectID})
	}
	receipt := contract.FailureReceipt(decisionID, "run-rust-compiler-repair-corpus", commandRowID, class, inputSet, cause.Error())
	_ = contract.WriteNewFD(o.resultFD, contract.Canonical(receipt))
	return fmt.Errorf("%s: %w", class, cause)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "__tetra_execveat" {
		if err := execveatHelper(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(127)
		}
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
