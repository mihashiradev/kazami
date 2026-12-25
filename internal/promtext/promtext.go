// Package promtext reads the answers of exporters: the text formats of Prometheus and OpenMetrics.
// The hub and the agent share it, so both understand a program the same way.
package promtext

import (
	"errors"
	"io"
	"net/url"
	"strings"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/textparse"
)

// Accept is the header of a request for metrics.
const Accept = "application/openmetrics-text;version=1.0.0;q=0.9,text/plain;version=0.0.4;q=0.5,*/*;q=0.1"

// Errors of Read. They never hold the text of the answer: whoever may type an address must not be
// able to read other pages through it.
var (
	ErrFormat  = errors.New("the answer is not metrics in the format of Prometheus")
	ErrTooMany = errors.New("the program has too many series")
)

// Meta describes a metric.
type Meta struct{ Name, Type, Help string }

// Read calls each for every sample. at is nil if the program has not told the time.
func Read(raw []byte, contentType string, most int, each func(ls labels.Labels, at *int64, v float64)) ([]Meta, error) {
	p, _ := textparse.New(raw, contentType, nil, textparse.ParserOptions{FallbackContentType: "text/plain", IgnoreNativeHistograms: true})
	if p == nil {
		return nil, ErrFormat
	}
	var meta []Meta
	index := map[string]int{}
	about := func(name []byte) *Meta {
		i, ok := index[string(name)]
		if !ok {
			i = len(meta)
			index[string(name)] = i
			meta = append(meta, Meta{Name: string(name)})
		}
		return &meta[i]
	}
	n := 0
	for {
		entry, err := p.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, ErrFormat
		}
		switch entry {
		case textparse.EntryType:
			name, kind := p.Type()
			about(name).Type = string(kind)
		case textparse.EntryHelp:
			name, text := p.Help()
			about(name).Help = string(text)
		case textparse.EntrySeries:
			if n++; n > most {
				return nil, ErrTooMany
			}
			_, at, v := p.Series()
			var ls labels.Labels
			p.Labels(&ls)
			each(ls, at, v)
		default:
		}
	}
	typed := meta[:0]
	for _, m := range meta {
		if m.Type != "" {
			typed = append(typed, m)
		}
	}
	return typed, nil
}

// Instance is the label instance of an address: its host and port.
func Instance(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Port() != "" {
		return u.Host
	}
	port := "80"
	if u.Scheme == "https" {
		port = "443"
	}
	return strings.TrimSuffix(u.Host, ":") + ":" + port
}

// Exported prepares a function that renames the labels of a program that Kazami sets itself, as
// Prometheus does: job becomes exported_job.
func Exported(own ...string) func(ls labels.Labels, name string) string {
	return func(ls labels.Labels, name string) string {
		for _, one := range own {
			if one != name {
				continue
			}
			for name = "exported_" + name; ls.Has(name); {
				name = "exported_" + name
			}
			break
		}
		return name
	}
}
