package contract

type EgressResult struct {
	Device             string `json:"device"`
	Reachable          bool   `json:"reachable"`
	HTTPStatus         int    `json:"http_status,omitempty"`
	ElapsedNanoseconds uint64 `json:"elapsed_nanoseconds"`
	ObservedUnix       int64  `json:"observed_unix"`
}
