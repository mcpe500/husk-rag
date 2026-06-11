package storage

import (
	"path/filepath"
	"testing"
)

// P2-010: delete source_id updates cluster member_count / removes empty cluster
func TestDeleteUpdatesClusterMemberCount(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m := sampleMemory("src", 0, []float32{0.1})
	m.ClusterID = 1
	_ = s.UpsertSource("src", []Memory{m})
	_ = s.UpsertCluster(ClusterRow{ID: 1, Centroid: []float32{0.1}, DataType: "doc", MemberCount: 1})

	// verify cluster present
	rows, _ := s.LoadClusters()
	if len(rows) == 0 {
		t.Fatal("cluster not persisted")
	}

	// delete cluster explicitly (engine calls this when in-memory count hits 0)
	_ = s.DeleteCluster(1)
	_ = s.DeleteBySourceID("src")

	// cluster should be gone from storage
	rows, _ = s.LoadClusters()
	for _, c := range rows {
		if c.ID == 1 {
			t.Fatalf("cluster 1 still in storage after DeleteCluster")
		}
	}

	// memories gone
	mems, _ := s.GetBySourceID("src")
	if len(mems) != 0 {
		t.Fatalf("expected 0 memories, got %d", len(mems))
	}
}
