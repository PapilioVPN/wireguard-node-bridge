package contract

// SyncResult is the acknowledged change to the managed native roster.
type SyncResult struct {
	Added         uint32   `json:"added"`
	Updated       uint32   `json:"updated"`
	Removed       uint32   `json:"removed"`
	ExcludedPeers []string `json:"excluded_peers,omitempty"`
}

// PeerChange explicitly replaces or removes one peer in a partial roster.
type PeerChange struct {
	Peer
	Remove bool `json:"remove,omitempty"`
}

const MaxChunks = 1024
