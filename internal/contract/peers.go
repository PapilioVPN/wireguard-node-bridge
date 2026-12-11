package contract

// SyncResult is the acknowledged change to the managed native roster.
type SyncResult struct {
	Added         uint32   `json:"added"`
	Updated       uint32   `json:"updated"`
	Removed       uint32   `json:"removed"`
	ExcludedPeers []string `json:"excluded_peers,omitempty"`
}
