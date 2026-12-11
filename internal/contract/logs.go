package contract

type LogRecord struct {
	Sequence uint64 `json:"sequence"`
	Detail   string `json:"detail"`
}

// LogStream reads one execution's diagnostic records. A single goroutine
// calls Next. Its owner closes the stream when finished.
type LogStream interface {
	Next() (LogRecord, error)
	Close() error
}
