package evidence

// Execution is an executable image observed at an exec stop, before it runs.
type Execution struct {
	PID    int    `json:"pid"`
	Path   string `json:"path"`
	Digest string `json:"sha256"`
}

// PathObservation is one path operation and its result. Paths are absolute at
// the time of the call. Resolved is the symlink-resolved path when available.
// Errno is zero on success and the Linux errno on failure.
type PathObservation struct {
	Operation string `json:"operation"`
	Path      string `json:"path"`
	Resolved  string `json:"resolved,omitempty"`
	Errno     int    `json:"errno,omitempty"`
	Ignored   bool   `json:"ignored,omitempty"`
	Snapshot  string `json:"snapshot,omitempty"`
}

// TraceOptions selects the full syscall fallback for comparison or diagnosis.
type TraceOptions struct {
	Plain         bool
	ImageRoot     string
	ExcludedRoots []string
}

// TraceReport is complete only if every descendant was traced until exit.
// CompleteExceptDetached describes process coverage, not input completeness.
// During FreeRunIntervals, the thread tracing a detached child has no syscall
// stops. Its restricted syscalls, including CLONE_UNTRACED, are not observed.
// Only the partial class may contain such intervals, and only N3 may use it.
type TraceReport struct {
	Schema                       string            `json:"schema"`
	Complete                     bool              `json:"complete"`
	CompleteExceptDetached       bool              `json:"complete_except_detached,omitempty"`
	Reason                       string            `json:"reason"`
	ExitCode                     int               `json:"exit_code"`
	Executions                   []Execution       `json:"executions"`
	ForksWithoutExec             int               `json:"forks_without_exec,omitempty"`
	Paths                        []PathObservation `json:"paths,omitempty"`
	InputsComplete               bool              `json:"inputs_complete"`
	InputsCompleteExceptDetached bool              `json:"inputs_complete_except_detached,omitempty"`
	DetachedChildren             []Execution       `json:"detached_children,omitempty"`
	FreeRunIntervals             int               `json:"free_run_intervals,omitempty"`
	ScratchPaths                 []string          `json:"scratch_paths,omitempty"`
	InputReasons                 []string          `json:"input_reasons,omitempty"`
	ExcludedRoots                []string          `json:"excluded_roots,omitempty"`
	Mode                         string            `json:"mode,omitempty"`
}

func appendTraceReason(reasons []string, reason string) []string {
	for _, existing := range reasons {
		if existing == reason {
			return reasons
		}
	}
	return append(reasons, reason)
}
