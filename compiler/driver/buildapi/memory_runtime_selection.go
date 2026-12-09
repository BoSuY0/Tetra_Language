package buildapi

// MemoryRuntimeSelectionV8 records the user policy and the selected build route.
// Previous-default identifies a fresh fallback, not a legacy provider claim.
type MemoryRuntimeSelectionV8 struct {
	RequestedPolicy string `json:"requested_policy"`
	SelectedRoute   string `json:"selected_route"`
	V2Refusal       string `json:"v2_refusal,omitempty"`
}
