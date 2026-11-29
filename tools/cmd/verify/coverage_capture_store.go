//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/explain"
)

const maxCoverageObservationBytes = 8 << 20

func coverageObservationDir(root string) string {
	return filepath.Join(root, ".cache/verify/coverage-observations-v1")
}

func writeCoverageObservation(root string, record explain.CoverageRecord) error {
	if err := validateCoverageObservation(record.Run, record); err != nil {
		return err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if len(raw) > maxCoverageObservationBytes {
		return errors.New("coverage observation is too large")
	}
	dir := coverageObservationDir(root)
	if err := canonicalOptionalDirectory(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := canonicalOptionalDirectory(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".observation-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), filepath.Join(dir, record.Run+".json"))
}

func readCoverageObservations(root string) ([]explain.CoverageRecord, error) {
	dir := coverageObservationDir(root)
	if err := canonicalOptionalDirectory(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []explain.CoverageRecord
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		record, err := readCoverageObservation(filepath.Join(dir, entry.Name()), id)
		if err != nil {
			// Reject this record's content while preserving other observations.
			record = explain.CoverageRecord{}
		}
		records = append(records, record)
	}
	return records, nil
}

func readCoverageObservation(path, id string) (explain.CoverageRecord, error) {
	var record explain.CoverageRecord
	f, err := openCoverageFile(path, maxCoverageObservationBytes)
	if err != nil {
		return record, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxCoverageObservationBytes+1))
	if err != nil {
		return record, err
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxCoverageObservationBytes
	if err := strictjson.Decode(raw, &record, limits); err != nil {
		return record, err
	}
	return record, validateCoverageObservation(id, record)
}

func validateCoverageObservation(id string, record explain.CoverageRecord) error {
	_, idErr := runDir("", id)
	_, selectorErr := coverageSelector([]string{record.Test})
	if idErr != nil || id != record.Run || selectorErr != nil ||
		len(record.SourceDigest) != 64 || strings.Trim(record.SourceDigest, "0123456789abcdef") != "" ||
		record.Observed == nil || record.Observed.Files == nil || record.Observed.Functions == nil {
		return errors.New("invalid coverage observation")
	}
	for _, observations := range []map[string]bool{
		record.Observed.Files, record.Observed.Functions, record.Observed.NamedFunctions,
	} {
		for _, reached := range observations {
			if !reached {
				return errors.New("coverage capture accepts positive observations only")
			}
		}
	}
	return nil
}

func openCoverageFile(path string, maxBytes int64) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		f.Close()
		return nil, errors.Join(errors.New("coverage input is not a bounded regular file"), err)
	}
	return f, nil
}
