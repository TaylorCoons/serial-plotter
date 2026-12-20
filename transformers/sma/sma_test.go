package sma

import (
	"math"
	"testing"
)

func TestMovingAverageUsesIncomingSamples(t *testing.T) {
	for _, tc := range []struct {
		name          string
		samples, want []float32
	}{
		{"warm up and rotate", []float32{-3, 0, 9, 3}, []float32{-3, -1.5, 2, 4}},
		{"spike leaves the window", []float32{0, 0, 9, 0, 0, 0}, []float32{0, 0, 3, 3, 3, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter := New(3)
			for i, sample := range tc.samples {
				if got := filter.Compute(sample); got != tc.want[i] {
					t.Errorf("sample %d: average = %v, want %v", i, got, tc.want[i])
				}
			}
		})
	}
}

func TestMovingAverageResetRestartsWindow(t *testing.T) {
	filter := New(3)
	for range 4 {
		filter.Compute(math.MaxFloat32)
	}
	filter.Reset()
	want := []float32{12, 9, 7, 3}
	for i, sample := range []float32{12, 6, 3, 0} {
		if got := filter.Compute(sample); got != want[i] {
			t.Errorf("sample %d after reset: average = %v, want %v", i, got, want[i])
		}
	}
}
