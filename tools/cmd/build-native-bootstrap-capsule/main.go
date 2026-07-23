package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
	phase "tetra_language/tools/internal/nativebootstrapphase"
)

const (
	decisionID   = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	commandRowID = "a0775be238154ff74d503d257148c4bda21a3ae99d7bc2e0728b0039d8c47b97"
	sysOpenat2   = 437
	sysExecveat  = 322
	atEmptyPath  = 0x1000
)

type options struct{ recipeFD, sourceLockFD, matrixFD, patchFD, outputFD, jobs int }
type openHow struct{ Flags, Mode, Resolve uint64 }
type mappedFD struct {
	child int
	file  *os.File
}

func run(args []string) (err error) {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	recipeV3, err := readDocument(o.recipeFD, "native-bootstrap-recipe.v3.schema.json", 64<<20)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	sourceLock, err := readDocument(o.sourceLockFD, "native-bootstrap-source-lock.v2.schema.json", 512<<20)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	matrix, err := readDocument(o.matrixFD, "phase-p-matrix.v3.schema.json", 16<<20)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	patchTree, err := phase.Scan(o.patchFD)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	patches, err := patchTree.Exactly(contract.SchemaPrefix+"native-patch-set.v1.schema.json", 1)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	recipe, err := contract.DeriveRecipeV2(recipeV3.Value, sourceLock.Value)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if err := validateRecipe(recipe, sourceLock.Value, matrix.Value, patches[0].Document.Value); err != nil {
		return err
	}
	root := os.NewFile(uintptr(o.outputFD), "phase-p-output-root")
	if root == nil {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: output root descriptor invalid")
	}
	info, err := root.Stat()
	if err != nil || !info.IsDir() {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: output root is not a directory")
	}
	entries, err := root.ReadDir(-1)
	if err != nil || len(entries) != 0 {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: output root is not empty")
	}
	attempt := ".attempt-" + contract.OrderedDigest("tetra.release.native-build-attempt.v1", []any{recipeV3.ObjectID, sourceLock.ObjectID, matrix.ObjectID})
	if err := syscall.Mkdirat(o.outputFD, attempt, 0o700); err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: create attempt: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = removeTreeAt(o.outputFD, attempt)
		}
	}()
	attemptDir, err := openBeneath(o.outputFD, attempt, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer attemptDir.Close()
	rows, _ := contract.Array(matrix.Value, "rows")
	commands, _ := contract.Array(recipe, "command_rows")
	for _, raw := range rows {
		row := raw.(map[string]any)
		alias, err := cellAlias(row)
		if err != nil {
			return err
		}
		if err := syscall.Mkdirat(int(attemptDir.Fd()), alias, 0o700); err != nil {
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: cell staging: %w", err)
		}
		cell, err := openBeneath(int(attemptDir.Fd()), alias, syscall.O_RDONLY|syscall.O_DIRECTORY)
		if err != nil {
			return err
		}
		for _, commandRaw := range commands {
			command := commandRaw.(map[string]any)
			if err := executeRecipeCommand(command, cell); err != nil {
				cell.Close()
				return err
			}
		}
		if err := cell.Sync(); err != nil {
			cell.Close()
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: cell fsync: %w", err)
		}
		cell.Close()
	}
	if err := attemptDir.Sync(); err != nil {
		return err
	}
	if err := verifyBuildClosure(int(attemptDir.Fd()), matrix.Value); err != nil {
		return err
	}
	for _, raw := range rows {
		alias, _ := cellAlias(raw.(map[string]any))
		if err := renameNoReplace(int(attemptDir.Fd()), alias, o.outputFD, alias); err != nil {
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: install cell: %w", err)
		}
	}
	for _, name := range []string{"capsule.v2.json"} {
		if err := renameNoReplace(int(attemptDir.Fd()), name, o.outputFD, name); err != nil {
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: install %s: %w", name, err)
		}
	}
	if err := root.Sync(); err != nil {
		return err
	}
	if err := removeDirectoryAt(o.outputFD, attempt); err != nil {
		return err
	}
	if err := root.Sync(); err != nil {
		return err
	}
	committed = true
	return nil
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("build-native-bootstrap-capsule", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.recipeFD, "recipe-fd", -1, "")
	flags.IntVar(&o.sourceLockFD, "source-lock-fd", -1, "")
	flags.IntVar(&o.matrixFD, "matrix-fd", -1, "")
	flags.IntVar(&o.patchFD, "patch-root-fd", -1, "")
	flags.IntVar(&o.outputFD, "output-root-fd", -1, "")
	flags.IntVar(&o.jobs, "jobs", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("NATIVE_BUILD_DAG_MISMATCH: invalid argument grammar")
	}
	if o.recipeFD != 3 || o.sourceLockFD != 4 || o.matrixFD != 5 || o.patchFD != 10 || o.outputFD != 11 || o.jobs != 1 {
		return o, errors.New("NATIVE_BUILD_DAG_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}
func readDocument(fd int, name string, limit int) (contract.Document, error) {
	raw, err := contract.ReadFD(fd, limit)
	if err != nil {
		return contract.Document{}, err
	}
	return contract.ValidateDocument(raw, contract.SchemaPrefix+name, limit)
}

func validateRecipe(recipe, sourceLock, matrix, patchSet map[string]any) error {
	if recipe["decision_id"] != sourceLock["decision_id"] || matrix["decision_id"] != sourceLock["decision_id"] {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: authority decision mismatch")
	}
	if !bytes.Equal(contract.Canonical(recipe["source_rows"]), contract.Canonical(sourceLock["rows"])) || !bytes.Equal(contract.Canonical(recipe["patch_set"]), contract.Canonical(patchSet)) {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: recipe input closure mismatch")
	}
	if err := contract.VerifyCount(matrix, "row_count", "rows", 8); err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if err := contract.VerifyCount(recipe, "command_row_count", "command_rows", -1); err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	commands, _ := contract.Array(recipe, "command_rows")
	if len(commands) == 0 {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: recipe contains no executable build commands")
	}
	for index, raw := range commands {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("NATIVE_BUILD_DAG_MISMATCH: invalid command row")
		}
		ordinal, _ := contract.Integer(row, "ordinal")
		if ordinal != index {
			return errors.New("NATIVE_BUILD_DAG_MISMATCH: command order differs")
		}
		if err := contract.VerifyCount(row, "read_count", "reads", -1); err != nil {
			return err
		}
		if err := contract.VerifyCount(row, "write_count", "writes", -1); err != nil {
			return err
		}
		if containsShell(row) {
			return errors.New("NATIVE_BUILD_DAG_MISMATCH: shell or PATH syntax rejected")
		}
	}
	return nil
}

func containsShell(row map[string]any) bool {
	argv, _ := contract.Array(row, "argv")
	for _, value := range argv {
		item, _ := value.(string)
		if strings.ContainsAny(item, ";|`\n") || strings.Contains(item, "$(") {
			return true
		}
	}
	executable, _ := contract.Object(row, "executable")
	path, _ := contract.String(executable, "path")
	return path == "" || !strings.Contains(path, "/")
}

func executeRecipeCommand(row map[string]any, cell *os.File) error {
	executable, err := contract.Object(row, "executable")
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	path, _ := contract.String(executable, "path")
	target, err := openNamespace(path, syscall.O_RDONLY)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: executable %s: %w", path, err)
	}
	defer target.Close()
	raw, err := io.ReadAll(io.LimitReader(target, 1<<30+1))
	if err != nil || len(raw) > 1<<30 {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: executable byte limit")
	}
	expectedBytes, _ := contract.Integer(executable, "bytes")
	expectedSHA, _ := contract.String(executable, "sha256")
	if len(raw) != expectedBytes || contract.SHA256(raw) != expectedSHA {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: executable identity mismatch")
	}
	if _, err := target.Seek(0, io.SeekStart); err != nil {
		return err
	}
	fdRows, _ := contract.Array(row, "fd_map")
	reads, _ := contract.Array(row, "reads")
	writes, _ := contract.Array(row, "writes")
	readIndex, writeIndex := 0, 0
	mappings := make([]mappedFD, 0, len(fdRows))
	defer func() {
		for _, mapping := range mappings {
			mapping.file.Close()
		}
	}()
	for _, rawFD := range fdRows {
		fdRow := rawFD.(map[string]any)
		child, _ := contract.Integer(fdRow, "fd")
		if child < 3 {
			return errors.New("NATIVE_BUILD_DAG_MISMATCH: reserved child fd")
		}
		direction, _ := contract.String(fdRow, "direction")
		var file *os.File
		switch direction {
		case "READ":
			if readIndex >= len(reads) {
				return errors.New("NATIVE_BUILD_DAG_MISMATCH: fd/read mismatch")
			}
			name := reads[readIndex].(string)
			readIndex++
			file, err = openNamespace(name, syscall.O_RDONLY)
		case "WRITE":
			if writeIndex >= len(writes) {
				return errors.New("NATIVE_BUILD_DAG_MISMATCH: fd/write mismatch")
			}
			name := writes[writeIndex].(string)
			writeIndex++
			file, err = createBeneath(int(cell.Fd()), name)
		default:
			return errors.New("NATIVE_BUILD_DAG_MISMATCH: mixed fd direction rejected")
		}
		if err != nil {
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: fd materialization: %w", err)
		}
		mappings = append(mappings, mappedFD{child, file})
	}
	if readIndex != len(reads) || writeIndex != len(writes) {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: unbound declared IO")
	}
	argvValues, _ := contract.Array(row, "argv")
	argv := make([]string, len(argvValues))
	for i := range argvValues {
		argv[i] = argvValues[i].(string)
	}
	environmentRows, _ := contract.Array(row, "environment")
	environment := make([]string, len(environmentRows))
	for i, value := range environmentRows {
		item := value.(map[string]any)
		name, _ := contract.String(item, "name")
		val, _ := contract.String(item, "value")
		environment[i] = name + "=" + val
	}
	stdout, stderr, exit, err := execMapped(target, argv, environment, mappings)
	if err != nil || exit != 0 {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: command exit=%d stdout=%q stderr=%q: %w", exit, bounded(stdout), bounded(stderr), err)
	}
	if stdout != "" || stderr != "" {
		return errors.New("NATIVE_BUILD_DAG_MISMATCH: undeclared command stream output")
	}
	return nil
}

func execMapped(target *os.File, argv, environment []string, mappings []mappedFD) (string, string, int, error) {
	command := exec.Command("/proc/self/exe", "__tetra_exec_mapped")
	extra := []*os.File{target}
	specs := make([]string, len(mappings))
	sort.Slice(mappings, func(i, j int) bool { return mappings[i].child < mappings[j].child })
	for i, mapping := range mappings {
		extra = append(extra, mapping.file)
		specs[i] = strconv.Itoa(mapping.child)
	}
	command.Args = append(command.Args, specs...)
	command.Args = append(command.Args, "--")
	command.Args = append(command.Args, argv...)
	command.ExtraFiles = extra
	command.Env = environment
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exit = ee.ExitCode()
		} else {
			exit = -1
		}
	}
	return stdout.String(), stderr.String(), exit, err
}
func execMappedHelper(args []string) error {
	separator := -1
	for i, arg := range args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 || separator+1 >= len(args) {
		return errors.New("mapped exec grammar")
	}
	target, err := duplicateHigh(3, 256)
	if err != nil {
		return err
	}
	defer syscall.Close(target)
	high := make([]int, separator)
	for i, value := range args[:separator] {
		child, err := strconv.Atoi(value)
		if err != nil {
			return err
		}
		duplicate, err := duplicateHigh(4+i, 512+i)
		if err != nil {
			return err
		}
		high[i] = duplicate
		defer syscall.Close(duplicate)
		if child < 3 {
			return errors.New("reserved mapped fd")
		}
	}
	for i, value := range args[:separator] {
		child, _ := strconv.Atoi(value)
		if err := syscall.Dup2(high[i], child); err != nil {
			return err
		}
	}
	argv := args[separator+1:]
	return execveat(target, argv, os.Environ())
}
func execveat(fd int, argv, env []string) error {
	path := []byte{0}
	arguments, err := cStrings(argv)
	if err != nil {
		return err
	}
	environment, err := cStrings(env)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(sysExecveat, uintptr(fd), uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&arguments[0])), uintptr(unsafe.Pointer(&environment[0])), atEmptyPath, 0)
	return errno
}
func cStrings(values []string) ([]*byte, error) {
	result := make([]*byte, len(values)+1)
	for i, value := range values {
		pointer, err := syscall.BytePtrFromString(value)
		if err != nil {
			return nil, err
		}
		result[i] = pointer
	}
	return result, nil
}

