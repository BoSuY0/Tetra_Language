//go:build linux

package admission

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Reservation holds copies of the parent's locked file descriptions.
type Reservation struct {
	Weight  int
	SlotIDs []int
	files   []*os.File
}

// Close releases the copied descriptors without unlocking the parent.
func (r *Reservation) Close() { closeFiles(r.files) }

// InheritedCapacity recognizes an already admitted parent scope. Nested heavy
// commands share that reservation; their caller must budget their concurrency.
// A matching scope without live keepers and held migration locks fails closed.
func InheritedCapacity() (*Reservation, bool, error) {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return nil, false, err
	}
	var group string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "0::/") {
			group = strings.TrimPrefix(line, "0::")
			break
		}
	}
	if group == "" {
		return nil, false, errors.New("unified cgroup membership is unavailable")
	}
	unit := filepath.Base(group)
	match := scopeName.FindStringSubmatch(unit)
	if match == nil || filepath.Base(filepath.Dir(group)) != "tetraverify.slice" {
		return nil, false, nil
	}
	weight, _ := strconv.Atoi(match[1])
	scope := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(group, "/"))
	procs, err := os.ReadFile(filepath.Join(scope, "cgroup.procs"))
	if err != nil {
		return nil, true, err
	}
	member := false
	for _, text := range strings.Fields(string(procs)) {
		pid, err := strconv.Atoi(text)
		if err != nil {
			return nil, true, errors.New("invalid scope process list")
		}
		member = member || pid == os.Getpid()
	}
	if !member {
		return nil, true, errors.New("caller is not in the reported parent scope")
	}
	address := &net.UnixAddr{Name: "@tetra.verify." + unit, Net: "unix"}
	conn, err := net.DialTimeout("unix", address.Name, 10*time.Second)
	if err != nil {
		return nil, true, fmt.Errorf("parent scope keeper is unavailable: %w", err)
	}
	defer conn.Close()
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return nil, true, errors.New("parent scope keeper socket is invalid")
	}
	if err := unix.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return nil, true, err
	}
	data, control := make([]byte, 1), make([]byte, syscall.CmsgSpace(4*4))
	n, controlN, flags, _, err := unix.ReadMsgUnix(data, control)
	if err != nil {
		return nil, true, err
	}
	messages, err := syscall.ParseSocketControlMessage(control[:controlN])
	if err != nil {
		return nil, true, err
	}
	var descriptors []int
	for _, message := range messages {
		rights, err := syscall.ParseUnixRights(&message)
		if err != nil {
			for _, fd := range descriptors {
				syscall.Close(fd)
			}
			return nil, true, err
		}
		descriptors = append(descriptors, rights...)
	}
	reservation := &Reservation{Weight: weight}
	for _, fd := range descriptors {
		syscall.CloseOnExec(fd)
		reservation.files = append(reservation.files, os.NewFile(uintptr(fd), "parent-slot"))
	}
	if n != 1 || data[0] != '1' || flags&syscall.MSG_CTRUNC != 0 ||
		len(reservation.files) != weight {
		reservation.Close()
		return nil, true, errors.New("parent scope reservation response is incomplete")
	}
	seen := map[int]bool{}
	for _, file := range reservation.files {
		path, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", file.Fd()))
		id, parseErr := strconv.Atoi(strings.TrimPrefix(filepath.Base(path), "slot"))
		if err != nil || filepath.Dir(path) != defaultLegacy || parseErr != nil || id < 1 || id > 4 ||
			seen[id] || syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			reservation.Close()
			return nil, true, errors.New("parent scope returned an invalid or unheld slot")
		}
		seen[id] = true
		reservation.SlotIDs = append(reservation.SlotIDs, id)
	}
	sort.Ints(reservation.SlotIDs)
	return reservation, true, nil
}
