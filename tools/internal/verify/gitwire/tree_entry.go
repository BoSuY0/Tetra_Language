package gitwire

// TreeEntry stores a Git tree leaf. Path is bytes because Git names need not be UTF-8.
type TreeEntry struct {
	Path []byte `json:"path"`
	Mode string `json:"mode"`
	OID  string `json:"oid"`
}
