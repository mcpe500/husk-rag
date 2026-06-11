package cluster

import "testing"

// P6-011: centroid recompute on member delete via Decrement
func TestDecrementRemovesEmptyCluster(t *testing.T) {
	m := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 0})
	cid, _ := m.Route(vA, "doc")

	if m.MemberCount(cid) != 1 {
		t.Fatalf("expected 1 member, got %d", m.MemberCount(cid))
	}

	m.Decrement(cid, 1)

	// cluster should be gone
	if _, ok := m.Get(cid); ok {
		t.Fatalf("cluster %d still exists after decrement to 0", cid)
	}
	if m.MemberCount(cid) != 0 {
		t.Fatalf("expected 0 member count, got %d", m.MemberCount(cid))
	}
}

// P6-011b: Decrement on multi-member cluster reduces count without removal
func TestDecrementReducesCount(t *testing.T) {
	m := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 0})
	cid, _ := m.Route(vA, "doc")
	m.Route(vA, "doc") // join same cluster
	m.Route(vA, "doc") // join same cluster

	if m.MemberCount(cid) != 3 {
		t.Fatalf("expected 3 members, got %d", m.MemberCount(cid))
	}

	m.Decrement(cid, 2)

	if m.MemberCount(cid) != 1 {
		t.Fatalf("expected 1 member after -2, got %d", m.MemberCount(cid))
	}
	// cluster still exists
	if _, ok := m.Get(cid); !ok {
		t.Fatal("cluster removed prematurely")
	}
}

// P6-011c: total tracks correctly across Route and Decrement
func TestTotalTracksDecrement(t *testing.T) {
	m := NewManager(Config{Theta: 0.9, TopN: 3, FlatThreshold: 0})
	m.Route(vA, "doc")
	m.Route(vA, "doc")
	cid3, _ := m.Route(vB, "doc")

	if m.total != 3 {
		t.Fatalf("expected total=3, got %d", m.total)
	}

	m.Decrement(cid3, 1)
	if m.total != 2 {
		t.Fatalf("expected total=2 after decrement, got %d", m.total)
	}
}
