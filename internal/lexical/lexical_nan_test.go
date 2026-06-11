package lexical

import (
	"math"
	"testing"
)

// TestBM25AvgdlZeroNoNaN verifies that when all indexed docs have zero tokens
// (avgdl=0), BM25 Search returns finite scores with no NaN values.
// Regression test for the safeAvgdl guard introduced in run-167.
func TestBM25AvgdlZeroNoNaN(t *testing.T) {
	ix := NewIndex()

	// Add a document with empty content — Tokenize("") returns [] so docLen=0.
	// We bypass the engine's chunker guard to directly test the index invariant.
	tokens := Tokenize("")
	// tokens is empty; manually inject a doc with zero length to trigger avgdl=0.
	// We must also add a real token so BM25 has something to score.
	ix.tf["empty-doc"] = map[string]int{"hello": 1}
	ix.df["hello"] = 1
	ix.docLen["empty-doc"] = 0 // zero token length — triggers avgdl=0
	ix.totalLen += 0
	_ = tokens

	results := ix.Search("hello", 5)

	if len(results) == 0 {
		t.Fatal("expected at least one result for 'hello'")
	}
	for _, r := range results {
		if math.IsNaN(r.Score) {
			t.Fatalf("BM25 score is NaN for doc %q when avgdl=0", r.MemoryID)
		}
		if math.IsInf(r.Score, 0) {
			t.Fatalf("BM25 score is Inf for doc %q when avgdl=0", r.MemoryID)
		}
	}
}

// TestBM25EmptyIndexNoNaN verifies Search on an empty index returns nil safely.
func TestBM25EmptyIndexNoNaN(t *testing.T) {
	ix := NewIndex()
	results := ix.Search("hello world", 5)
	if results != nil {
		t.Fatalf("expected nil for empty index, got %v", results)
	}
}

// TestBM25AllZeroLengthDocs adds multiple zero-length docs and verifies no NaN.
func TestBM25AllZeroLengthDocs(t *testing.T) {
	ix := NewIndex()

	// Inject 3 zero-length docs sharing the same token.
	for _, id := range []string{"d1", "d2", "d3"} {
		ix.tf[id] = map[string]int{"term": 1}
		ix.df["term"] = 3
		ix.docLen[id] = 0
	}
	// totalLen stays 0 — avgdl = 0/3 = 0

	results := ix.Search("term", 5)
	for _, r := range results {
		if math.IsNaN(r.Score) || math.IsInf(r.Score, 0) {
			t.Fatalf("non-finite BM25 score for doc %q: %f", r.MemoryID, r.Score)
		}
	}
}
