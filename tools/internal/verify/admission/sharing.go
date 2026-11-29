//go:build linux

package admission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
)

// ShareRequest identifies a request and the image and complete run key it names.
type ShareRequest struct {
	ID, Key, Image, Subscriber string
	Class                      string
	Release, FollowLatest      bool
}

// ShareView is a subscriber's current result. ExitCode is 2 for incomplete or
// superseded work and never reports a pass for either state.
type ShareView struct {
	Request, Run, Image, Status string
	ExitCode                    int
	StartOwner                  bool
}

// Sharing stores requests before owners start jobs. A caller that receives
// StartOwner must launch a detached owner, including for a pending merge.
type Sharing struct {
	Root    string
	RunsDir string
}

type sharedRequest struct {
	Run          string `json:"run"`
	Subscriber   string `json:"subscriber"`
	FollowLatest bool   `json:"follow_latest"`
}

type sharedRun struct {
	Key, Image, Class, Status, Next string
	Release, OwnerStarted           bool
	PID                             int
	ProcessStart                    string
	Created                         time.Time
}

type sharedState struct {
	Schema   string                   `json:"schema"`
	Runs     map[string]*sharedRun    `json:"runs"`
	Requests map[string]sharedRequest `json:"requests"`
}

const sharingSchema = "tetra.verify.sharing.v1"

// Register joins an identical in-progress run. Release runs always get their
// own owner. A merge has at most one active and one pending owner.
func (s Sharing) Register(req ShareRequest) (ShareView, error) {
	return s.RegisterMatching(req, nil)
}

// RegisterMatching also joins a key for another execution slot when the
// caller has independently proved that key describes the requested work.
// The candidate keys and creation of a new owner are checked atomically.
func (s Sharing) RegisterMatching(req ShareRequest, keys []string) (ShareView, error) {
	if !safeRunID(req.ID) || req.Key == "" || req.Image == "" || req.Subscriber == "" ||
		classRank(req.Class) == 3 {
		return ShareView{}, errors.New("invalid shared run request")
	}
	if len(keys) > 4 {
		return ShareView{}, errors.New("too many shared run keys")
	}
	matching := map[string]bool{req.Key: true}
	for _, key := range keys {
		if key == "" {
			return ShareView{}, errors.New("empty shared run key")
		}
		matching[key] = true
	}
	var result ShareView
	err := s.update(func(state *sharedState) error {
		if _, exists := state.Requests[req.ID]; exists {
			return errors.New("shared request ID already exists")
		}
		if _, exists := state.Runs[req.ID]; exists {
			return errors.New("shared run ID already exists")
		}
		if !req.Release {
			for id, run := range state.Runs {
				if run.Release || !inProgress(run.Status) || !matching[run.Key] {
					continue
				}
				if run.Image != req.Image {
					return errors.New("same run key names different images")
				}
				if run.Class != req.Class {
					return errors.New("same run key names different classes")
				}
				state.Requests[req.ID] = sharedRequest{
					Run: id, Subscriber: req.Subscriber, FollowLatest: req.FollowLatest,
				}
				result = view(req.ID, id, run)
				return nil
			}
		}
		start, err := processStart(os.Getpid())
		if err != nil {
			return err
		}
		run := &sharedRun{Key: req.Key, Image: req.Image, Class: req.Class,
			Status: "starting", Release: req.Release, PID: os.Getpid(), ProcessStart: start,
			Created: time.Now().UTC()}
		if req.Class == "merge" && !req.Release {
			active, pending, err := mergeRuns(state)
			if err != nil {
				return err
			}
			if active != "" {
				run.Status = "pending"
				if pending != "" {
					old := state.Runs[pending]
					old.Status, old.Next = "superseded", req.ID
				}
			}
		}
		state.Runs[req.ID] = run
		state.Requests[req.ID] = sharedRequest{
			Run: req.ID, Subscriber: req.Subscriber, FollowLatest: req.FollowLatest,
		}
		result = view(req.ID, req.ID, run)
		result.StartOwner = true
		return nil
	})
	return result, err
}

