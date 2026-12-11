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
