// Package recovery implements the active sixteen-output pointer-last
// transaction and deterministic all-old/all-new crash recovery.
package recovery

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/planroot"
)

const pointerPath = "docs/contracts/release/v1-authority-manifest.v1.json"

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

type Output struct {
	Path  string
	Bytes []byte
}
type Checkpoint struct {
	ReplacedCount    int
	Path             string
	PointerPublished bool
}
type Fault func(Checkpoint) error

type Manager struct {
	Root, TransactionRoot string
	SourceIdentity        func() ([32]byte, error)
}

type journalRow struct {
	Path      string `json:"path"`
	OldExists bool   `json:"old_exists"`
	OldMode   uint32 `json:"old_mode"`
	OldSHA256 string `json:"old_sha256"`
	NewSHA256 string `json:"new_sha256"`
	Backup    string `json:"backup"`
	Stage     string `json:"stage"`
}

type journal struct {
	Schema        string       `json:"schema"`
	State         string       `json:"state"`
	ReplacedCount int          `json:"replaced_count"`
	PointerPath   string       `json:"pointer_path"`
	OwnerSHA256   string       `json:"owner_sha256"`
	SourceSHA256  string       `json:"source_sha256"`
	Rows          []journalRow `json:"rows"`
}

type ownerMarker struct {
	Schema          string `json:"schema"`
	CanonicalRoot   string `json:"canonical_root"`
	TransactionRoot string `json:"transaction_root"`
	Nonce           string `json:"nonce"`
}

func ActiveOutputPaths() []string {
	return append(planroot.ActivePaths(), pointerPath)
}

