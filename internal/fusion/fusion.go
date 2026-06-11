package fusion

import "sort"

// Result is a fused, scored document.
type Result struct {
	MemoryID string
	Score    float64
}

// RRF combines multiple ranked candidate lists (one per retrieval lane) using
// Reciprocal Rank Fusion: score(d) = Σ_lane 1/(k + rank_lane(d)), where rank is
// 1-based. Lists need not share scale or length. Returns up to topK results,
// highest score first, with a stable id tiebreak. topK<=0 returns all.
func RRF(lanes [][]string, k int, topK int) []Result {
	if k <= 0 {
		k = 60
	}
	scores := make(map[string]float64)
	for _, lane := range lanes {
		for rank, id := range lane {
			scores[id] += 1.0 / float64(k+rank+1) // rank+1 → 1-based
		}
	}

	out := make([]Result, 0, len(scores))
	for id, sc := range scores {
		out = append(out, Result{MemoryID: id, Score: sc})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].MemoryID < out[j].MemoryID
		}
		return out[i].Score > out[j].Score
	})
	if topK > 0 && len(out) > topK {
		out = out[:topK]
	}
	return out
}
