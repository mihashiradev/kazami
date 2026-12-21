// Package wire encodes metrics as Prometheus remote write 1.0 and logs as OTLP. The messages
// are small, so they are written by hand: the libraries would double the size of the agent.
package wire

import (
	"math"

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

// Metrics encodes samples of one moment. common labels are added to every sample.
func Metrics(atMs int64, common []Label, samples []Sample, meta []Meta) []byte {
	var out, series, part []byte
	label := func(name, value string) {
		if value == "" {
			return
		}
		part = text(text(part[:0], 1, name), 2, value)
		series = message(series, 1, part)
	}
	for _, s := range samples {
		if math.IsNaN(s.Value) || math.IsInf(s.Value, 0) {
			continue
		}
		series = series[:0]
		label("__name__", s.Name)
		for _, l := range common {
			label(l.Name, l.Value)
		}
		for _, l := range s.Labels {
			label(l.Name, l.Value)
		}
		part = varint(fixed(part[:0], 1, math.Float64bits(s.Value)), 2, uint64(atMs)) //nolint:gosec // times are after 1970
		series = message(series, 2, part)
		out = message(out, 1, series)
	}
	for _, m := range meta {
		part = text(text(varint(part[:0], 1, uint64(m.Type)), 2, m.Name), 4, m.Help) //nolint:gosec // a small constant
		out = message(out, 3, part)
	}
	return out
}
