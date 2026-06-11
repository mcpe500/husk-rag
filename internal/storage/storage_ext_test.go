package storage

import (
	"path/filepath"
	"testing"
)

func TestAllMemories(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.UpsertSource("a", []Memory{sampleMemory("a", 0, []float32{0.1})})
	s.UpsertSource("b", []Memory{sampleMemory("b", 0, []float32{0.2})})
	all, err := s.AllMemories()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2, got %d", len(all))
	}
}

func TestMemoriesByClusters(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m1 := sampleMemory("a", 0, []float32{0.1})
	m1.ClusterID = 5
	m2 := sampleMemory("b", 0, []float32{0.2})
	m2.ClusterID = 7
	s.UpsertSource("a", []Memory{m1})
	s.UpsertSource("b", []Memory{m2})
	got, err := s.MemoriesByClusters([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SourceID != "a" {
		t.Fatalf("expected only cluster 5 member, got %+v", got)
	}
}

func TestClusterPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertCluster(ClusterRow{ID: 1, Centroid: []float32{1, 0, 0}, DataType: "code", MemberCount: 3, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.LoadClusters()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].MemberCount != 3 || rows[0].DataType != "code" {
		t.Fatalf("cluster not persisted: %+v", rows)
	}
	if len(rows[0].Centroid) != 3 || rows[0].Centroid[0] != 1 {
		t.Fatalf("centroid blob wrong: %v", rows[0].Centroid)
	}
	s.Close()
}

func TestIndexLexicalEntry(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.PutLexical("m1", map[string]int{"apple": 2, "banana": 1}); err != nil {
		t.Fatal(err)
	}
	var tf int
	s.db.QueryRow(`SELECT term_freq FROM inverted_index WHERE memory_id='m1' AND token='apple'`).Scan(&tf)
	if tf != 2 {
		t.Fatalf("tf=%d want 2", tf)
	}
}