// OwnerStarted binds the detached owner before it starts or waits for jobs.
// A superseded or abandoned request cannot be revived.
func (s Sharing) OwnerStarted(runID string) error {
	return s.update(func(state *sharedState) error {
		run := state.Runs[runID]
		if run == nil || run.OwnerStarted || (run.Status != "starting" && run.Status != "pending") {
			return errors.New("shared owner is not eligible to start")
		}
		held, err := s.ownerLockHeld(runID)
		if err != nil || !held {
			return errors.New("shared owner lock is not held")
		}
		start, err := processStart(os.Getpid())
		if err != nil {
			return err
		}
		run.OwnerStarted, run.PID, run.ProcessStart = true, os.Getpid(), start
		if run.Status == "starting" {
			run.Status = "running"
		}
		return nil
	})
}

// Complete publishes a terminal result and promotes the pending merge. The
// caller must validate the sealed-image receipt and ledger before passing it.
func (s Sharing) Complete(runID, status string) error {
	if status != "passed" && status != "failed" && status != "incomplete" && status != "refused" {
		return errors.New("invalid shared run terminal status")
	}
	return s.update(func(state *sharedState) error {
		run := state.Runs[runID]
		if run == nil || run.Status != "running" || !run.OwnerStarted || run.PID != os.Getpid() {
			return errors.New("only the live owner can finish a running shared run")
		}
		start, err := processStart(os.Getpid())
		if err != nil || start != run.ProcessStart {
			return errors.New("shared owner identity changed")
		}
		run.Status = status
		return promoteMerge(state)
	})
}

// Observe returns a subscriber's state, following supersession only when the
// subscriber explicitly selected FollowLatest.
func (s Sharing) Observe(requestID string) (ShareView, error) {
	var result ShareView
	err := s.update(func(state *sharedState) error {
		var err error
		result, _, err = resolve(state, requestID)
		return err
	})
	return result, err
}

// WaitChange waits for a terminal result, promotion, supersession or owner
// death. Changes use inotify; owner death also wakes through a pidfd.
func (s Sharing) WaitChange(ctx context.Context, requestID string,
	previous ShareView) (ShareView, error) {
	for {
		fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
		if err != nil {
			return ShareView{}, err
		}
		w := &watcher{inotify: fd, fds: []pollFD{{fd: int32(fd), events: pollIn}}}
		_, err = syscall.InotifyAddWatch(fd, s.Root,
			syscall.IN_MOVED_TO|syscall.IN_CLOSE_WRITE|syscall.IN_CREATE|syscall.IN_DELETE)
		if err != nil {
			w.close()
			return ShareView{}, err
		}
		var current ShareView
		var run *sharedRun
		err = s.update(func(state *sharedState) error {
			var err error
			current, run, err = resolve(state, requestID)
			return err
		})
		if err == nil && (current.Run != previous.Run || current.Image != previous.Image ||
			current.Status != previous.Status || !inProgress(current.Status)) {
			w.close()
			return current, nil
		}
		if err == nil {
			err = w.add(nil, []ticket{{PID: run.PID, Start: run.ProcessStart}})
		}
		if errors.Is(err, errWake) {
			w.close()
			continue
		}
		if err == nil {
			err = w.wait(ctx)
		}
		w.close()
		if err != nil {
			return ShareView{}, err
		}
	}
}

func resolve(state *sharedState, requestID string) (ShareView, *sharedRun, error) {
	req, ok := state.Requests[requestID]
	if !ok {
		return ShareView{}, nil, errors.New("shared request not found")
	}
	id := req.Run
	for hops := 0; ; hops++ {
		if hops > len(state.Runs) {
			return ShareView{}, nil, errors.New("shared run supersession cycle")
		}
		run := state.Runs[id]
		if run == nil {
			return ShareView{}, nil, errors.New("shared run is missing")
		}
		if run.Status != "superseded" || !req.FollowLatest {
			return view(requestID, id, run), run, nil
		}
		id = run.Next
	}
}

// Subscribers returns the persisted identities for late-failure notices.
func (s Sharing) Subscribers(runID string) ([]string, error) {
	var result []string
	err := s.update(func(state *sharedState) error {
		if state.Runs[runID] == nil {
			return errors.New("shared run not found")
		}
		seen := map[string]bool{}
		for id, req := range state.Requests {
			current := req.Run
			for hops := 0; req.FollowLatest && hops <= len(state.Runs); hops++ {
				run := state.Runs[current]
				if run == nil {
					return fmt.Errorf("missing run for request %s", id)
				}
				if run.Status != "superseded" {
					break
				}
				current = run.Next
			}
			if current == runID && !seen[req.Subscriber] {
				seen[req.Subscriber] = true
				result = append(result, req.Subscriber)
			}
		}
		sort.Strings(result)
		return nil
	})
	return result, err
}

