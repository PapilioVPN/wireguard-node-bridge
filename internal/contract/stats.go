package contract

// Traffic holds the kernel byte-count delta from the current baseline.
type Traffic struct {
	UplinkBytes   uint64 `json:"uplink_bytes"`
	DownlinkBytes uint64 `json:"downlink_bytes"`
}