func (manager Manager) Publish(outputs []Output, fault Fault) error {
	if err := manager.validate(outputs); err != nil {
		return err
	}
	sourceIdentity, err := manager.SourceIdentity()
	if err != nil {
		return &codedError{"TRANSACTION_SOURCE_DRIFT", err.Error()}
	}
	if _, err := os.Stat(manager.TransactionRoot); !os.IsNotExist(err) {
		return &codedError{"STAGE_OWNER_MISMATCH", "transaction root must be absent"}
	}
	if err := os.MkdirAll(filepath.Join(manager.TransactionRoot, "stage"), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(manager.TransactionRoot, "backup"), 0o700); err != nil {
		return err
	}
	ownerDigest, err := manager.createOwner()
	if err != nil {
		return err
	}
	log := journal{Schema: "tetra.v1.roadmap-render-transaction.v3", State: "PREPARED", PointerPath: pointerPath, OwnerSHA256: ownerDigest, SourceSHA256: hex.EncodeToString(sourceIdentity[:])}
	for index, output := range outputs {
		row := journalRow{Path: output.Path, Stage: filepath.Join("stage", fmt.Sprintf("%02d", index+1)), Backup: filepath.Join("backup", fmt.Sprintf("%02d", index+1))}
		target := filepath.Join(manager.Root, filepath.FromSlash(output.Path))
		info, err := os.Lstat(target)
		switch {
		case err == nil:
			if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				return &codedError{"TRANSACTION_OUTPUT_SET_MISMATCH", "canonical target is not a regular file"}
			}
			row.OldExists = true
			row.OldMode = uint32(info.Mode().Perm())
			oldBytes, err := os.ReadFile(target)
			if err != nil {
				return err
			}
			oldDigest := sha256.Sum256(oldBytes)
			row.OldSHA256 = hex.EncodeToString(oldDigest[:])
			if err := writeNewFile(filepath.Join(manager.TransactionRoot, row.Backup), oldBytes, info.Mode().Perm()); err != nil {
				return err
			}
		case os.IsNotExist(err):
			row.OldMode = 0o600
		default:
			return err
		}
		newDigest := sha256.Sum256(output.Bytes)
		row.NewSHA256 = hex.EncodeToString(newDigest[:])
		if err := writeNewFile(filepath.Join(manager.TransactionRoot, row.Stage), output.Bytes, 0o600); err != nil {
			return err
		}
		log.Rows = append(log.Rows, row)
	}
	if matches, err := manager.sourceMatches(log.SourceSHA256); err != nil || !matches {
		if err != nil {
			return err
		}
		return &codedError{"TRANSACTION_SOURCE_DRIFT", "source inventory changed while staging"}
	}
	if err := manager.writeJournal(log); err != nil {
		return err
	}
	if fault != nil {
		if err := fault(Checkpoint{}); err != nil {
			return err
		}
	}
	for index, row := range log.Rows {
		target := filepath.Join(manager.Root, filepath.FromSlash(row.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := replaceFromFile(filepath.Join(manager.TransactionRoot, row.Stage), target, 0o600); err != nil {
			return err
		}
		log.ReplacedCount = index + 1
		if err := manager.writeJournal(log); err != nil {
			return err
		}
		if fault != nil {
			checkpoint := Checkpoint{ReplacedCount: log.ReplacedCount, Path: row.Path, PointerPublished: row.Path == pointerPath}
			if err := fault(checkpoint); err != nil {
				return err
			}
		}
	}
	if err := verifyRows(manager.Root, log.Rows, true); err != nil {
		return err
	}
	if matches, err := manager.sourceMatches(log.SourceSHA256); err != nil || !matches {
		if err != nil {
			return err
		}
		return &codedError{"TRANSACTION_SOURCE_DRIFT", "source inventory changed during publication"}
	}
	log.State = "COMMITTED"
	if err := manager.writeJournal(log); err != nil {
		return err
	}
	return manager.cleanup(log)
}

func (manager Manager) Recover() error {
	input, err := os.ReadFile(filepath.Join(manager.TransactionRoot, "journal.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	strict, err := canonical.Canonicalize(input)
	if err != nil {
		return &codedError{"TRANSACTION_RECOVERY_PARTIAL", err.Error()}
	}
	if string(strict) != string(input) {
		return &codedError{"TRANSACTION_RECOVERY_PARTIAL", "journal is not canonical"}
	}
	var log journal
	if err := json.Unmarshal(input, &log); err != nil {
		return err
	}
	if log.Schema != "tetra.v1.roadmap-render-transaction.v3" || len(log.Rows) != 16 || log.PointerPath != pointerPath {
		return &codedError{"TRANSACTION_RECOVERY_PARTIAL", "journal authority mismatch"}
	}
	if err := manager.verifyOwner(log.OwnerSHA256); err != nil {
		return err
	}
	sourceMatches, err := manager.sourceMatches(log.SourceSHA256)
	if err != nil {
		return err
	}
	if sourceMatches && verifyRows(manager.Root, log.Rows, true) == nil {
		return manager.cleanup(log)
	}
	for _, row := range log.Rows {
		target := filepath.Join(manager.Root, filepath.FromSlash(row.Path))
		if row.OldExists {
			if err := replaceFromFile(filepath.Join(manager.TransactionRoot, row.Backup), target, os.FileMode(row.OldMode)); err != nil {
				return err
			}
		} else if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := verifyRows(manager.Root, log.Rows, false); err != nil {
		return err
	}
	return manager.cleanup(log)
}

func (manager Manager) validate(outputs []Output) error {
	if !filepath.IsAbs(manager.Root) || !filepath.IsAbs(manager.TransactionRoot) || manager.Root == manager.TransactionRoot || strings.HasPrefix(filepath.Clean(manager.TransactionRoot), filepath.Clean(manager.Root)+string(filepath.Separator)) {
		return &codedError{"STAGE_OWNER_MISMATCH", "transaction root must be an absolute sibling outside the canonical root"}
	}
	if manager.SourceIdentity == nil {
		return &codedError{"TRANSACTION_SOURCE_DRIFT", "source inventory callback is required"}
	}
	paths := ActiveOutputPaths()
	if len(outputs) != len(paths) {
		return &codedError{"TRANSACTION_OUTPUT_SET_MISMATCH", fmt.Sprintf("got %d outputs, want %d", len(outputs), len(paths))}
	}
	for index, expected := range paths {
		if outputs[index].Path != expected {
			return &codedError{"TRANSACTION_POINTER_ORDER", fmt.Sprintf("row %d is %q, want %q", index+1, outputs[index].Path, expected)}
		}
	}
	return nil
}

func (manager Manager) sourceMatches(expected string) (bool, error) {
	current, err := manager.SourceIdentity()
	if err != nil {
		return false, &codedError{"TRANSACTION_SOURCE_DRIFT", err.Error()}
	}
	return hex.EncodeToString(current[:]) == expected, nil
}

func (manager Manager) createOwner() (string, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	marker := ownerMarker{Schema: "tetra.v1.stage-owner.v1", CanonicalRoot: filepath.Clean(manager.Root), TransactionRoot: filepath.Clean(manager.TransactionRoot), Nonce: hex.EncodeToString(nonce[:])}
	encoded, err := json.Marshal(marker)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	if err := writeNewFile(filepath.Join(manager.TransactionRoot, "owner.json"), jcs, 0o600); err != nil {
		return "", err
	}
	digest := sha256.Sum256(jcs)
	return hex.EncodeToString(digest[:]), nil
}

func (manager Manager) verifyOwner(expected string) error {
	input, err := os.ReadFile(filepath.Join(manager.TransactionRoot, "owner.json"))
	if err != nil {
		return &codedError{"STAGE_RECOVERY_OWNER_MISMATCH", err.Error()}
	}
	strict, err := canonical.Canonicalize(input)
	if err != nil || string(strict) != string(input) {
		return &codedError{"STAGE_RECOVERY_OWNER_MISMATCH", "owner marker is not canonical"}
	}
	digest := sha256.Sum256(input)
	if hex.EncodeToString(digest[:]) != expected {
		return &codedError{"STAGE_RECOVERY_OWNER_MISMATCH", "owner marker digest differs"}
	}
	var marker ownerMarker
	if err := json.Unmarshal(input, &marker); err != nil || marker.Schema != "tetra.v1.stage-owner.v1" || marker.CanonicalRoot != filepath.Clean(manager.Root) || marker.TransactionRoot != filepath.Clean(manager.TransactionRoot) || len(marker.Nonce) != 64 {
		return &codedError{"STAGE_RECOVERY_OWNER_MISMATCH", "owner marker scope differs"}
	}
	return nil
}

func (manager Manager) cleanup(log journal) error {
	if err := manager.verifyOwner(log.OwnerSHA256); err != nil {
		return err
	}
	return os.RemoveAll(manager.TransactionRoot)
}

func (manager Manager) writeJournal(log journal) error {
	encoded, err := json.Marshal(log)
	if err != nil {
		return err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(manager.TransactionRoot, "journal.json"), jcs, 0o600)
}

func verifyRows(root string, rows []journalRow, wantNew bool) error {
	for _, row := range rows {
		target := filepath.Join(root, filepath.FromSlash(row.Path))
		input, err := os.ReadFile(target)
		if err != nil {
			if !wantNew && !row.OldExists && os.IsNotExist(err) {
				continue
			}
			return &codedError{"TRANSACTION_RECOVERY_PARTIAL", err.Error()}
		}
		digest := sha256.Sum256(input)
		got := hex.EncodeToString(digest[:])
		want := row.NewSHA256
		if !wantNew {
			want = row.OldSHA256
		}
		if got != want {
			return &codedError{"TRANSACTION_RECOVERY_PARTIAL", "generation digest set is partial"}
		}
	}
	return nil
}

func replaceFromFile(source, target string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	temporary, err := os.CreateTemp(filepath.Dir(target), ".tetra-replace-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := io.Copy(temporary, input); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, target); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(target))
}

func writeNewFile(path string, input []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := file.Write(input); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func writeAtomic(path string, input []byte, mode os.FileMode) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".journal-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(input); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
