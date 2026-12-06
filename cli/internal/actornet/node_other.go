//go:build !linux

package actornet

import (
	"context"
	"errors"
	"os/exec"
)

func RunNode(context.Context, *NodeTLS, string, *exec.Cmd) error {
	return errors.New("actor node relay requires Linux Unix packet sockets")
}
