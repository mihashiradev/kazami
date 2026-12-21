package wire

import "google.golang.org/protobuf/encoding/protowire"

// Severity of a log record as OTLP numbers it.
type Severity int

// Severities.
const (
	Unset Severity = 0
	Debug Severity = 5
	Info  Severity = 9
	Warn  Severity = 13
	Error Severity = 17
)

func (s Severity) String() string {
	return map[Severity]string{Debug: "debug", Info: "info", Warn: "warn", Error: "error"}[s]
}

// Record is a line of a log.
type Record struct {
	TimeNs   int64
	Severity Severity
	Body     string
	Attrs    []Label
}

func attrs(b []byte, field protowire.Number, list []Label) []byte {
	var kv []byte
	for _, l := range list {
		if l.Value != "" {
			kv = message(text(kv[:0], 1, l.Name), 2, text(nil, 1, l.Value))
			b = message(b, field, kv)
		}
	}
	return b
}

// Logs encodes records of one source.
func Logs(resource []Label, records []Record) []byte {
	var scope, one []byte
	for _, r := range records {
		one = fixed(one[:0], 1, uint64(r.TimeNs)) //nolint:gosec // times are after 1970
		if r.Severity != Unset {
			one = text(varint(one, 2, uint64(r.Severity)), 3, r.Severity.String()) //nolint:gosec // a small constant
		}
		one = message(one, 5, text(nil, 1, r.Body))
		one = attrs(one, 6, r.Attrs)
		scope = message(scope, 2, one)
	}
	body := message(message(nil, 1, attrs(nil, 1, resource)), 2, scope)
	return message(nil, 1, body)
}
