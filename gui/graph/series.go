package graph

import (
	"math"
	"math/bits"
	"slices"
	"sort"
)

const baseBlockSize = 64

type extrema struct {
	low, high int
}

var emptyExtrema = extrema{-1, -1}

type plotPoint struct {
	index int
	value float32
}

type captureStart struct {
	index int
	label string
}

type sampleGap struct {
	first, last int
}

// Overview holds the points to draw at the current width using original sample indices.
type Overview struct {
	first    int
	count    int
	points   []plotPoint
	captures []captureStart
	breaks   []int // Point offsets where a new trace begins.
}

// Series stores all samples and indexes the extrema of completed blocks.
type Series struct {
	samples  []float32
	levels   [][]extrema // Level n summarizes blocks of baseBlockSize << n samples.
	tail     extrema
	captures []captureStart
	gaps     []sampleGap
}

// BeginCapture labels subsequent samples and starts a new trace at the next sample.
func (s *Series) BeginCapture(label string) {
	start := captureStart{index: len(s.samples), label: label}
	last := len(s.captures) - 1
	if last >= 0 && s.captures[last].index == start.index {
		s.captures[last] = start
		return
	}
	s.captures = append(s.captures, start)
}

func (s *Series) captureAfter(index int) int {
	return sort.Search(len(s.captures), func(i int) bool { return s.captures[i].index > index })
}

func (s *Series) gapAtOrAfter(index int) int {
	return sort.Search(len(s.gaps), func(i int) bool { return s.gaps[i].last >= index })
}

// AppendGap reserves a sample index without drawing a value there.
func (s *Series) AppendGap() {
	s.Append(float32(math.NaN()))
}

func (s *Series) Append(value float32) {
	index := len(s.samples)
	s.samples = append(s.samples, value)
	point := s.pointExtrema(index)
	if point.low < 0 {
		last := len(s.gaps) - 1
		if last >= 0 && s.gaps[last].last == index-1 {
			s.gaps[last].last = index
		} else {
			s.gaps = append(s.gaps, sampleGap{first: index, last: index})
		}
	}
	if index%baseBlockSize == 0 {
		s.tail = point
	} else {
		s.tail = s.merge(s.tail, point)
	}
	if len(s.samples)%baseBlockSize != 0 {
		return
	}

	block := s.tail
	for level := 0; ; level++ {
		if level == len(s.levels) {
			s.levels = append(s.levels, nil)
		}
		blocks := append(s.levels[level], block)
		s.levels[level] = blocks
		if len(blocks)%2 != 0 {
			return
		}
		block = s.merge(blocks[len(blocks)-2], block)
	}
}

// Samples returns a read-only view of the current prefix. Appending preserves it.
func (s *Series) Samples() []float32 {
	return s.samples[:len(s.samples):len(s.samples)]
}

// Overview keeps the minimum and maximum in each horizontal bucket, in capture order.
func (s *Series) Overview(columns int) Overview {
	return s.LatestOverview(columns, 0)
}

// LatestOverview summarizes the latest limit samples, or the full capture for limit <= 0.
func (s *Series) LatestOverview(columns, limit int) Overview {
	end := len(s.samples)
	first := 0
	if limit > 0 && limit < end {
		first = end - limit
	}
	count := end - first
	if count == 0 {
		return Overview{}
	}
	columns = max(1, min(columns, count))
	// Round up to a power of two so buckets align with the indexed blocks.
	bucketSize := 1 << bits.Len(uint((count-1)/columns))
	firstBucket := first / bucketSize
	bucketCount := (end-1)/bucketSize - firstBucket + 1
	view := Overview{first: first, count: count, points: make([]plotPoint, 0, min(count, 2*bucketCount+2))}
	nextCapture := max(0, s.captureAfter(first)-1)
	nextGap := s.gapAtOrAfter(first)
	addPoint := func(index int) {
		if index < first || math.IsNaN(float64(s.samples[index])) || (len(view.points) > 0 && index <= view.points[len(view.points)-1].index) {
			return
		}
		breakBefore := false
		if nextCapture < len(s.captures) && s.captures[nextCapture].index <= index {
			nextCapture = s.captureAfter(index)
			view.captures = append(view.captures, s.captures[nextCapture-1])
			breakBefore = true
		}
		if nextGap < len(s.gaps) && s.gaps[nextGap].last < index {
			nextGap = s.gapAtOrAfter(index)
			breakBefore = true
		}
		if breakBefore && len(view.points) > 0 {
			view.breaks = append(view.breaks, len(view.points))
		}
		view.points = append(view.points, plotPoint{index, s.samples[index]})
	}
	addPoint(first)
	for bucket := firstBucket * bucketSize; bucket < end; bucket += bucketSize {
		start, stop := max(first, bucket), min(bucket+bucketSize, end)
		limits := s.rangeExtrema(start, stop)
		indices := [6]int{limits.low, limits.high}
		keep := indices[:2]
		if nextCapture < len(s.captures) && s.captures[nextCapture].index < stop {
			// Keep both sides of the first boundary in this bucket. Additional
			// captures in the same bucket are represented if they supply extrema.
			i := max(nextCapture, s.captureAfter(start-1))
			if i < len(s.captures) && s.captures[i].index < stop {
				boundary := s.captures[i].index
				keep = append(keep, max(first, boundary-1), boundary)
			}
		}
		if len(s.gaps) > 0 {
			// Preserve edges of a gap as well as the extrema in this bucket.
			if i := s.gapAtOrAfter(start - 1); i < len(s.gaps) && s.gaps[i].first < stop {
				gap := s.gaps[i]
				keep = append(keep, gap.first-1)
				if gap.last+1 < stop {
					keep = append(keep, gap.last+1)
				}
			}
		}
		slices.Sort(keep)
		for _, index := range keep {
			addPoint(index)
		}
	}
	addPoint(end - 1)
	return view
}

func (s *Series) rangeExtrema(start, end int) extrema {
	limits := emptyExtrema
	if len(s.levels) > 0 {
		// A recent window can start in the middle of a stored block.
		for start < end && start%baseBlockSize != 0 {
			limits = s.merge(limits, s.pointExtrema(start))
			start++
		}
		for end-start >= baseBlockSize {
			fits := bits.Len(uint((end-start)/baseBlockSize)) - 1
			aligned := bits.TrailingZeros(uint(start / baseBlockSize))
			level := min(fits, aligned)
			width := baseBlockSize << level
			limits = s.merge(limits, s.levels[level][start/width])
			start += width
		}
	}
	// Scan any trailing partial block, or the entire range for a standalone slice.
	for i := start; i < end; i++ {
		limits = s.merge(limits, s.pointExtrema(i))
	}
	return limits
}

func (s *Series) pointExtrema(index int) extrema {
	if math.IsNaN(float64(s.samples[index])) {
		return emptyExtrema
	}
	return extrema{low: index, high: index}
}

func (s *Series) merge(a, b extrema) extrema {
	if a.low < 0 {
		return b
	}
	if b.low < 0 {
		return a
	}
	if s.samples[b.low] < s.samples[a.low] {
		a.low = b.low
	}
	if s.samples[b.high] > s.samples[a.high] {
		a.high = b.high
	}
	return a
}
