package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const sealFilename = "evidence-seal.v1.json"

type SealEntry struct {
	Locator            string `json:"locator"`
	TaskID             string `json:"task_id"`
	EnvelopeRootSHA256 string `json:"envelope_root_sha256"`
	FileSHA256         string `json:"file_sha256"`
}

type Seal struct {
	Schema            string      `json:"schema"`
	ClaimBlind        bool        `json:"claim_blind"`
	EntryCount        int         `json:"entry_count"`
	Entries           []SealEntry `json:"entries"`
	OrderedRootSHA256 string      `json:"ordered_root_sha256"`
	SealRootSHA256    string      `json:"seal_root_sha256"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("seal-evidence", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "", "evidence file or directory to seal")
	rehearsal := flags.String("rehearsal", "", "compute without writing a seal")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 || (*root == "") == (*rehearsal == "") {
		fmt.Fprintln(stderr, "usage: seal-evidence (--root PATH | --rehearsal PATH)")
		return 2
	}
	target := *root
	write := true
	if target == "" {
		target = *rehearsal
		write = false
	}
	seal, outputPath, err := buildSeal(target)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := canonicalSeal(seal)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if write {
		if err := writeExclusive(outputPath, raw); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if _, err := stdout.Write(append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func buildSeal(target string) (Seal, string, error) {
	absolute, err := filepath.Abs(target)
	if err != nil {
		return Seal{}, "", err
	}
	absolute = filepath.Clean(absolute)
	info, err := os.Lstat(absolute)
	if err != nil {
		return Seal{}, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return Seal{}, "", errors.New("evidence root may not be a symlink")
	}
	outputPath := absolute + ".seal.v1.json"
	var candidates []string
	base := filepath.Dir(absolute)
	if info.Mode().IsRegular() {
		candidates = []string{absolute}
	} else if info.IsDir() {
		base = absolute
		outputPath = filepath.Join(absolute, sealFilename)
		if _, err := os.Lstat(outputPath); err == nil {
			return Seal{}, "", fmt.Errorf("seal already exists: %s", outputPath)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Seal{}, "", err
		}
		err = filepath.WalkDir(absolute, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			entryInfo, err := os.Lstat(path)
			if err != nil {
				return err
			}
			if entryInfo.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink is forbidden in evidence root: %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			if !entryInfo.Mode().IsRegular() {
				return fmt.Errorf("non-regular evidence entry is forbidden: %s", path)
			}
			if filepath.Ext(path) == ".json" {
				candidates = append(candidates, path)
			}
			return nil
		})
		if err != nil {
			return Seal{}, "", err
		}
	} else {
		return Seal{}, "", errors.New("evidence root must be a regular file or directory")
	}
	sort.Strings(candidates)
	entries := make([]SealEntry, 0, len(candidates))
	for _, path := range candidates {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Seal{}, "", err
		}
		var identity struct {
			Schema string `json:"schema"`
		}
		if err := strictjson.DecodeExtensible(raw, &identity, strictjson.DefaultLimits()); err != nil {
			return Seal{}, "", fmt.Errorf("decode JSON candidate %s: %w", path, err)
		}
		if identity.Schema != envelope.SchemaID {
			continue
		}
		document, err := envelope.Validate(raw)
		if err != nil {
			return Seal{}, "", fmt.Errorf("validate %s: %w", path, err)
		}
		relative, err := filepath.Rel(base, path)
		if err != nil {
			return Seal{}, "", err
		}
		digest := sha256.Sum256(raw)
		entries = append(entries, SealEntry{
			Locator: filepath.ToSlash(relative), TaskID: document.TaskID,
			EnvelopeRootSHA256: document.EnvelopeRootSHA256, FileSHA256: hex.EncodeToString(digest[:]),
		})
	}
	if len(entries) == 0 {
		return Seal{}, "", errors.New("no valid EvidenceEnvelopeV1 document found")
	}
	orderedRoot, err := digestDomain("tetra-evidence-seal-entries-v1\x00", entries)
	if err != nil {
		return Seal{}, "", err
	}
	seal := Seal{
		Schema: "tetra.release.evidence-seal.v1", ClaimBlind: true,
		EntryCount: len(entries), Entries: entries, OrderedRootSHA256: orderedRoot,
		SealRootSHA256: strings.Repeat("0", 64),
	}
	root, err := digestDomain("tetra-evidence-seal-v1\x00", seal)
	if err != nil {
		return Seal{}, "", err
	}
	seal.SealRootSHA256 = root
	return seal, outputPath, nil
}

func canonicalSeal(seal Seal) ([]byte, error) {
	encoded, err := json.Marshal(seal)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(encoded)
}

func digestDomain(domain string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte(domain), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("seal already exists: %s", path)
		}
		return err
	}
	_, writeErr := file.Write(raw)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}