func verifyBuildClosure(fd int, matrix map[string]any) error {
	tree, err := phase.Scan(fd)
	if err != nil {
		return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	for name, count := range map[string]int{"native-build-receipt.v2.schema.json": 8, "output-manifest.v2.schema.json": 8, "native-bootstrap-capsule.v2.schema.json": 1} {
		if _, err := tree.Exactly(contract.SchemaPrefix+name, count); err != nil {
			return fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
		}
	}
	buildEntries, _ := tree.Exactly(contract.SchemaPrefix+"native-build-receipt.v2.schema.json", 8)
	expected := map[string]bool{}
	rows, _ := contract.Array(matrix, "rows")
	for _, raw := range rows {
		id, _ := contract.String(raw.(map[string]any), "cell_id")
		expected[id] = true
	}
	for _, entry := range buildEntries {
		id, _ := contract.String(entry.Document.Value, "cell")
		if !expected[id] {
			return errors.New("RUST_CROSS_CELL_MISMATCH: build cell differs")
		}
		delete(expected, id)
	}
	if len(expected) != 0 {
		return errors.New("RUST_CROSS_CELL_MISMATCH: missing build cell")
	}
	return nil
}
func cellAlias(row map[string]any) (string, error) {
	backing, err := contract.String(row, "backing_root")
	if err != nil {
		return "", err
	}
	alias := filepath.Base(filepath.Dir(backing))
	if alias == "" || alias == "." || alias == "/" || strings.Contains(alias, "..") {
		return "", errors.New("NATIVE_BUILD_DAG_MISMATCH: unsafe cell alias")
	}
	return alias, nil
}
func createBeneath(rootFD int, path string) (*os.File, error) {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
		return nil, errors.New("unsafe output path")
	}
	parts := strings.Split(path, "/")
	directoryFD := rootFD
	opened := []*os.File{}
	defer func() {
		for _, file := range opened {
			file.Close()
		}
	}()
	for _, part := range parts[:len(parts)-1] {
		child, err := openBeneath(directoryFD, part, syscall.O_RDONLY|syscall.O_DIRECTORY)
		if errors.Is(err, syscall.ENOENT) {
			if err := syscall.Mkdirat(directoryFD, part, 0o700); err != nil {
				return nil, err
			}
			child, err = openBeneath(directoryFD, part, syscall.O_RDONLY|syscall.O_DIRECTORY)
		}
		if err != nil {
			return nil, err
		}
		opened = append(opened, child)
		directoryFD = int(child.Fd())
	}
	return openBeneath(directoryFD, parts[len(parts)-1], syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL)
}
func openBeneath(rootFD int, path string, flags int) (*os.File, error) {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
		return nil, errors.New("unsafe relative path")
	}
	raw := append([]byte(path), 0)
	mode := uint64(0)
	if flags&syscall.O_CREAT != 0 {
		mode = 0o600
	}
	how := openHow{Flags: uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW), Mode: mode, Resolve: 0x08 | 0x04 | 0x02}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(rootFD), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, path), nil
}
func openNamespace(path string, flags int) (*os.File, error) {
	if path == "" || strings.Contains(path, "..") {
		return nil, errors.New("unsafe namespace path")
	}
	raw := append([]byte(path), 0)
	how := openHow{Flags: uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW), Resolve: 0x04 | 0x02}
	fd, _, errno := syscall.Syscall6(sysOpenat2, ^uintptr(99), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, path), nil
}
func renameNoReplace(oldFD int, old string, newFD int, new string) error {
	const sysRenameat2 = 316
	oldRaw := append([]byte(old), 0)
	newRaw := append([]byte(new), 0)
	_, _, errno := syscall.Syscall6(sysRenameat2, uintptr(oldFD), uintptr(unsafe.Pointer(&oldRaw[0])), uintptr(newFD), uintptr(unsafe.Pointer(&newRaw[0])), 1, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
func duplicateHigh(fd, minimum int) (int, error) {
	const fDupfdCloexec = 1030
	result, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), fDupfdCloexec, uintptr(minimum))
	if errno != 0 {
		return -1, errno
	}
	return int(result), nil
}
func removeDirectoryAt(rootFD int, name string) error {
	const (
		sysUnlinkat = 263
		atRemovedir = 0x200
	)
	raw := append([]byte(name), 0)
	_, _, errno := syscall.Syscall(sysUnlinkat, uintptr(rootFD), uintptr(unsafe.Pointer(&raw[0])), atRemovedir)
	if errno != 0 {
		return errno
	}
	return nil
}
func removeTreeAt(rootFD int, name string) error {
	directory, err := openBeneath(rootFD, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return nil
		}
		return err
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		directory.Close()
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			directory.Close()
			return errors.New("staging symlink rejected during cleanup")
		}
		if entry.IsDir() {
			if err := removeTreeAt(int(directory.Fd()), entry.Name()); err != nil {
				directory.Close()
				return err
			}
		} else if err := syscall.Unlinkat(int(directory.Fd()), entry.Name()); err != nil {
			directory.Close()
			return err
		}
	}
	directory.Close()
	return removeDirectoryAt(rootFD, name)
}
func bounded(value string) string {
	if len(value) > 1024 {
		return value[:1024]
	}
	return value
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "__tetra_exec_mapped" {
		if err := execMappedHelper(os.Args[2:]); err != nil {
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
