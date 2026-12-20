package graph

import (
	"math"
	"strconv"
	"strings"
)

type axisTick struct {
	value float64
	label string
}

type yScale struct {
	realizedMin, realizedMax float64
	yTicks                   []axisTick
}

func newYScale(low, high float64, intervals int) yScale {
	if low == high {
		padding := max(0.5, math.Abs(low)*0.01)
		return yScale{
			realizedMin: low - padding,
			realizedMax: high + padding,
			yTicks:      []axisTick{{low, strconv.FormatFloat(low, 'g', -1, 32)}},
		}
	}

	step, exponent := yTickStep((high - low) / float64(intervals))
	first := int64(math.Floor(gridIndex(low, step)))
	last := int64(math.Ceil(gridIndex(high, step)))
	ticks := make([]axisTick, 0, last-first+1)
	for i := first; i <= last; i++ {
		value := float64(i) * step
		ticks = append(ticks, axisTick{value, yTickLabel(value, exponent)})
	}
	padding := step / 10
	return yScale{
		realizedMin: min(low, ticks[0].value) - padding,
		realizedMax: max(high, ticks[len(ticks)-1].value) + padding,
		yTicks:      ticks,
	}
}

// yTickStep rounds up to a multiple of 1, 2, or 5 at the selected decimal scale.
func yTickStep(minimum float64) (step float64, exponent int) {
	exponent = int(math.Floor(math.Log10(minimum)))
	unit := math.Pow10(exponent)
	for _, factor := range []float64{1, 2, 5} {
		if step := factor * unit; step >= minimum {
			return step, exponent
		}
	}
	return math.Pow10(exponent + 1), exponent + 1
}

func gridIndex(value, step float64) float64 {
	index := value / step
	nearest := math.Round(index)
	// Match the precision of incoming samples so a value like 21.2 does not
	// need an extra tick just because its float32 representation is slightly high.
	if float32(nearest*step) == float32(value) {
		return nearest
	}
	return index
}

func yTickLabel(value float64, exponent int) string {
	if value == 0 {
		return "0"
	}
	places := max(0, -exponent)
	if places > 6 || math.Abs(value) >= 1e7 {
		order := int(math.Floor(math.Log10(math.Abs(value))))
		return strconv.FormatFloat(value, 'g', max(1, order-exponent+1), 64)
	}
	label := strconv.FormatFloat(value, 'f', places, 64)
	if places > 0 {
		label = strings.TrimRight(strings.TrimRight(label, "0"), ".")
	}
	return label
}
