package execkernel

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
)

type SurfaceHostSocketTypeV1 uint32

const (
	SurfaceHostSocketInvalidV1 SurfaceHostSocketTypeV1 = iota
	SurfaceHostSocketSeqpacketV1
)

type surfaceHostEnvironmentV1 struct {
	XDGRunTimeDir         string
	WaylandDisplay        string
	DBusSessionBusAddress string
	Locale                string
	TimeZone              string
}

func SurfaceHostEnvironmentV1(
	xdgRuntimeDir string,
	waylandDisplay string,
	dbusSessionBusAddress string,
) surfaceHostEnvironmentV1 {
	return surfaceHostEnvironmentV1{
		XDGRunTimeDir:         xdgRuntimeDir,
		WaylandDisplay:        waylandDisplay,
		DBusSessionBusAddress: dbusSessionBusAddress,
		Locale:                "C.UTF-8",
		TimeZone:              "UTC",
	}
}

func (environment surfaceHostEnvironmentV1) RowsV1() []string {
	return []string{
		"XDG_RUNTIME_DIR=" + environment.XDGRunTimeDir,
		"WAYLAND_DISPLAY=" + environment.WaylandDisplay,
		"DBUS_SESSION_BUS_ADDRESS=" + environment.DBusSessionBusAddress,
		"LC_ALL=" + environment.Locale,
		"TZ=" + environment.TimeZone,
	}
}

type SurfaceHostLaunchPlanV1 struct {
	ControlFD                int
	TicketFD                 int
	ELFFD                    int
	ControlSocketType        SurfaceHostSocketTypeV1
	TicketSealed             bool
	ELFCloseOnExec           bool
	EmbeddedELFSHA256        [32]byte
	LaunchedBeforeMemrt      bool
	LaunchedBeforeWorkers    bool
	AuthenticatedBeforeReady bool
	Environment              surfaceHostEnvironmentV1
}

func ValidateSurfaceHostLaunchPlanV1(plan SurfaceHostLaunchPlanV1) error {
	if plan.ControlFD != 3 || plan.TicketFD != 4 || plan.ELFFD != 5 ||
		plan.ControlSocketType != SurfaceHostSocketSeqpacketV1 {
		return fmt.Errorf("SURFACEHOST1001 exact fd3/fd4/fd5 topology is required")
	}
	if !plan.TicketSealed || !plan.ELFCloseOnExec || plan.EmbeddedELFSHA256 == ([32]byte{}) {
		return fmt.Errorf("SURFACEHOST1002 sealed ticket or embedded ELF identity missing")
	}
	if !plan.LaunchedBeforeMemrt || !plan.LaunchedBeforeWorkers ||
		!plan.AuthenticatedBeforeReady {
		return fmt.Errorf("SURFACEHOST1003 Host launch crossed Kernel READY")
	}
	environment := plan.Environment
	if environment.Locale != "C.UTF-8" || environment.TimeZone != "UTC" ||
		environment.XDGRunTimeDir == "" || environment.XDGRunTimeDir == "/" ||
		!filepath.IsAbs(environment.XDGRunTimeDir) ||
		filepath.Clean(environment.XDGRunTimeDir) != environment.XDGRunTimeDir ||
		strings.ContainsAny(environment.XDGRunTimeDir, "\x00\r\n=") ||
		environment.WaylandDisplay == "" ||
		environment.WaylandDisplay == "." || environment.WaylandDisplay == ".." ||
		strings.ContainsAny(environment.WaylandDisplay, "/\x00\r\n=") ||
		!strings.HasPrefix(environment.DBusSessionBusAddress, "unix:path=") ||
		strings.ContainsAny(environment.DBusSessionBusAddress, "\x00\r\n,;") {
		return fmt.Errorf("SURFACEHOST1004 closed Host environment rejected")
	}
	dbusPath := strings.TrimPrefix(environment.DBusSessionBusAddress, "unix:path=")
	relativeDBusPath, relativeErr := filepath.Rel(environment.XDGRunTimeDir, dbusPath)
	if !filepath.IsAbs(dbusPath) || filepath.Clean(dbusPath) != dbusPath ||
		relativeErr != nil || relativeDBusPath == "." || relativeDBusPath == ".." ||
		strings.HasPrefix(relativeDBusPath, "../") {
		return fmt.Errorf("SURFACEHOST1005 D-Bus path escapes XDG runtime directory")
	}
	rows := environment.RowsV1()
	if len(rows) != 5 {
		return fmt.Errorf("SURFACEHOST1006 environment row count mismatch")
	}
	for _, row := range rows {
		if strings.Count(row, "=") < 1 || strings.ContainsAny(row, "\x00\r\n") {
			return fmt.Errorf("SURFACEHOST1010 malformed fixed environment row")
		}
	}
	return nil
}

type SurfaceHostStateV1 uint32

const (
	SurfaceHostUninitializedV1 SurfaceHostStateV1 = iota
	SurfaceHostSpawningV1
	SurfaceHostAuthenticatingV1
	SurfaceHostReadyV1
	SurfaceHostQuiescingV1
	SurfaceHostDeadV1
)

type SurfaceHostLifecycleV1 struct {
	mu    sync.Mutex
	state SurfaceHostStateV1
}

func NewSurfaceHostLifecycleV1() *SurfaceHostLifecycleV1 {
	return &SurfaceHostLifecycleV1{}
}

func (lifecycle *SurfaceHostLifecycleV1) StateV1() SurfaceHostStateV1 {
	if lifecycle == nil {
		return SurfaceHostDeadV1
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	return lifecycle.state
}

func (lifecycle *SurfaceHostLifecycleV1) TransitionV1(next SurfaceHostStateV1) error {
	if lifecycle == nil || next > SurfaceHostDeadV1 {
		return fmt.Errorf("SURFACEHOST1007 invalid Host lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.state == SurfaceHostDeadV1 {
		return fmt.Errorf("SURFACEHOST1008 dead Host cannot restart")
	}
	if next == SurfaceHostDeadV1 {
		lifecycle.state = next
		return nil
	}
	allowed := (lifecycle.state == SurfaceHostUninitializedV1 && next == SurfaceHostSpawningV1) ||
		(lifecycle.state == SurfaceHostSpawningV1 && next == SurfaceHostAuthenticatingV1) ||
		(lifecycle.state == SurfaceHostAuthenticatingV1 && next == SurfaceHostReadyV1) ||
		(lifecycle.state == SurfaceHostReadyV1 && next == SurfaceHostQuiescingV1)
	if !allowed {
		return fmt.Errorf("SURFACEHOST1009 invalid Host lifecycle transition")
	}
	lifecycle.state = next
	return nil
}
