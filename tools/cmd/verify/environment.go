package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func jobHome(root string) string {
	return filepath.Join(root, ".cache", "verify", "job-home-v1")
}

func prepareJobHome(root string) error {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return errors.New("job root must be absolute and clean")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || resolved != root {
		return errors.New("job root contains a symlink")
	}
	path := root
	for _, part := range []string{".cache", "verify", "job-home-v1", ".config", "go", "telemetry"} {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err = os.Lstat(path)
		}
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("job home contains an unsafe directory: %s", path)
		}
	}
	modePath := filepath.Join(path, "mode")
	if _, err := os.Lstat(modePath); errors.Is(err, os.ErrNotExist) {
		tmp, err := os.CreateTemp(path, ".mode-")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString("off\n")
		if err == nil {
			err = tmp.Sync()
		}
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		if err := os.Link(tmp.Name(), modePath); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	} else if err != nil {
		return err
	}
	f, err := os.OpenFile(modePath, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16 {
		return errors.New("job telemetry mode is not a bounded regular file")
	}
	data := make([]byte, info.Size())
	_, err = f.Read(data)
	if err != nil || string(data) != "off\n" {
		return errors.New("job telemetry mode must remain off")
	}
	return nil
}