func view(requestID, runID string, run *sharedRun) ShareView {
	exit := 2
	switch run.Status {
	case "passed":
		exit = 0
	case "failed":
		exit = 1
	case "refused":
		exit = 4
	}
	return ShareView{Request: requestID, Run: runID, Image: run.Image,
		Status: run.Status, ExitCode: exit}
}

func inProgress(status string) bool {
	return status == "starting" || status == "running" || status == "pending"
}

func mergeRuns(state *sharedState) (active, pending string, err error) {
	for id, run := range state.Runs {
		if run.Class != "merge" || run.Release {
			continue
		}
		switch run.Status {
		case "pending":
			if pending != "" {
				return "", "", errors.New("multiple pending merge runs")
			}
			pending = id
		case "starting", "running":
			if active != "" {
				return "", "", errors.New("multiple active merge runs")
			}
			active = id
		}
	}
	return active, pending, nil
}

func promoteMerge(state *sharedState) error {
	active, pending, err := mergeRuns(state)
	if err != nil || active != "" || pending == "" {
		return err
	}
	run := state.Runs[pending]
	run.Status = "starting"
	if run.OwnerStarted {
		run.Status = "running"
	}
	return nil
}

func (s Sharing) update(fn func(*sharedState) error) error {
	if !filepath.IsAbs(s.Root) {
		return errors.New("sharing root must be absolute")
	}
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return err
	}
	lock, err := lockState(s.Root)
	if err != nil {
		return err
	}
	defer lock.Close()
	path := filepath.Join(s.Root, "sharing.json")
	state := sharedState{Schema: sharingSchema, Runs: map[string]*sharedRun{},
		Requests: map[string]sharedRequest{}}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		if len(raw) == 0 {
			return errors.New("sharing state is incomplete or invalid")
		}
		if err := strictjson.DecodeExtensible(raw, &state, strictjson.UnlimitedLimits()); err != nil ||
			state.Schema != sharingSchema ||
			state.Runs == nil || state.Requests == nil {
			return errors.New("sharing state is incomplete or invalid")
		}
	}
	for id, run := range state.Runs {
		if !safeRunID(id) {
			return errors.New("sharing run ID is invalid")
		}
		if run == nil || run.Key == "" || run.Image == "" || classRank(run.Class) == 3 {
			return errors.New("sharing run is incomplete or invalid")
		}
		if !inProgress(run.Status) {
			switch run.Status {
			case "passed", "failed", "incomplete", "refused":
			case "superseded":
				if run.Next == "" || state.Runs[run.Next] == nil {
					return errors.New("sharing supersession target is missing")
				}
			default:
				return errors.New("unknown sharing run status")
			}
			continue
		}
		start, err := processStart(run.PID)
		if errors.Is(err, os.ErrNotExist) || err == nil && start != run.ProcessStart {
			run.Status = "incomplete"
		} else if err != nil {
			return err
		} else if run.OwnerStarted {
			held, err := s.ownerLockHeld(id)
			if err != nil {
				return err
			}
			if !held {
				run.Status = "incomplete"
			}
		}
	}
	for _, req := range state.Requests {
		if req.Subscriber == "" || state.Runs[req.Run] == nil {
			return errors.New("sharing subscriber is incomplete or invalid")
		}
	}
	if err := promoteMerge(&state); err != nil {
		return err
	}
	if err := fn(&state); err != nil {
		return err
	}
	raw, err = json.Marshal(state)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, raw) {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeAtomic(path, raw)
}

func safeRunID(id string) bool {
	return id != "" && id != "." && id != ".." && filepath.Base(id) == id
}

func (s Sharing) ownerLockHeld(runID string) (bool, error) {
	dir := s.RunsDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.Root), "runs")
	}
	if !filepath.IsAbs(dir) || !safeRunID(runID) {
		return false, errors.New("invalid shared owner lock path")
	}
	f, err := os.Open(filepath.Join(dir, runID, "owner.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
