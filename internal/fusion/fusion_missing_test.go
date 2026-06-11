package fusion

import "testing"

// P7-006: RRF k constant is configurable — different k values produce different scores
func TestRRFKConfigurable(t *testing.T) {
	lanes := [][]string{{"a", "b"}}

	gotK60 := RRF(lanes, 60, 10)
	gotK10 := RRF(lanes, 10, 10)

	if len(gotK60) != 2 || len(gotK10) != 2 {
		t.Fatalf("expected 2 results each")
	}
	// k=10 → score for rank-1 = 1/(10+1) ≈ 0.0909
	// k=60 → score for rank-1 = 1/(60+1) ≈ 0.0164
	// scores must differ
	if gotK60[0].Score == gotK10[0].Score {
		t.Fatalf("different k should produce different scores; both gave %v", gotK60[0].Score)
	}
	wantK10 := 1.0 / (10.0 + 1.0)
	if abs(gotK10[0].Score-wantK10) > 1e-9 {
		t.Fatalf("k=10 rank-1 score=%v want %v", gotK10[0].Score, wantK10)
	}
	wantK60 := 1.0 / (60.0 + 1.0)
	if abs(gotK60[0].Score-wantK60) > 1e-9 {
		t.Fatalf("k=60 rank-1 score=%v want %v", gotK60[0].Score, wantK60)
	}
}
