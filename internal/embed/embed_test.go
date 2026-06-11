package embed

import (
	"math"
	"testing"
)

func l2norm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func cosine(a, b []float32) float64 {
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	return dot // both L2-normalized → dot == cosine
}

func TestOutputDimension(t *testing.T) { // P4-001
	e := New(256)
	v := e.Embed("hello world")
	if len(v) != 256 {
		t.Fatalf("expected dim 256, got %d", len(v))
	}
}

func TestDeterminism(t *testing.T) { // P4-002
	e := New(256)
	a := e.Embed("the quick brown fox")
	b := e.Embed("the quick brown fox")
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic at %d: %v vs %v", i, a[i], b[i])
		}
	}
}

func TestL2Normalized(t *testing.T) { // P4-003
	e := New(256)
	v := e.Embed("some representative content here")
	n := l2norm(v)
	if math.Abs(n-1.0) > 1e-5 {
		t.Fatalf("expected unit norm, got %f", n)
	}
}

func TestDifferentInputsDifferentVectors(t *testing.T) { // P4-004
	e := New(256)
	a := e.Embed("machine learning algorithms")
	b := e.Embed("cooking pasta recipes")
	if cosine(a, b) > 0.9 {
		t.Fatalf("unrelated texts too similar: %f", cosine(a, b))
	}
}

func TestEmptyStringZeroVector(t *testing.T) { // P4-005
	e := New(256)
	v := e.Embed("")
	if len(v) != 256 {
		t.Fatalf("dim wrong: %d", len(v))
	}
	for _, x := range v {
		if x != 0 {
			t.Fatalf("expected zero vector for empty input")
		}
	}
}

func TestTypoSimilarity(t *testing.T) { // P4-006
	e := New(256)
	a := e.Embed("database connection pool")
	b := e.Embed("databse conection pool") // typos
	sim := cosine(a, b)
	if sim < 0.6 {
		t.Fatalf("typo variant should stay similar, got %f", sim)
	}
}

func TestUnrelatedLowSimilarity(t *testing.T) { // P4-007
	e := New(256)
	a := e.Embed("quantum physics research paper")
	b := e.Embed("banana smoothie breakfast")
	if cosine(a, b) > 0.7 {
		t.Fatalf("unrelated too close: %f", cosine(a, b))
	}
}

func TestLongInputBounded(t *testing.T) { // P4-008
	e := New(256)
	long := ""
	for i := 0; i < 5000; i++ {
		long += "word "
	}
	v := e.Embed(long)
	n := l2norm(v)
	if math.Abs(n-1.0) > 1e-5 {
		t.Fatalf("long input not normalized: %f", n)
	}
}

func TestUnicodeNoPanic(t *testing.T) { // P4-010
	e := New(256)
	v := e.Embed("日本語のテキスト émojis 🚀 café")
	if len(v) != 256 {
		t.Fatalf("dim wrong: %d", len(v))
	}
	_ = l2norm(v)
}
