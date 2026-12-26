package metrics

import (
	"slices"
	"strings"

	"github.com/prometheus/prometheus/promql/parser"
)

// NameUnit tells the unit of a metric by the end of its name, as Prometheus recommends to name them.
func NameUnit(name string) string {
	for _, u := range []struct{ suffix, unit string }{
		{"_percent", "percent"}, {"_bytes_total", "bytes_counter"}, {"_bytes", "bytes"}, {"_bytes_per_second", "bytes_rate"},
		{"_seconds", "seconds"}, {"_celsius", "celsius"}, {"_total", "counter"},
	} {
		if strings.HasSuffix(name, u.suffix) {
			return u.unit
		}
	}
	return "none"
}

// Unit tells in what units the result of a query is. After arithmetic that may convert units
// it does not guess. src/lib/promql/format.js of the UI does the same for the demo.
func (x *Expr) Unit() string { return unitOf(x.tree) }

func unitOf(n parser.Expr) string {
	switch n := n.(type) {
	case *parser.VectorSelector:
		return NameUnit(n.Name)
	case *parser.MatrixSelector:
		return unitOf(n.VectorSelector)
	case *parser.SubqueryExpr:
		return unitOf(n.Expr)
	case *parser.StepInvariantExpr:
		return unitOf(n.Expr)
	case *parser.ParenExpr:
		return unitOf(n.Expr)
	case *parser.UnaryExpr:
		return unitOf(n.Expr)
	case *parser.Call:
		return unitOfCall(n)
	case *parser.AggregateExpr:
		if slices.Contains([]parser.ItemType{parser.COUNT, parser.COUNT_VALUES, parser.GROUP, parser.STDVAR}, n.Op) {
			return "none"
		}
		return unitOf(n.Expr)
	case *parser.BinaryExpr:
		l, r := unitOf(n.LHS), unitOf(n.RHS)
		if n.Op.IsComparisonOperator() && !n.ReturnBool || n.Op == parser.ADD || n.Op == parser.SUB || n.Op.IsSetOperator() {
			if _, number := n.LHS.(*parser.NumberLiteral); number {
				return r
			}
			return l
		}
	}
	return "none"
}

func unitOfCall(n *parser.Call) string {
	inner := "none"
	if len(n.Args) > 0 {
		inner = unitOf(n.Args[0])
	}
	switch n.Func.Name {
	case "rate", "irate":
		switch inner {
		case "bytes_counter":
			return "bytes_rate"
		case "counter":
			return "per_sec"
		}
		return "none"
	case "increase", "delta", "idelta":
		if inner == "bytes_counter" {
			return "bytes"
		}
		return "none"
	case "histogram_quantile":
		return bucketUnit(n.Args[1])
	case "avg_over_time", "min_over_time", "max_over_time", "last_over_time", "quantile_over_time", "abs", "ceil", "floor",
		"round", "clamp", "clamp_min", "clamp_max", "sort", "sort_desc", "label_replace", "label_join", "sum_over_time":
		if n.Func.Name == "quantile_over_time" {
			inner = unitOf(n.Args[1])
		}
		if inner == "counter" || inner == "bytes_counter" {
			return "none"
		}
		return inner
	}
	return "none"
}

// bucketUnit finds the unit of the buckets of a histogram: x_seconds_bucket holds seconds.
func bucketUnit(n parser.Node) (unit string) {
	unit = "none"
	parser.Inspect(n, func(n parser.Node, _ []parser.Node) error {
		if sel, ok := n.(*parser.VectorSelector); ok {
			unit = NameUnit(strings.TrimSuffix(sel.Name, "_bucket"))
		}
		return nil
	})
	return unit
}
