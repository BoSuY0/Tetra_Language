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
	ExecutableSHA256 string
	Argv             []string
	CacheRoot        string
	SourceDateEpoch  int64
	ExtraEnv         map[string]string
	PerProcessNOFILE uint64
	PIDs             uint64
}

type Plan struct {
	ExecutablePath   string
	ExecutableSHA256 string
	Argv             []string
	Environment      []string
	PerProcessNOFILE uint64
	PIDs             uint64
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
	if spec.ExecutableSHA256 == "" || digest != spec.ExecutableSHA256 {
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
	environment["XDG_CACHE_HOME"] = filepath.Join(spec.CacheRoot, "xdg")
	environment["GOCACHE"] = filepath.Join(spec.CacheRoot, "go-build")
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
	return Plan{ExecutablePath: spec.ExecutablePath, ExecutableSHA256: digest, Argv: append([]string(nil), spec.Argv...), Environment: rows, PerProcessNOFILE: spec.PerProcessNOFILE, PIDs: spec.PIDs}, nil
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
