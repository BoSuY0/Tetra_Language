//go:build !linux

package runproc

import (
	"fmt"
	"os/exec"
)

func detach(*exec.Cmd) error { return fmt.Errorf("adaptive optimization requires Linux") }
