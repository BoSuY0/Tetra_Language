package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/recovery"
)

var campaignSourceIdentity = sha256.Sum256([]byte("tetra-wk-exe-05-campaign-source-v1"))

func main() {
	action := flag.String("action", "", "prepare, run, or recover")
	base := flag.String("base", "", "absolute campaign root")
	kind := flag.String("kind", "", "exception or death")
	checkpoint := flag.String("checkpoint", "", "closed fault checkpoint")
	expect := flag.String("expect", "", "old or new")
	flag.Parse()
	if !filepath.IsAbs(*base) {
		os.Exit(23)
	}
	var err error
	switch *action {
	case "prepare":
		err = prepare(*base)
	case "run":
		err = run(*base, *kind, *checkpoint)
	case "recover":
		err = recoverAndVerify(*base, *expect)
	default:
		err = errors.New("action is not closed")
	}
	if err != nil {
		os.Exit(23)
	}
}

func prepare(base string) error {
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		return errors.New("campaign root must be absent")
	}
	root := filepath.Join(base, "canonical")
	for _, relative := range recovery.ActiveOutputPaths() {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte("old:"+relative), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func run(base, kind, selected string) error {
	if (kind != "exception" && kind != "death") || selected == "" {
		return errors.New("fault is not closed")
	}
	paths := recovery.ActiveOutputPaths()
	outputs := make([]recovery.Output, len(paths))
	for index, relative := range paths {
		outputs[index] = recovery.Output{Path: relative, Bytes: []byte("new:" + relative)}
	}
	triggered := false
	manager := recovery.Manager{
		Root:            filepath.Join(base, "canonical"),
		TransactionRoot: filepath.Join(base, "transaction"),
		SourceIdentity: func() ([32]byte, error) {
			return campaignSourceIdentity, nil
		},
	}
	err := manager.Publish(outputs, func(checkpoint recovery.Checkpoint) error {
		actual := campaignCheckpoint(checkpoint)
		if kind == "exception" {
			actual = "exception-" + actual
		} else {
			actual = "death-" + actual
		}
		if selected == "death-post-pointer" && checkpoint.Phase == recovery.PhasePointerAfter {
			actual = selected
		}
		if actual != selected {
			return nil
		}
		triggered = true
		if kind == "death" {
			return syscall.Kill(os.Getpid(), syscall.SIGKILL)
		}
		return errors.New("injected campaign exception")
	})
	if !triggered {
		return errors.New("fault checkpoint was not reached")
	}
	return err
}

func campaignCheckpoint(checkpoint recovery.Checkpoint) string {
	switch checkpoint.Phase {
	case recovery.PhaseStage:
		return fmt.Sprintf("stage-%02d", checkpoint.Index)
	case recovery.PhasePreparedJournal:
		return "journal-prepared"
	case recovery.PhasePrePublish:
		return fmt.Sprintf("prepublish-%02d", checkpoint.Index)
	case recovery.PhasePointerBefore:
		return "pointer-before"
	case recovery.PhasePointerAfter:
		return "pointer-after"
	case recovery.PhasePostReplace:
		return fmt.Sprintf("postreplace-%02d", checkpoint.Index)
	default:
		return ""
	}
}

func recoverAndVerify(base, expected string) error {
	if expected != "old" && expected != "new" {
		return errors.New("generation expectation is not closed")
	}
	manager := recovery.Manager{
		Root:            filepath.Join(base, "canonical"),
		TransactionRoot: filepath.Join(base, "transaction"),
		SourceIdentity: func() ([32]byte, error) {
			return campaignSourceIdentity, nil
		},
	}
	if err := manager.Recover(); err != nil {
		return err
	}
	for _, relative := range recovery.ActiveOutputPaths() {
		payload, err := os.ReadFile(filepath.Join(manager.Root, filepath.FromSlash(relative)))
		if err != nil || string(payload) != expected+":"+relative {
			return errors.New("mixed authority generation")
		}
	}
	if _, err := os.Stat(manager.TransactionRoot); !os.IsNotExist(err) {
		return errors.New("transaction root survived")
	}
	return nil
}
