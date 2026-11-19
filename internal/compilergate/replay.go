package compilergate

import (
	"context"
	"os"
	"sync"
)

const (
	ReplayPolicy         = "tetra.replay.compiler-gate-fd.v1"
	ReplayFD             = 4
	ReplayControlHeader  = "tetra-test-replay-worker-v2\n"
	ReplayTracerArgument = "-internal-tracer-gate-fd"

	replayBegin = 1
	replayGrant = 2
	replayEnd   = 3
	replayAbort = 4
	replayDone  = 5
)

type ReplayRequest struct {
	ID, Job, Cgroup, ExecutableSHA256, LauncherSHA256, ImageSHA256, TraceSHA256, Policy, Hook string
}

type ReplayPeer struct {
	Peer
	PIDFD *os.File
}

type ReplayApproval struct {
	Request     ReplayRequest
	Participant string
	Lifetime    *os.File
}

// ReplayCommit takes ownership of Lifetime only on success. The caller must
// pass the active exact job context and call it under the leaf lifetime lock.
type ReplayCommit func(job context.Context, approval ReplayApproval) error

// ReplayAuthorizer borrows peer.PIDFD only during the call. It must return the
// leaf validator's result and call commit synchronously at most once.
type ReplayAuthorizer func(peer ReplayPeer, expected ReplayRequest, commit ReplayCommit) error

func ReplayEnabled() bool { return required }

type replayFrame [4]byte

func replayMessage(kind, hook byte) replayFrame { return replayFrame{1, kind, hook, 0} }

func replayHook(hook string) byte {
	switch hook {
	case "compiler.build":
		return 1
	case "compiler.incremental":
		return 2
	default:
		return 0
	}
}

func ReplayTraceFrame(hook string, stage int, frame [4]byte) bool {
	tag := replayHook(hook)
	if tag == 0 {
		return false
	}
	switch stage {
	case 0:
		return frame == replayMessage(replayBegin, tag)
	case 1:
		return frame == replayMessage(replayGrant, tag)
	case 2:
		return frame == replayMessage(replayEnd, tag) || frame == replayMessage(replayAbort, tag)
	case 3:
		return frame == replayMessage(replayDone, tag)
	default:
		return false
	}
}

type ReplayCapability struct {
	file    *os.File
	once    sync.Once
	request ReplayRequest
}

func (c *ReplayCapability) Request() ReplayRequest {
	if c == nil {
		return ReplayRequest{}
	}
	return c.request
}

func (c *ReplayCapability) Take() *os.File {
	var file *os.File
	if c != nil {
		c.once.Do(func() { file, c.file = c.file, nil })
	}
	return file
}
