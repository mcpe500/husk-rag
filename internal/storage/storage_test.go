package storage

import (
	"encoding/json"
	"math"
	"path/filepath"
	"sync"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sampleMemory(source string, idx int, vec []float32) Memory {
	return Memory{
		MemoryID:   source + "-" + itoa(idx),
		SourceID:   source,
		ChunkIndex: idx,
		ClusterID:  1,
		Content:    "content " + itoa(idx),
		Metadata:   json.RawMessage(`{"type":"document"}`),
		Vector:     vec,
		CreatedAt:  1.0,
		UpdatedAt:  1.0,
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		p--
		b[p] = '-'
	}
	return string(b[p:])
}

func TestOpenCreatesSchema(t *testing.T) { // P2-001
	s := openTestStore(t)
	tables := []string{"clusters", "memories", "inverted_index", "corpus_stats"}
	for _, tbl := range tables {
		var name string
		err := s.db.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %q missing: %v", tbl, err)
		}
	}
}

func TestWALMode(t *testing.T) { // P2-002
	s := openTestStore(t)
	var mode string
	if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("expected wal, got %q", mode)
	}
}

func TestInsertAndGetByMemoryID(t *testing.T) { // P2-003
	s := openTestStore(t)
	m := sampleMemory("doc1", 0, []float32{0.1, 0.2, 0.3})
	if err := s.InsertMemory(m); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := s.GetByMemoryID(m.MemoryID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.SourceID != "doc1" || got.Content != "content 0" {
		t.Fatalf("mismatch: %+v", got)
	}
}

func TestVectorBlobRoundTrip(t *testing.T) { // P2-004
	s := openTestStore(t)
	vec := []float32{0.1, -0.5, 3.14159, 0, math.MaxFloat32, -math.MaxFloat32}
	m := sampleMemory("doc1", 0, vec)
	if err := s.InsertMemory(m); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := s.GetByMemoryID(m.MemoryID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Vector) != len(vec) {
		t.Fatalf("len mismatch: %d vs %d", len(got.Vector), len(vec))
	}
	for i := range vec {
		if got.Vector[i] != vec[i] {
			t.Errorf("vec[%d]: got %v want %v", i, got.Vector[i], vec[i])
		}
	}
}

func TestGetBySourceIDOrdered(t *testing.T) { // P2-005
	s := openTestStore(t)
	// insert out of order
	for _, idx := range []int{2, 0, 1} {
		if err := s.InsertMemory(sampleMemory("doc1", idx, []float32{float32(idx)})); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	mems, err := s.GetBySourceID("doc1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(mems) != 3 {
		t.Fatalf("expected 3, got %d", len(mems))
	}
	for i, m := range mems {
		if m.ChunkIndex != i {
			t.Errorf("position %d has chunk_index %d", i, m.ChunkIndex)
		}
	}
}

func TestUniqueConstraint(t *testing.T) { // P2-006
	s := openTestStore(t)
	m := sampleMemory("doc1", 0, []float32{0.1})
	if err := s.InsertMemory(m); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	m2 := m
	m2.MemoryID = "different-id"
	if err := s.InsertMemory(m2); err == nil {
		t.Fatal("expected UNIQUE(source_id,chunk_index) violation")
	}
}

func TestUpsertReplacesChunks(t *testing.T) { // P2-007
	s := openTestStore(t)
	old := []Memory{
		sampleMemory("doc1", 0, []float32{0.1}),
		sampleMemory("doc1", 1, []float32{0.2}),
		sampleMemory("doc1", 2, []float32{0.3}),
	}
	if err := s.UpsertSource("doc1", old); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	// re-ingest with fewer chunks
	newer := []Memory{
		{MemoryID: "doc1-new0", SourceID: "doc1", ChunkIndex: 0, ClusterID: 1,
			Content: "new content", Vector: []float32{0.9}, CreatedAt: 2, UpdatedAt: 2},
	}
	if err := s.UpsertSource("doc1", newer); err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	mems, err := s.GetBySourceID("doc1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(mems) != 1 {
		t.Fatalf("expected 1 chunk after re-ingest, got %d", len(mems))
	}
	if mems[0].Content != "new content" {
		t.Fatalf("old content not replaced: %q", mems[0].Content)
	}
}

func TestDeleteBySourceID(t *testing.T) { // P2-009
	s := openTestStore(t)
	if err := s.UpsertSource("doc1", []Memory{sampleMemory("doc1", 0, []float32{0.1})}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := s.DeleteBySourceID("doc1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	mems, err := s.GetBySourceID("doc1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(mems) != 0 {
		t.Fatalf("expected 0 after delete, got %d", len(mems))
	}
}

func TestMetadataRoundTrip(t *testing.T) { // P2-012
	s := openTestStore(t)
	m := sampleMemory("doc1", 0, []float32{0.1})
	m.Metadata = json.RawMessage(`{"type":"code","nested":{"lang":"go","lines":42}}`)
	if err := s.InsertMemory(m); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := s.GetByMemoryID(m.MemoryID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	var orig, round map[string]any
	_ = json.Unmarshal(m.Metadata, &orig)
	if err := json.Unmarshal(got.Metadata, &round); err != nil {
		t.Fatalf("metadata not valid json: %v", err)
	}
	if round["type"] != "code" {
		t.Fatalf("metadata lost: %v", round)
	}
}

func TestConcurrentWrites(t *testing.T) { // P2-011
	s := openTestStore(t)
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			src := "doc" + itoa(n)
			if err := s.UpsertSource(src, []Memory{sampleMemory(src, 0, []float32{float32(n)})}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent write error: %v", err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM memories`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 10 {
		t.Fatalf("expected 10 rows, got %d", count)
	}
}

func TestCountChunks(t *testing.T) {
	s := openTestStore(t)
	if err := s.UpsertSource("doc1", []Memory{
		sampleMemory("doc1", 0, []float32{0.1}),
		sampleMemory("doc1", 1, []float32{0.2}),
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	n, err := s.CountChunks()
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2, got %d", n)
	}
}
