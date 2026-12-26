package ingest

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/prometheus/common/model"
	"github.com/prometheus/otlptranslator"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/value"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"

	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	attrService   = "service.name"
	attrNamespace = "service.namespace"
	attrInstance  = "service.instance.id"
	attrHost      = "host.name"

	targetInfo = "target_info"
)

var stale = math.Float64frombits(value.StaleNaN)

// translator turns OTLP metrics into series by the rules of OpenTelemetry for Prometheus:
// dots become underscores, units and _total go to the end of a name.
type translator struct {
	out     Batch
	metrics otlptranslator.MetricNamer
	labels  otlptranslator.LabelNamer
	units   otlptranslator.UnitNamer
	index   map[uint64]int // series of this request by the hash of labels
	left    int            // how many points may still come out
}

// part is the data of one resource: the hub tells sources apart by them.
type part struct {
	namespace, service string
	resource           map[string]string
	batch              Batch
}

// fromOTLPParts translates a request resource by resource.
func fromOTLPParts(md pmetric.Metrics, limit int) ([]part, error) {
	out := make([]part, 0, md.ResourceMetrics().Len())
	for _, rm := range md.ResourceMetrics().All() {
		one := pmetric.NewMetrics()
		rm.MoveTo(one.ResourceMetrics().AppendEmpty())
		attrs := one.ResourceMetrics().At(0).Resource().Attributes()
		batch, err := fromOTLP(one, limit)
		if err != nil {
			return nil, err
		}
		limit -= points(batch)
		out = append(out, part{attribute(attrs, attrNamespace), attribute(attrs, attrService), resourceOf(attrs), batch})
	}
	return out, nil
}

// resourceOf keeps the attributes of a resource for the page of its source.
func resourceOf(attrs pcommon.Map) map[string]string {
	out := map[string]string{}
	for name, v := range attrs.All() {
		if len(out) < 40 {
			out[clip(name, maxAttrName)] = clip(v.AsString(), 300)
		}
	}
	return out
}

// fromOTLP translates metrics. One point of a histogram gives many, so there is a limit for them.
func fromOTLP(md pmetric.Metrics, limit int) (Batch, error) {
	t := &translator{metrics: otlptranslator.MetricNamer{WithMetricSuffixes: true}, index: map[uint64]int{}, left: limit}
	for _, rm := range md.ResourceMetrics().All() {
		common := t.resource(rm)
		for _, sm := range rm.ScopeMetrics().All() {
			for _, m := range sm.Metrics().All() {
				if t.metric(m, common); t.left < 0 {
					return Batch{}, errTooManyParts
				}
			}
		}
	}
	return t.out, nil
}

// resource returns the labels of every series of a resource. The rest of its attributes goes
// to the series target_info.
func (t *translator) resource(rm pmetric.ResourceMetrics) []labels.Label {
	attrs := rm.Resource().Attributes()
	get := func(name string) string {
		if v, ok := attrs.Get(name); ok {
			return v.AsString()
		}
		return ""
	}
	job := get(attrService)
	if ns := get(attrNamespace); ns != "" && job != "" {
		job = ns + "/" + job
	}
	var common []labels.Label
	for _, l := range []labels.Label{{Name: "job", Value: job}, {Name: "instance", Value: get(attrInstance)}, {Name: "host", Value: get(attrHost)}, {Name: metrics.ServiceLabel, Value: get(attrService)}} {
		if l.Value != "" {
			l.Value = long(l.Value)
			common = append(common, l)
		}
	}
	var last int64
	for _, sm := range rm.ScopeMetrics().All() {
		for _, m := range sm.Metrics().All() {
			last = max(last, lastTime(m))
		}
	}
	if job == "" && get(attrInstance) == "" || last == 0 {
		return common // nothing to join it with
	}
	rest := pcommon.NewMap()
	attrs.CopyTo(rest)
	rest.RemoveIf(func(name string, _ pcommon.Value) bool {
		return slices.Contains([]string{attrService, attrNamespace, attrInstance, attrHost}, name)
	})
	info := t.attributes(rest)
	for i := range info {
		info[i].Value = clip(info[i].Value, maxLabelValue)
	}
	info = info[:min(len(info), maxLabels-len(common)-1)]
	if len(info) > 0 {
		t.add(targetInfo, last, 1, false, common, info)
	}
	return common
}

func lastTime(m pmetric.Metric) (last int64) {
	see := func(ts pcommon.Timestamp) { last = max(last, millis(ts)) }
	switch m.Type() {
	case pmetric.MetricTypeGauge:
		for _, p := range m.Gauge().DataPoints().All() {
			see(p.Timestamp())
		}
	case pmetric.MetricTypeSum:
		for _, p := range m.Sum().DataPoints().All() {
			see(p.Timestamp())
		}
	case pmetric.MetricTypeHistogram:
		for _, p := range m.Histogram().DataPoints().All() {
			see(p.Timestamp())
		}
	case pmetric.MetricTypeExponentialHistogram:
		for _, p := range m.ExponentialHistogram().DataPoints().All() {
			see(p.Timestamp())
		}
	case pmetric.MetricTypeSummary:
		for _, p := range m.Summary().DataPoints().All() {
			see(p.Timestamp())
		}
	}
	return last
}

