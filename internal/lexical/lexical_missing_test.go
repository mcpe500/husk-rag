package lexical

import "testing"

// P5-008: BM25 ranking is stable for equal scores (tiebreak by memoryID)
func TestBM25TieScoreStable(t *testing.T) {
	// Two docs with identical single-token content → equal BM25 scores.
	// Result order must be deterministic (lexicographic by MemoryID).
	idx := NewIndex()
	idx.Add("zz-doc", "florp")
	idx.Add("aa-doc", "florp")
	idx.Add("mm-doc", "florp")

	for i := 0; i < 10; i++ {
		results := idx.Search("florp", 10)
		if len(results) != 3 {
			t.Fatalf("run %d: expected 3 results, got %d", i, len(results))
		}
		if results[0].MemoryID != "aa-doc" || results[1].MemoryID != "mm-doc" || results[2].MemoryID != "zz-doc" {
			t.Fatalf("run %d: unstable tie order: %v %v %v",
				i, results[0].MemoryID, results[1].MemoryID, results[2].MemoryID)
		}
	}
}
