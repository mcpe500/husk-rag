package fusion

import "testing"

func TestRRFFormula(t *testing.T) { // P7-001
	// single lane, doc at rank 0 → 1/(k+0)
	lanes := [][]string{{"a"}}
	got := RRF(lanes, 60, 10)
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
	want := 1.0 / (60.0 + 1.0) // rank is 1-based in formula
	if abs(got[0].Score-want) > 1e-9 {
		t.Fatalf("score=%v want %v", got[0].Score, want)
	}
}

func TestAgreementBeatsSingleLane(t *testing.T) { // P7-002
	// "x" appears high in both lanes; "y" only in one
	lanes := [][]string{
		{"x", "y"},
		{"x", "z"},
	}
	got := RRF(lanes, 60, 10)
	if got[0].MemoryID != "x" {
		t.Fatalf("doc in both lanes should rank first, got %s", got[0].MemoryID)
	}
}

func TestEmptyLaneNoCrash(t *testing.T) { // P7-003
	lanes := [][]string{
		{},
		{"a", "b"},
	}
	got := RRF(lanes, 60, 10)
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d", len(got))
	}
	if got[0].MemoryID != "a" {
		t.Fatalf("expected a first, got %s", got[0].MemoryID)
	}
}

func TestDedupSumsContributions(t *testing.T) { // P7-004
	lanes := [][]string{
		{"a", "b"},
		{"a", "c"},
	}
	got := RRF(lanes, 60, 10)
	// "a" should appear once with summed score from both lanes
	count := 0
	var aScore float64
	for _, r := range got {
		if r.MemoryID == "a" {
			count++
			aScore = r.Score
		}
	}
	if count != 1 {
		t.Fatalf("expected a deduped to 1 entry, got %d", count)
	}
	want := 1.0/(60.0+1.0) + 1.0/(60.0+1.0)
	if abs(aScore-want) > 1e-9 {
		t.Fatalf("a score=%v want %v", aScore, want)
	}
}

func TestTopKTruncation(t *testing.T) { // P7-005
	lanes := [][]string{{"a", "b", "c", "d", "e"}}
	got := RRF(lanes, 60, 3)
	if len(got) != 3 {
		t.Fatalf("expected 3 after truncation, got %d", len(got))
	}
}

func TestDeterministicTieBreak(t *testing.T) { // P7-007
	// two docs with identical scores → stable order by id
	lanes := [][]string{{"b"}, {"a"}}
	got := RRF(lanes, 60, 10)
	if len(got) != 2 {
		t.Fatalf("expected 2, got %d", len(got))
	}
	// equal scores → tiebreak by id ascending
	if got[0].MemoryID != "a" || got[1].MemoryID != "b" {
		t.Fatalf("tie not broken by id: %v", got)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
