package contract

// Traffic holds the kernel byte-count delta from the current baseline.
type Traffic struct {
	UplinkBytes   uint64 `json:"uplink_bytes"`
	DownlinkBytes uint64 `json:"downlink_bytes"`
}

type PeerUsage struct {
	ID        string  `json:"id"`
	PublicKey string  `json:"public_key"`
	Traffic   Traffic `json:"traffic"`
	Retired   bool    `json:"retired"`
}

type PeerActivity struct {
	ID                string `json:"id"`
	Online            bool   `json:"online"`
	EndpointIP        string `json:"endpoint_ip"`
	LastActiveUnix    int64  `json:"last_active_unix"`
	LastHandshakeUnix int64  `json:"last_handshake_unix"`
}

type RuntimeStats struct {
	Goroutines      uint64 `json:"goroutines"`
	GCCycles        uint64 `json:"gc_cycles"`
	AllocBytes      uint64 `json:"alloc_bytes"`
	TotalAllocBytes uint64 `json:"total_alloc_bytes"`
	SysBytes        uint64 `json:"sys_bytes"`
	Mallocs         uint64 `json:"mallocs"`
	Frees           uint64 `json:"frees"`
	LiveObjects     uint64 `json:"live_objects"`
	PauseTotalNS    uint64 `json:"pause_total_ns"`
	UptimeSeconds   uint64 `json:"uptime_seconds"`
}

type DrainResult struct {
	Rows []PeerUsage `json:"rows"`
	More bool        `json:"more"`
}
