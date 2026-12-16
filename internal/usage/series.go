package usage

import (
	"encoding/json"
	"time"
)

// dateLayout is how a UTC day is written in a response and used as a map key.
const dateLayout = "2006-01-02"

// always is the first day of a figure that is read from tables that have always existed.
var always = time.Time{}

// Point is one UTC day of a series; a nil Value means nothing was collected that day yet.
type Point struct {
	Date  string   `json:"date"`
	Value *float64 `json:"value"`
}

// Series is one figure per UTC day over the range, with the range's total, the previous range's total and the change.
// Every pointer is null (never zero) when there is nothing to compare.
type Series struct {
	Points        []Point  `json:"points"`
	Total         *float64 `json:"total"`
	PreviousTotal *float64 `json:"previous_total"`
	Change        *float64 `json:"change"`
}

// Cell is a count of people, or "fewer than Lt" when it is under the small-group threshold. It encodes as an integer
// or as {"lt": k}.
type Cell struct{ N, Lt int }

// window is the range asked for and the one before it, both ending at UTC midnight days.
type window struct {
	today time.Time
	days  int
}

// byDay holds one figure's values by UTC day (its date string); a missing day is zero where data exists.
type byDay map[string]float64

// figure is a series' source: its values, the first day data exists (nil: none yet, every day is null) and whether it
// is a level (total = last day) or a flow (total = sum of the days).
type figure struct {
	values byDay
	first  *time.Time
	level  bool
}

// MarshalJSON writes the count, or {"lt": k} for a small group.
func (c Cell) MarshalJSON() ([]byte, error) {
	if c.Lt > 0 {
		return json.Marshal(struct {
			Lt int `json:"lt"`
		}{c.Lt})
	}

	return json.Marshal(c.N)
}

// cell hides n when it is under the minimum group size.
func cell(n, minGroup int) Cell {
	if n < minGroup {
		return Cell{Lt: minGroup}
	}

	return Cell{N: n}
}

// start is the first day of the previous range, the earliest day any query needs.
func (w window) start() time.Time { return w.today.AddDate(0, 0, -(2*w.days - 1)) }

// current is the days asked for, oldest first.
func (w window) current() []time.Time { return w.span(w.today.AddDate(0, 0, -(w.days - 1))) }

// previous is the same number of days right before the range, oldest first.
func (w window) previous() []time.Time { return w.span(w.start()) }

func (w window) span(from time.Time) []time.Time {
	out := make([]time.Time, w.days)
	for i := range out {
		out[i] = from.AddDate(0, 0, i)
	}

	return out
}

func (f figure) value(day time.Time) *float64 {
	if f.first == nil || day.Before(*f.first) {
		return nil
	}

	v := f.values[day.Format(dateLayout)]

	return &v
}

func (f figure) total(days []time.Time) *float64 {
	if f.level {
		return f.value(days[len(days)-1])
	}

	var sum float64

	seen := false

	for _, d := range days {
		if v := f.value(d); v != nil {
			sum += *v
			seen = true
		}
	}

	if !seen {
		return nil
	}

	return &sum
}

// series builds the response series of f over w.
func (f figure) series(w window) Series {
	cur := w.current()
	out := Series{Points: make([]Point, len(cur))}

	for i, d := range cur {
		out.Points[i] = Point{Date: d.Format(dateLayout), Value: f.value(d)}
	}

	out.Total, out.PreviousTotal = f.total(cur), f.total(w.previous())
	out.Change = change(out.Total, out.PreviousTotal)

	return out
}

// change is (cur - prev) / prev; null when either is null or the previous total is zero.
func change(cur, prev *float64) *float64 {
	if cur == nil || prev == nil || *prev == 0 {
		return nil
	}

	c := (*cur - *prev) / *prev

	return &c
}

// onlyToday is a series that has no history: its one value sits on today's point.
func onlyToday(w window, v float64) Series {
	cur := w.current()
	out := Series{Points: make([]Point, len(cur)), Total: &v}

	for i, d := range cur {
		out.Points[i] = Point{Date: d.Format(dateLayout)}
	}

	out.Points[len(cur)-1].Value = &v

	return out
}
