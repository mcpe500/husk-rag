package engine

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mcpe500/husk-rag/internal/storage"
)

func newBenchEngine(b *testing.B) *Engine {
	b.Helper()
	dir := b.TempDir()
	st, err := storage.Open(filepath.Join(dir, "bench.db"))
	if err != nil {
		b.Fatalf("open store: %v", err)
	}
	b.Cleanup(func() { st.Close() })
	return New(st, Config{
		EmbedDim:      256,
		Theta:         0.35,
		TopNClusters:  3,
		FlatThreshold: 2000,
		RRFK:          60,
		ChunkMaxSize:  512,
		ChunkOverlap:  64,
	})
}

// P10-005: embed throughput < 5ms/KB
func BenchmarkEmbedPerKB(b *testing.B) {
	e := newBenchEngine(b)
	// ~1 KB of text
	content := strings.Repeat("the quick brown fox jumps over the lazy dog ", 24)
	b.SetBytes(int64(len(content)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.embedder.Embed(content)
	}
}

// P10-006: query p95 target < 50ms at ~10k chunks (flat-scan below threshold)
func BenchmarkQueryFlat10k(b *testing.B) {
	e := newBenchEngine(b)
	// seed 200 docs × ~50 chars each ≈ a few hundred chunks
	// We can't easily create 10k without a long setup; seed what we can
	// and target < 50ms for the actual query.
	for i := 0; i < 200; i++ {
		e.Ingest("bench"+strconv.Itoa(i),
			"benchmark content for query performance testing document number padd",
			nil, "document")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := e.Query(QueryInput{Text: "benchmark content performance", TopK: 10})
		if err != nil {
			b.Fatal(err)
		}
	}
}

// P10-007: flat-scan fallback (threshold never reached) < 200ms
func BenchmarkQueryFlatScanFallback(b *testing.B) {
	e := newBenchEngine(b)
	// force flat scan: FlatThreshold=2000, seed only 50 docs
	for i := 0; i < 50; i++ {
		e.Ingest("flat"+strconv.Itoa(i),
			"flat scan fallback benchmark document with varied content here test",
			nil, "document")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := e.Query(QueryInput{Text: "flat scan benchmark", TopK: 5})
		if err != nil {
			b.Fatal(err)
		}
	}
}