func millis(ts pcommon.Timestamp) int64 { return int64(ts / 1e6) } //nolint:gosec // nanoseconds of int64 at most

// attributes makes labels. Different attributes may get the same name, then their values are
// joined, as the specification says.
func (t *translator) attributes(attrs pcommon.Map) []labels.Label {
	if attrs.Len() > 2*maxLabels {
		return make([]labels.Label, 2*maxLabels+1) // stamp refuses it
	}
	from := make([]labels.Label, 0, attrs.Len())
	for name, v := range attrs.All() {
		from = append(from, labels.Label{Name: name, Value: long(v.AsString())})
	}
	slices.SortStableFunc(from, func(a, b labels.Label) int { return strings.Compare(a.Name, b.Name) })
	out := make([]labels.Label, 0, len(from)+3)
	for _, l := range from {
		name, err := t.labels.Build(long(l.Name))
		if err != nil || l.Value == "" || strings.HasPrefix(name, "__") {
			continue // the name has no letters, or it is a name that Prometheus keeps for itself
		}
		if i := slices.IndexFunc(out, func(l labels.Label) bool { return l.Name == name }); i >= 0 {
			out[i].Value = long(out[i].Value + ";" + l.Value)
			continue
		}
		out = append(out, labels.Label{Name: name, Value: l.Value})
	}
	return out
}

// long cuts a text that is too long for a label. The rest is still too long, so stamp refuses it,
// but it does not take the memory of the hub in every bucket of a histogram.
func long(s string) string { return s[:min(len(s), maxLabelValue+1)] }

// add writes one point. Labels of the resource are stronger than those of the point.
func (t *translator) add(name string, ts int64, v float64, noValue bool, common, attrs []labels.Label, extra ...labels.Label) {
	if t.left--; t.left < 0 {
		return
	}
	ls := make([]labels.Label, 0, len(common)+len(attrs)+len(extra)+1)
	ls = append(append(append(ls, labels.Label{Name: model.MetricNameLabel, Value: name}), extra...), common...)
	own := len(ls)
	for _, l := range attrs {
		if taken := slices.ContainsFunc(ls[:own], func(o labels.Label) bool { return o.Name == l.Name }); taken && l.Name == metrics.ServiceLabel {
			l.Name = "exported_" + l.Name // the program means something else by it
		} else if taken {
			continue
		}
		ls = append(ls, l)
	}
	if noValue {
		v = stale
	}
	id := labels.New(ls...).Hash()
	i, ok := t.index[id]
	if !ok {
		i = len(t.out.Series)
		t.index[id] = i
		t.out.Series = append(t.out.Series, Series{Labels: ls})
	}
	t.out.Series[i].Points = append(t.out.Series[i].Points, metrics.Point{T: ts, V: v})
}

func (t *translator) metric(m pmetric.Metric, common []labels.Label) {
	var kind string
	var naming otlptranslator.MetricType
	temporality := pmetric.AggregationTemporalityCumulative
	points := 0
	switch m.Type() {
	case pmetric.MetricTypeGauge:
		kind, naming, points = "gauge", otlptranslator.MetricTypeGauge, m.Gauge().DataPoints().Len()
	case pmetric.MetricTypeSum:
		kind, naming, points = "gauge", otlptranslator.MetricTypeNonMonotonicCounter, m.Sum().DataPoints().Len()
		if m.Sum().IsMonotonic() {
			kind, naming = "counter", otlptranslator.MetricTypeMonotonicCounter
			temporality = m.Sum().AggregationTemporality()
		} else if m.Sum().AggregationTemporality() == pmetric.AggregationTemporalityDelta {
			temporality = pmetric.AggregationTemporalityDelta
		}
	case pmetric.MetricTypeHistogram:
		kind, naming, points = "histogram", otlptranslator.MetricTypeHistogram, m.Histogram().DataPoints().Len()
		temporality = m.Histogram().AggregationTemporality()
	case pmetric.MetricTypeExponentialHistogram:
		kind, naming, points = "histogram", otlptranslator.MetricTypeExponentialHistogram, m.ExponentialHistogram().DataPoints().Len()
		temporality = m.ExponentialHistogram().AggregationTemporality()
	case pmetric.MetricTypeSummary:
		kind, naming, points = "summary", otlptranslator.MetricTypeSummary, m.Summary().DataPoints().Len()
	default:
		return
	}
	if points == 0 {
		return
	}
	if temporality != pmetric.AggregationTemporalityCumulative {
		t.out.reject(Delta, points)
		return
	}
	name, err := t.metrics.Build(otlptranslator.Metric{Name: m.Name(), Unit: m.Unit(), Type: naming})
	if err != nil {
		t.out.reject(BadLabels, points)
		return
	}
	t.out.Meta = append(t.out.Meta, Meta{Name: name, Type: kind, Unit: t.units.Build(m.Unit()), Help: m.Description()})

	switch m.Type() {
	case pmetric.MetricTypeGauge:
		t.numbers(name, m.Gauge().DataPoints(), common)
	case pmetric.MetricTypeSum:
		t.numbers(name, m.Sum().DataPoints(), common)
	case pmetric.MetricTypeHistogram:
		for _, p := range m.Histogram().DataPoints().All() {
			t.histogram(name, p, common)
		}
	case pmetric.MetricTypeExponentialHistogram:
		for _, p := range m.ExponentialHistogram().DataPoints().All() {
			t.exponential(name, m.Unit(), p, common)
		}
	case pmetric.MetricTypeSummary:
		for _, p := range m.Summary().DataPoints().All() {
			if p.QuantileValues().Len() > maxBuckets {
				t.out.reject(TooManyBuckets, 1)
				continue
			}
			ts, attrs, none := millis(p.Timestamp()), t.attributes(p.Attributes()), p.Flags().NoRecordedValue()
			for _, q := range p.QuantileValues().All() {
				t.add(name, ts, q.Value(), none, common, attrs, labels.Label{Name: "quantile", Value: number(q.Quantile())})
			}
			t.add(name+"_sum", ts, p.Sum(), none, common, attrs)
			t.add(name+"_count", ts, float64(p.Count()), none, common, attrs)
		}
	}
}

