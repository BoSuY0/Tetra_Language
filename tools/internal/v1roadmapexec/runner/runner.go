// Package runner validates immutable executable bindings and constructs the
// reserved hermetic environment used by confined launchers.
package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type codedError struct{ code, message string }

func (err *codedError) Error() string { return err.code + ": " + err.message }
func (err *codedError) Code() string  { return err.code }

func ErrorCode(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

type Spec struct {
	ExecutablePath   string
	Binding          ExecutableBindingV1
	Argv             []string
	CacheRoot        string
	SourceDateEpoch  int64
	ExtraEnv         map[string]string
	PerProcessNOFILE uint64
	PIDs             uint64
}

type Plan struct {
	ExecutablePath   string              `json:"executable_path"`
	Binding          ExecutableBindingV1 `json:"executable_binding"`
	Argv             []string            `json:"argv"`
	Environment      []string            `json:"environment"`
	PerProcessNOFILE uint64              `json:"per_process_nofile"`
	PIDs             uint64              `json:"pids"`
}

type ExecutableBindingV1 struct {
	ExecutableID            string   `json:"executable_id"`
	TargetOS                string   `json:"target_os"`
	TargetArch              string   `json:"target_arch"`
	ObjectSHA256            string   `json:"object_sha256"`
	SourceTreeSHA256        string   `json:"source_tree_sha256"`
	BuildRecipeSHA256       string   `json:"build_recipe_sha256"`
	Format                  string   `json:"format"`
	InterpreterOrLoaderID   *string  `json:"interpreter_or_loader_id"`
	DependencyObjectIDs     []string `json:"dependency_object_ids"`
	SubprocessExecutableIDs []string `json:"subprocess_executable_ids"`
	ConfigurationObjectIDs  []string `json:"configuration_object_ids"`
	CABundleObjectID        string   `json:"ca_bundle_object_id"`
	CapsuleTreeSHA256       string   `json:"capsule_tree_sha256"`
	ProducerReceiptSHA256   string   `json:"producer_receipt_sha256"`
}

var reservedEnvironment = map[string]string{
	"PATH": "/capsule/bin", "HOME": "/task/home", "TMPDIR": "/task/tmp",
	"GOMODCACHE": "/capsule/go/pkg/mod", "GOENV": "off", "GOTOOLCHAIN": "local", "GOPROXY": "off", "GOSUMDB": "off",
	"LANG": "C.UTF-8", "LC_ALL": "C.UTF-8", "TZ": "UTC", "TZDIR": "/capsule/share/zoneinfo",
	"SSL_CERT_FILE": "/capsule/ca/ca-bundle.pem", "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null",
	"GIT_OPTIONAL_LOCKS": "0", "GIT_TERMINAL_PROMPT": "0", "PYTHONHASHSEED": "0", "PYTHONDONTWRITEBYTECODE": "1",
	"PYTHONNOUSERSITE": "1", "PYTHONUTF8": "1", "PYTHONSAFEPATH": "1",
}

func DigestRegularExecutable(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", &codedError{"EXECUTABLE_AMBIENT_LOOKUP", "executable path must be absolute"}
	}
	if err := rejectSymlinkComponents(path); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", &codedError{"EXECUTABLE_BINDING_MISMATCH", "executable is not a non-symlink regular executable"}
	}
	file, err := os.Open(path)
	if err != nil {
		return "", &codedError{"EXECUTABLE_BINDING_MISMATCH", err.Error()}
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", &codedError{"EXECUTABLE_BINDING_MISMATCH", err.Error()}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func BuildPlan(spec Spec) (Plan, error) {
	digest, err := DigestRegularExecutable(spec.ExecutablePath)
	if err != nil {
		return Plan{}, err
	}
	if err := validateExecutableBinding(spec.Binding); err != nil {
		return Plan{}, err
	}
	if digest != spec.Binding.ObjectSHA256 {
		return Plan{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "executable bytes differ from binding"}
	}
	if len(spec.Argv) == 0 || spec.Argv[0] == "" {
		return Plan{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "argv must be a nonempty vector"}
	}
	for _, argument := range spec.Argv {
		if strings.ContainsRune(argument, 0) {
			return Plan{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "argv contains NUL"}
		}
	}
	if spec.PerProcessNOFILE == 0 || spec.PerProcessNOFILE > 1024 || spec.PIDs == 0 || spec.PIDs > 512 {
		return Plan{}, &codedError{"CONFINEMENT_UNAVAILABLE", "P44 process limits are invalid"}
	}
	if !filepath.IsAbs(spec.CacheRoot) || isTmpfsPath(spec.CacheRoot) {
		return Plan{}, &codedError{"CACHE_ROOT_INVALID", "attempt cache must be absolute persistent executor storage"}
	}
	environment := make(map[string]string, len(reservedEnvironment)+len(spec.ExtraEnv)+3)
	for key, value := range reservedEnvironment {
		environment[key] = value
	}
	environment["XDG_CACHE_HOME"] = "/task-cache/xdg"
	environment["GOCACHE"] = "/task-cache/go-build"
	environment["SOURCE_DATE_EPOCH"] = strconv.FormatInt(spec.SourceDateEpoch, 10)
	for key, value := range spec.ExtraEnv {
		if _, reserved := environment[key]; reserved {
			return Plan{}, &codedError{"RESERVED_ENV_OVERRIDE", fmt.Sprintf("%s is controller-owned", key)}
		}
		if !strings.HasPrefix(key, "TETRA_") || key == "TETRA_CAP_BROKER_FD" || key == "TETRA_POLICY_PROXY_FD" || !validEnvKey(key) || strings.ContainsRune(value, 0) {
			return Plan{}, &codedError{"ENV_UNDECLARED", fmt.Sprintf("%s is not an allowed typed environment row", key)}
		}
		environment[key] = value
	}
	rows := make([]string, 0, len(environment))
	for key, value := range environment {
		rows = append(rows, key+"="+value)
	}
	sort.Strings(rows)
	return Plan{ExecutablePath: spec.ExecutablePath, Binding: cloneBinding(spec.Binding), Argv: append([]string(nil), spec.Argv...), Environment: rows, PerProcessNOFILE: spec.PerProcessNOFILE, PIDs: spec.PIDs}, nil
}

