package graph

import (
	"fmt"
	"slices"
	"testing"
)

func TestOverviewKeepsSpikesAtOriginalIndices(t *testing.T) {
	const count = 100_000
	const peak, dip = 54_321, count - 12
	var series Series
	for i := 0; i < count; i++ {
		switch i {
		case peak:
			series.Append(90)
		case dip:
			series.Append(-100)
		default:
			series.Append(0)
		}
	}
	for _, columns := range []int{1, 17, 360, 2048, count} {
		t.Run(fmt.Sprint(columns), func(t *testing.T) {
			view := series.Overview(columns)
			if view.count != count || len(view.points) > 2*columns+2 {
				t.Fatalf("got %d samples with %d points for %d columns", view.count, len(view.points), columns)
			}
			if columns == count && len(view.points) != count {
				t.Fatalf("got %d points with room to show all %d samples", len(view.points), count)
			}
			for i, point := range view.points {
				if point.value != series.Samples()[point.index] || (i > 0 && point.index <= view.points[i-1].index) {
					t.Fatalf("point %d (%+v) does not match the original sequence", i, point)
				}
			}
			for _, point := range []plotPoint{{0, 0}, {peak, 90}, {dip, -100}, {count - 1, 0}} {
				if !slices.Contains(view.points, point) {
					t.Errorf("missing point %+v", point)
				}
			}
		})
	}
}

func TestLatestOverviewExcludesSamplesOutsideUnalignedWindow(t *testing.T) {
	const count, limit = 100_003, 997
	const first = count - limit
	var series Series
	for i := 0; i < count; i++ {
		value := float32(i % 7)
		switch i {
		case first - 1:
			value = 10_000
		case first + 1:
			value = -20
		case count - 12:
			value = 20
		}
		series.Append(value)
	}
	for _, columns := range []int{1, 17, 800, limit} {
		t.Run(fmt.Sprint(columns), func(t *testing.T) {
			view := series.LatestOverview(columns, limit)
			if view.first != first || view.count != limit || len(view.points) > 2*columns+4 {
				t.Fatalf("unexpected window start %d, count %d, points %d", view.first, view.count, len(view.points))
			}
			if len(view.points) == 0 || view.points[0].index != first || view.points[len(view.points)-1].index != count-1 {
				t.Fatal("overview did not keep both endpoints of the window")
			}
			for i, point := range view.points {
				if point.index < first || point.index >= count || (i > 0 && point.index <= view.points[i-1].index) {
					t.Fatalf("point %d has unexpected original index %d", i, point.index)
				}
			}
			if !slices.Contains(view.points, plotPoint{first + 1, -20}) || !slices.Contains(view.points, plotPoint{count - 12, 20}) {
				t.Fatal("overview did not preserve both spikes inside the window")
			}
		})
	}
	if got := series.LatestOverview(100, count+1); got.first != 0 || got.count != count {
		t.Fatalf("limit larger than the capture produced start %d, count %d", got.first, got.count)
	}
}

func TestOverviewWithManyCapturesStaysWidthBounded(t *testing.T) {
	const count, columns = 10_000, 10
	var series Series
	for i := 0; i < count; i++ {
		series.BeginCapture("Ramp")
		series.Append(float32(i % 5))
	}
	view := series.Overview(columns)
	if view.count != count || len(view.points) > 4*columns+2 || len(view.captures) != len(view.points) {
		t.Fatalf("overview of %d samples has %d points and %d represented captures", view.count, len(view.points), len(view.captures))
	}
	for i, capture := range view.captures {
		if capture.pointOffset != i || capture.index != view.points[i].index {
			t.Errorf("capture %+v doesn't start at its sample %+v", capture, view.points[i])
		}
	}
}

func BenchmarkSeriesOverview(b *testing.B) {
	for _, count := range []int{100_000, 1_000_000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			var series Series
			for i := 0; i < count; i++ {
				series.Append(float32(i % 101))
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				series.Overview(800)
			}
		})
	}
}
