package site

import (
	"math"
	"strconv"

	"github.com/renatoanogueira/online-cv/internal/content"
)

// bar is the position of a job on the chart, in percent of the width.
type bar struct{ X, Width string }

// mark is a year written on the axis.
type mark struct {
	X    string
	Year int
}

// minWidth, in years, keeps a one-year job visible.
const minWidth = 0.5

// moment turns YYYY or YYYY-MM into years. With only the year, it is its start;
// with the month, the start or the end of the month.
func moment(v string, endOfMonth bool) float64 {
	year, _ := strconv.Atoi(v[:4])
	if len(v) < 7 {
		return float64(year)
	}
	month, _ := strconv.Atoi(v[5:7])
	if !endOfMonth {
		month--
	}
	return float64(year) + float64(month)/12
}

// timeline fills each job's bar and returns the years of the axis. The chart
// goes from the first job to the year after the update; the current job ends on
// the update date, never on the clock.
func timeline(common content.Common, jobs []job) []mark {
	if len(jobs) == 0 {
		return nil
	}
	today := moment(common.Updated, true)
	year := int(moment(common.Updated[:4], false))
	first, last := year, year+1
	for _, e := range common.Experience {
		first = min(first, int(moment(e.Start, false)))
		if e.End != content.Current {
			last = max(last, int(math.Ceil(moment(e.End, true))))
		}
	}
	total := float64(last - first)
	pct := func(years float64) float64 { return math.Max(0, math.Min(100, years/total*100)) }
	text := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

	for i, e := range common.Experience {
		start, end := moment(e.Start, false), today
		if e.End != content.Current {
			end = moment(e.End, true)
		}
		width := pct(math.Max(end-start, minWidth))
		x := math.Min(pct(start-float64(first)), 100-width)
		jobs[i].Bar = bar{X: text(x), Width: text(width)}
	}

	step := max(1, (last-first+3)/4)
	var axis []mark
	for y := first; y < last; y += step {
		axis = append(axis, mark{X: text(pct(float64(y - first))), Year: y})
	}
	return axis
}