func validateExecutableBinding(binding ExecutableBindingV1) error {
	if !boundedID(binding.ExecutableID) || binding.TargetOS != "linux" || binding.TargetArch != "x86_64" ||
		!lowerHexSHA256(binding.ObjectSHA256) || !lowerHexSHA256(binding.SourceTreeSHA256) ||
		!lowerHexSHA256(binding.BuildRecipeSHA256) || !lowerHexSHA256(binding.CapsuleTreeSHA256) ||
		!lowerHexSHA256(binding.ProducerReceiptSHA256) || !boundedID(binding.CABundleObjectID) {
		return &codedError{"EXECUTABLE_BINDING_MISMATCH", "binding identity, target or digest is invalid"}
	}
	switch binding.Format {
	case "ELF_STATIC":
		if binding.InterpreterOrLoaderID != nil {
			return &codedError{"EXECUTABLE_BINDING_MISMATCH", "static ELF cannot name an interpreter or loader"}
		}
	case "ELF_DYNAMIC", "INTERPRETER":
		if binding.InterpreterOrLoaderID == nil || !boundedID(*binding.InterpreterOrLoaderID) {
			return &codedError{"EXECUTABLE_BINDING_MISMATCH", "dynamic/interpreter binding requires an exact capsule loader object"}
		}
	default:
		return &codedError{"EXECUTABLE_BINDING_MISMATCH", "executable format is not closed"}
	}
	for _, values := range [][]string{binding.DependencyObjectIDs, binding.SubprocessExecutableIDs, binding.ConfigurationObjectIDs} {
		if !sortedUniqueIDs(values) {
			return &codedError{"EXECUTABLE_BINDING_MISMATCH", "binding closures must be sorted unique bounded IDs"}
		}
	}
	return nil
}

func cloneBinding(binding ExecutableBindingV1) ExecutableBindingV1 {
	result := binding
	result.DependencyObjectIDs = append([]string(nil), binding.DependencyObjectIDs...)
	result.SubprocessExecutableIDs = append([]string(nil), binding.SubprocessExecutableIDs...)
	result.ConfigurationObjectIDs = append([]string(nil), binding.ConfigurationObjectIDs...)
	if binding.InterpreterOrLoaderID != nil {
		value := *binding.InterpreterOrLoaderID
		result.InterpreterOrLoaderID = &value
	}
	return result
}

func lowerHexSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func boundedID(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	for index, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (index > 0 && strings.ContainsRune("._:/-", r)) {
			continue
		}
		return false
	}
	return true
}

func sortedUniqueIDs(values []string) bool {
	for index, value := range values {
		if !boundedID(value) || (index > 0 && values[index-1] >= value) {
			return false
		}
	}
	return true
}

func rejectSymlinkComponents(path string) error {
	clean := filepath.Clean(path)
	current := string(filepath.Separator)
	for _, component := range strings.Split(strings.TrimPrefix(clean, string(filepath.Separator)), string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return &codedError{"EXECUTABLE_BINDING_MISMATCH", err.Error()}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return &codedError{"EXECUTABLE_BINDING_MISMATCH", "executable path contains a symlink"}
		}
	}
	return nil
}

func isTmpfsPath(path string) bool {
	clean := filepath.Clean(path)
	return clean == "/tmp" || strings.HasPrefix(clean, "/tmp/") || clean == "/dev/shm" || strings.HasPrefix(clean, "/dev/shm/")
}

func validEnvKey(key string) bool {
	for index, r := range key {
		if (r >= 'A' && r <= 'Z') || r == '_' || (index > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return key != ""
}
