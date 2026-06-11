package cluster

import (
	"testing"
)

// unit vectors in 3 distinct directions for clean distance reasoning
var (
	vA   = normalize([]float32{1, 0, 0})
	vA2  = normalize([]float32{0.95, 0.05, 0}) // very near A (dist ~0.0014)
	vNear = normalize([]float32{0.9, 0.2, 0})  // near A but dist ~0.024 (> small theta)
	vMid = normalize([]float32{1, 1, 0})       // moderate angle from A (dist ~0.293)
	vB   = normalize([]float32{0, 1, 0})       // orthogonal to A (dist 1.0)
	vC   = normalize([]float32{0, 0, 1})       // orthogonal to A and B
)

func normalize(v []float32) []float32 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	if s == 0 {
		return v
	}
	inv := float32(1.0 / sqrt(s))
	out := make([]float32, len(v))
	for i := range v {
		out[i] = v[i] * inv
	}
	return out
}

func sqrt(x float64) float64 {
	// avoid importing math in test for one call
	if x == 0 {
		return 0
	}
	z := x
	for i := 0; i < 40; i++ {
		z = (z + x/z) / 2
	}
	return z
}

func TestFirstIngestSpawnsCluster(t *testing.T) { // P6-001
	m := NewManager(Config{Theta: 0.35, TopN: 3, FlatThreshold: 2})
	cid, spawned := m.Route(vA, "")
	if !spawned {
		t.Fatal("first ingest should spawn a cluster")
	}
	if cid != 1 {
		t.Fatalf("expected cluster_id 1, got %d", cid)
	}
}

func TestWithinThetaJoins(t *testing.T) { // P6-002, P6-004, P6-005
	m := NewManager(Config{Theta: 0.35, TopN: 3, FlatThreshold: 2})
	cid1, _ := m.Route(vA, "")
	cid2, spawned := m.Route(vA2, "")
	if spawned {
		t.Fatal("near vector should join, not spawn")
	}
	if cid2 != cid1 {
		t.Fatalf("expected join cluster %d, got %d", cid1, cid2)
	}
	if mc := m.MemberCount(cid1); mc != 2 {
		t.Fatalf("member_count=%d want 2", mc)
	}
}

func TestBeyondThetaSpawns(t *testing.T) { // P6-003
	m := NewManager(Config{Theta: 0.35, TopN: 3, FlatThreshold: 2})
	m.Route(vA, "")
	cid, spawned := m.Route(vB, "")
	if !spawned {
		t.Fatal("far vector should spawn new cluster")
	}
	if cid == 1 {
		t.Fatal("should be a different cluster id")
	}
}

func TestCentroidShifts(t *testing.T) { // P6-004
	m := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 2})
	cid, _ := m.Route(vA, "")
	before := append([]float32(nil), m.Centroid(cid)...)
	m.Route(vMid, "") // within large theta, joins and shifts centroid
	after := m.Centroid(cid)
	same := true
	for i := range before {
		if before[i] != after[i] {
			same = false
		}
	}
	if same {
		t.Fatal("centroid should shift after a join")
	}
}

func TestDataTypeHardFilter(t *testing.T) { // P6-006
	m := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 2})
	cidCode, _ := m.Route(vA, "code")
	cidChat, spawned := m.Route(vA2, "chat") // near A but different type
	if !spawned {
		t.Fatal("different data_type must not join even if near")
	}
	if cidChat == cidCode {
		t.Fatal("data_type should isolate clusters")
	}
}

func TestQueryRoutingTopN(t *testing.T) { // P6-007
	m := NewManager(Config{Theta: 0.05, TopN: 2, FlatThreshold: 0})
	c1, _ := m.Route(vA, "")
	c2, _ := m.Route(vB, "")
	c3, _ := m.Route(vC, "")
	got := m.QueryClusters(vA, "")
	if len(got) != 2 {
		t.Fatalf("expected top-2 clusters, got %d", len(got))
	}
	// nearest to vA must be c1
	if got[0] != c1 {
		t.Fatalf("nearest should be c1=%d, got %d", c1, got[0])
	}
	_ = c2
	_ = c3
}

func TestFlatScanFallback(t *testing.T) { // P6-008
	m := NewManager(Config{Theta: 0.05, TopN: 1, FlatThreshold: 100})
	m.Route(vA, "")
	m.Route(vB, "")
	m.Route(vC, "")
	// total members (3) < FlatThreshold (100) → flat scan signaled by empty slice
	got := m.QueryClusters(vA, "")
	if got != nil {
		t.Fatalf("expected nil (flat-scan signal) below threshold, got %v", got)
	}
}

func TestRecallNeighborCovered(t *testing.T) { // P6-009
	// vA and vB are orthogonal (cosine dist = 1.0), guaranteed distinct clusters.
	// With Theta=0.2 and TopN=2 both must appear in routing result.
	m := NewManager(Config{Theta: 0.2, TopN: 2, FlatThreshold: 0})
	c1, spawned1 := m.Route(vA, "")
	c2, spawned2 := m.Route(vB, "") // dist(vA,vB)=1.0 > any reasonable theta
	if !spawned1 || !spawned2 {
		t.Fatalf("both orthogonal vectors must spawn (spawned1=%v spawned2=%v)", spawned1, spawned2)
	}
	if c1 == c2 {
		t.Fatalf("expected distinct cluster IDs, got same: %d", c1)
	}
	got := m.QueryClusters(vA, "")
	found := map[int64]bool{}
	for _, id := range got {
		found[id] = true
	}
	if !found[c1] || !found[c2] {
		t.Fatalf("both clusters should be in routing set (TopN=2): got %v", got)
	}
}

func TestThetaConfigurable(t *testing.T) { // P6-010
	// large theta → join; small theta → spawn, for the same pair
	mJoin := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 0})
	mJoin.Route(vA, "")
	if _, spawned := mJoin.Route(vMid, ""); spawned {
		t.Fatal("large theta should join")
	}
	mSpawn := NewManager(Config{Theta: 0.1, TopN: 3, FlatThreshold: 0})
	mSpawn.Route(vA, "")
	if _, spawned := mSpawn.Route(vB, ""); !spawned {
		t.Fatal("small theta should spawn")
	}
}
