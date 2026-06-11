package cluster

import "testing"

// TestSnapshotRestoreRoundtrip verifies that RestoreSnapshot fully restores
// the cluster manager to its pre-mutation state.
func TestSnapshotRestoreRoundtrip(t *testing.T) {
	m := NewManager(Config{Theta: 0.5, TopN: 3, FlatThreshold: 0})

	// Add two clusters.
	m.Route(vA, "doc")
	m.Route(vB, "doc")

	preSnap := m.SnapshotMembers()
	preTotal := m.Total()

	// Build centroid snapshot.
	centroids := make(map[int64][]float32)
	for id := range preSnap {
		if c := m.Centroid(id); c != nil {
			centroids[id] = append([]float32(nil), c...)
		}
	}

	// Mutate: add more routes.
	m.Route(vMid, "doc")
	m.Route(vA, "doc")

	// Restore.
	m.RestoreSnapshot(preSnap, centroids, "doc")

	// Total must match.
	if m.Total() != preTotal {
		t.Fatalf("Total after restore: got %d want %d", m.Total(), preTotal)
	}

	// Member counts must match.
	for id, want := range preSnap {
		got := m.MemberCount(id)
		if got != want {
			t.Fatalf("cluster %d: MemberCount after restore got %d want %d", id, got, want)
		}
	}
}

// TestSnapshotRestoreDeletedCluster verifies that a cluster deleted during
// mutation is re-added by RestoreSnapshot.
func TestSnapshotRestoreDeletedCluster(t *testing.T) {
	m := NewManager(Config{Theta: 0.01, TopN: 3, FlatThreshold: 0})

	// Spawn two distant clusters.
	cid1, _ := m.Route(vA, "doc")
	cid2, _ := m.Route(vB, "doc")

	snap := m.SnapshotMembers() // {cid1:1, cid2:1}
	centroids := map[int64][]float32{
		cid1: append([]float32(nil), m.Centroid(cid1)...),
		cid2: append([]float32(nil), m.Centroid(cid2)...),
	}

	// Decrement cid1 to zero → Decrement removes it.
	m.Decrement(cid1, 1)
	if m.MemberCount(cid1) != 0 {
		t.Fatalf("expected cid1 removed, got %d members", m.MemberCount(cid1))
	}

	// RestoreSnapshot must bring cid1 back.
	m.RestoreSnapshot(snap, centroids, "doc")

	if m.MemberCount(cid1) != 1 {
		t.Fatalf("cid1 not restored: got %d want 1", m.MemberCount(cid1))
	}
	if m.MemberCount(cid2) != 1 {
		t.Fatalf("cid2 wrong after restore: got %d want 1", m.MemberCount(cid2))
	}
	if m.Total() != 2 {
		t.Fatalf("Total after restore: got %d want 2", m.Total())
	}
}
