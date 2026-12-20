package passthrough

type Passthrough struct{}

func New() *Passthrough {
	return &Passthrough{}
}

func (p *Passthrough) Compute(datum float32) float32 {
	return datum
}

func (p *Passthrough) Reset() {}
