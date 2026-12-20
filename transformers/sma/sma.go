package sma

type Sma struct {
	samples []float32
	next    int
}

func New(k int) *Sma {
	return &Sma{samples: make([]float32, 0, max(1, k))}
}

func (s *Sma) Compute(datum float32) float32 {
	if cap(s.samples) <= 1 {
		return datum
	}
	if len(s.samples) < cap(s.samples) {
		s.samples = append(s.samples, datum)
	} else {
		s.samples[s.next] = datum
		s.next = (s.next + 1) % len(s.samples)
	}

	// Sum only the small active window so old readings cannot affect later averages.
	var sum float64
	for _, sample := range s.samples {
		sum += float64(sample)
	}
	return float32(sum / float64(len(s.samples)))
}

func (s *Sma) Reset() {
	s.samples = s.samples[:0]
	s.next = 0
}
