// Package wire encodes metrics as Prometheus remote write 1.0 and logs as OTLP. The messages
// are small, so they are written by hand: the libraries would double the size of the agent.
package wire

import (
	"math"
	"slices"

	"google.golang.org/protobuf/encoding/protowire"
)

// Label is a name and a value.
type Label struct{ Name, Value string }

// Labels makes labels from pairs: Labels("device", "sda").
func Labels(pairs ...string) []Label {
	out := make([]Label, 0, len(pairs)/2)
	for i := 1; i < len(pairs); i += 2 {
		out = append(out, Label{pairs[i-1], pairs[i]})
	}
	return out
}

// Sample is a value of a metric.
type Sample struct {
	Name   string
	Labels []Label
	Value  float64
}

// Type of a metric as remote write numbers it.
type Type int

// Types.
const (
	Counter Type = 1
	Gauge   Type = 2
)

// TypeOf numbers a type by its name in the text format. 0 means unknown.
func TypeOf(name string) Type {
	return Type(max(0, slices.Index([]string{"unknown", "counter", "gauge", "histogram", "gaugehistogram", "summary", "info", "stateset"}, name)))
}

// Meta describes a metric.
type Meta struct {
	Name string
	Type Type
	Help string
}

func text(b []byte, field protowire.Number, s string) []byte {
	return protowire.AppendString(protowire.AppendTag(b, field, protowire.BytesType), s)
}

func varint(b []byte, field protowire.Number, n uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(b, field, protowire.VarintType), n)
}

func fixed(b []byte, field protowire.Number, n uint64) []byte {
	return protowire.AppendFixed64(protowire.AppendTag(b, field, protowire.Fixed64Type), n)
}

func message(b []byte, field protowire.Number, body []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(b, field, protowire.BytesType), body)
}

// Request is a request of remote write that grows sample by sample.
type Request struct {
	out, series, part []byte
	n                 int
}

// Label adds a label to the sample that Sample ends. An empty value means that there is no label.
func (r *Request) Label(name, value string) {
	if value == "" {
		return
	}
	r.part = text(text(r.part[:0], 1, name), 2, value)
	r.series = message(r.series, 1, r.part)
}

// Sample ends a sample. Values that are not numbers are left out.
func (r *Request) Sample(atMs int64, v float64) {
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		r.part = varint(fixed(r.part[:0], 1, math.Float64bits(v)), 2, uint64(atMs)) //nolint:gosec // the hub refuses times before 1970
		r.series = message(r.series, 2, r.part)
		r.out = message(r.out, 1, r.series)
		r.n++
	}
	r.series = r.series[:0]
}

// Meta adds a description of a metric.
func (r *Request) Meta(m Meta) {
	r.part = text(text(varint(r.part[:0], 1, uint64(m.Type)), 2, m.Name), 4, m.Help) //nolint:gosec // a small constant
	r.out = message(r.out, 3, r.part)
}

// Len is the number of samples.
func (r *Request) Len() int { return r.n }

// Bytes returns the request. It lives until Reset.
func (r *Request) Bytes() []byte { return r.out }

// Reset begins another request in the same memory.
func (r *Request) Reset() { r.out, r.series, r.n = r.out[:0], r.series[:0], 0 }

// Metrics encodes samples of one moment. common labels are added to every sample.
func Metrics(atMs int64, common []Label, samples []Sample, meta []Meta) []byte {
	var r Request
	for _, s := range samples {
		r.Label("__name__", s.Name)
		for _, l := range common {
			r.Label(l.Name, l.Value)
		}
		for _, l := range s.Labels {
			r.Label(l.Name, l.Value)
		}
		r.Sample(atMs, s.Value)
	}
	for _, m := range meta {
		r.Meta(m)
	}
	return r.Bytes()
}
