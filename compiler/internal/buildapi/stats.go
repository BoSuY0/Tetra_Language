package buildapi

type BuildSourceUnit struct {
	Module string `json:"module"`
	SHA256 string `json:"sha256"`
}

type BuildStats struct {
	CompiledModules           []string
	CacheHits                 []string
	LoweredModules            []string
	InterfaceModules          []string
	CompilerPhaseProfilePath  string
	SurfaceStateSlots         int
	SurfaceStateSchemaSHA256  string
	SurfaceActionCount        int
	SurfaceActionSchemaSHA256 string
	PhaseDurationsMS          map[string]int64
	WASMFunctionNames         map[int]string
	CompilerVersion           string
	SourceClosureSHA256       string
	SourceUnits               []BuildSourceUnit
}
