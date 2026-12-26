package dashboards

import (
	"cmp"
	"math"
	"slices"
)

// A widget has no coordinates: it goes to the first place where it fits. So the panels are taken in
// bands, what stood side by side, and every band fills all the columns: nothing leaves a hole, also
// where a panel could not be carried over.

const (
	columns   = maxSide
	grafanaH  = 38.0 // a row of the grid of Grafana with its gap, in pixels
	kazamiH   = 84.0
	mostStats = columns / minSide
)

func arrange(parts []part) {
	var band []*part
	bottom := 0.0
	flush := func() {
		arrangeBand(band)
		band = nil
	}
	list := make([]*part, 0, len(parts))
	for i := range parts {
		if parts[i].widget != nil {
			list = append(list, &parts[i])
		}
	}
	for _, p := range list {
		if len(band) > 0 && p.y >= bottom {
			flush()
			bottom = 0
		}
		left, right := math.Round(p.x/2), math.Round((p.x+p.w)/2)
		p.widget.W = min(maxSide, max(minSide, int64(right-left)))
		band, bottom = append(band, p), max(bottom, p.y+p.h)
	}
	flush()
}

// wide tells whether a widget looks good at any width; a number does not.
func wide(w *Widget) bool { return w.Type != "stat" && w.Type != "gauge" && w.Type != "pie" }

func arrangeBand(band []*part) {
	if len(band) == 0 {
		return
	}
	// The ends are rounded, not the heights: two numbers one under the other stay as high as the chart beside them
	line := func(y float64) float64 { return math.Round((y - band[0].y) * grafanaH / kazamiH) }
	for _, p := range band {
		p.widget.H = min(maxSide, max(minSide, int64(line(p.y+p.h)-line(p.y))))
	}
	even := !slices.ContainsFunc(band, func(p *part) bool { return p.y != band[0].y || p.widget.H != band[0].widget.H })
	switch {
	case even:
		fill(band)
	case len(band) > maxWidgets || !tiles(band):
		// Numbers first, then the rest: they stood in columns of different heights
		for _, one := range [][]string{{"stat"}, {"gauge", "pie"}} {
			var small []*part
			for _, p := range band {
				if slices.Contains(one, p.widget.Type) {
					small = append(small, p)
				}
			}
			level(small)
		}
		var rest []*part
		sum := int64(0)
		for _, p := range band {
			if !wide(p.widget) {
				continue
			}
			if sum+p.widget.W > columns {
				level(rest)
				rest, sum = nil, 0
			}
			rest, sum = append(rest, p), sum+p.widget.W
		}
		level(rest)
	}
}

// level makes a row of widgets that had different heights.
func level(row []*part) {
	if len(row) == 0 {
		return
	}
	high := slices.MaxFunc(row, func(a, b *part) int { return cmp.Compare(a.widget.H, b.widget.H) }).widget.H
	for _, p := range row {
		p.widget.H = high
	}
	fill(row)
}

// fill makes widgets of one height take whole rows.
func fill(row []*part) {
	sum := func() (n int64) {
		for _, p := range row {
			n += p.widget.W
		}
		return n
	}
	widest := func(a, b *part) int { return cmp.Compare(a.widget.W, b.widget.W) }
	if len(row) > mostStats {
		rows := (len(row) + mostStats - 1) / mostStats
		for from := 0; rows > 0; rows-- {
			n := (len(row) - from + rows - 1) / rows
			for _, p := range row[from : from+n] {
				p.widget.W = int64(columns / n)
			}
			fill(row[from : from+n])
			from += n
		}
		return
	}
	for sum() > columns {
		slices.MaxFunc(row, widest).widget.W--
	}
	grow := row
	if some := slices.DeleteFunc(slices.Clone(row), func(p *part) bool { return !wide(p.widget) }); len(some) > 0 {
		grow = some
	} else if len(row) == 1 {
		return // a single number does not stretch over the page
	}
	for sum() < columns {
		slices.MinFunc(grow, widest).widget.W++
	}
}

// tiles reports whether widgets fill a rectangle when the page puts them one by one.
func tiles(band []*part) bool {
	var rows [][columns]bool
	free := func(y, x int, w *Widget) bool {
		for i := y; i < y+int(w.H) && i < len(rows); i++ {
			if slices.Contains(rows[i][x:x+int(w.W)], true) {
				return false
			}
		}
		return true
	}
	for _, p := range band {
		w := p.widget
	place:
		for y := 0; ; y++ {
			for x := 0; x+int(w.W) <= columns; x++ {
				if !free(y, x, w) {
					continue
				}
				for len(rows) < y+int(w.H) {
					rows = append(rows, [columns]bool{})
				}
				for i := y; i < y+int(w.H); i++ {
					for k := x; k < x+int(w.W); k++ {
						rows[i][k] = true
					}
				}
				break place
			}
		}
	}
	return !slices.ContainsFunc(rows, func(r [columns]bool) bool { return slices.Contains(r[:], false) })
}