func (t *translator) numbers(name string, points pmetric.NumberDataPointSlice, common []labels.Label) {
	for _, p := range points.All() {
		v := p.DoubleValue()
		if p.ValueType() == pmetric.NumberDataPointValueTypeInt {
			v = float64(p.IntValue())
		}
		t.add(name, millis(p.Timestamp()), v, p.Flags().NoRecordedValue(), common, t.attributes(p.Attributes()))
	}
}

func number(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func (t *translator) histogram(name string, p pmetric.HistogramDataPoint, common []labels.Label) {
	if p.ExplicitBounds().Len() > maxBuckets {
		t.out.reject(TooManyBuckets, 1)
		return
	}
	ts, attrs, none := millis(p.Timestamp()), t.attributes(p.Attributes()), p.Flags().NoRecordedValue()
	bucket := func(le string, n uint64) {
		t.add(name+"_bucket", ts, float64(n), none, common, attrs, labels.Label{Name: "le", Value: le})
	}
	var sum uint64
	for i, bound := range p.ExplicitBounds().All() {
		if i < p.BucketCounts().Len() {
			sum += p.BucketCounts().At(i)
		}
		if !math.IsInf(bound, 1) {
			bucket(number(bound), sum)
		}
	}
	bucket("+Inf", p.Count())
	if p.HasSum() {
		t.add(name+"_sum", ts, p.Sum(), none, common, attrs)
	}
	t.add(name+"_count", ts, float64(p.Count()), none, common, attrs)
}

// powers returns the bounds of buckets for an exponential histogram, as powers of two. They
// must not depend on the data: rate() needs the same buckets all the time.
func powers(unit string) (from, to int) {
	switch unit {
	case "s":
		return -14, 10 // 61 µs to 17 min
	case "ms":
		return -4, 20
	case "us", "ns":
		return 0, 34
	case "By":
		return 4, 34 // 16 bytes to 16 GB
	}
	return -10, 24
}

// exponential turns an exponential histogram into one with fixed bounds. Bounds of the
// source with a scale of 0 and more contain all powers of two, so nothing is lost there.
func (t *translator) exponential(name, unit string, p pmetric.ExponentialHistogramDataPoint, common []labels.Label) {
	ts, attrs, none := millis(p.Timestamp()), t.attributes(p.Attributes()), p.Flags().NoRecordedValue()
	from, to := powers(unit)
	counts := make([]uint64, to-from+2) // the last one is above all bounds
	counts[0] = p.ZeroCount()
	for _, n := range p.Negative().BucketCounts().All() {
		counts[0] += n
	}
	perIndex := math.Ldexp(1, -int(p.Scale()))
	for i, n := range p.Positive().BucketCounts().All() {
		upper := (float64(p.Positive().Offset()) + float64(i) + 1) * perIndex // the bound is two to this power
		slot := math.Ceil(upper) - float64(from)
		counts[int(min(max(slot, 0), float64(len(counts)-1)))] += n
	}
	var sum uint64
	for i := range to - from + 1 {
		sum += counts[i]
		t.add(name+"_bucket", ts, float64(sum), none, common, attrs, labels.Label{Name: "le", Value: number(math.Ldexp(1, from+i))})
	}
	t.add(name+"_bucket", ts, float64(p.Count()), none, common, attrs, labels.Label{Name: "le", Value: "+Inf"})
	if p.HasSum() {
		t.add(name+"_sum", ts, p.Sum(), none, common, attrs)
	}
	t.add(name+"_count", ts, float64(p.Count()), none, common, attrs)
}
