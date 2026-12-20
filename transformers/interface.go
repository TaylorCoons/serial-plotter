package transformers

type Transformer interface {
	Compute(datum float32) float32
	Reset()
}
