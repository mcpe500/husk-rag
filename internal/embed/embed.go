package embed

import (
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// Embedder produces a fixed-dimension dense vector from text using feature
// hashing over character and word n-grams. No learned weights, no model file:
// deterministic, instant, embedded in the binary.
type Embedder struct {
	dim int
}

func New(dim int) *Embedder {
	if dim <= 0 {
		dim = 256
	}
	return &Embedder{dim: dim}
}

func (e *Embedder) Dim() int { return e.dim }

// Embed returns an L2-normalized vector. Empty/whitespace input returns a zero
// vector of the configured dimension.
func (e *Embedder) Embed(text string) []float32 {
	v := make([]float32, e.dim)
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return v
	}

	// Lane V components:
	//  - character 3-grams over normalized runes (typo tolerance, code symbols)
	//  - word unigrams and bigrams (lexical/semantic shape)
	addCharNgrams(v, text, 3)
	addWordNgrams(v, text)

	l2normalize(v)
	return v
}

// feature applies the signed hashing trick: one hash selects the bucket, the
// low bit of a second hash selects the sign, reducing collision bias.
func feature(v []float32, token string) {
	h := fnv.New64a()
	h.Write([]byte(token))
	sum := h.Sum64()
	idx := int(sum % uint64(len(v)))
	if sum&(1<<63) != 0 {
		v[idx] -= 1
	} else {
		v[idx] += 1
	}
}

func addCharNgrams(v []float32, text string, n int) {
	r := []rune(text)
	if len(r) < n {
		feature(v, "c:"+text)
		return
	}
	for i := 0; i+n <= len(r); i++ {
		feature(v, "c:"+string(r[i:i+n]))
	}
}

func addWordNgrams(v []float32, text string) {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	for i, w := range words {
		feature(v, "w:"+w)
		if i > 0 {
			feature(v, "b:"+words[i-1]+" "+w)
		}
	}
}

func l2normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return
	}
	inv := float32(1.0 / math.Sqrt(sum))
	for i := range v {
		v[i] *= inv
	}
}
