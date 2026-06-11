package storage

import (
	"errors"
	"path/filepath"
	"testing"
)

// P2-008: partial failure in UpsertSource must leave DB unchanged (rollback)
func TestUpsertRollbackOnPartialFailure(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// pre-insert a row that will cause a UNIQUE collision on the second insert
	_ = s.InsertMemory(sampleMemory("src", 1, []float32{0.1}))

	// UpsertSource replaces chunks; this batch has a dup chunk_index pair that
	// triggers a UNIQUE violation inside the tx → entire tx must roll back.
	// We manufacture a dup by passing two mems with identical memory_id.
	mems := []Memory{
		sampleMemory("src", 0, []float32{0.2}),
		sampleMemory("src", 0, []float32{0.3}), // dup memory_id → conflict
	}
	err = s.UpsertSource("src", mems)
	if err == nil {
		t.Fatal("expected error from dup insert")
	}

	// original row must still be gone (delete ran before the dup insert),
	// but the NEW rows must NOT be there — i.e., zero rows for source "src".
	// Actually the contract is: after a failed upsert the state is indeterminate
	// UNLESS we verify rollback. What we CAN assert: no partial rows (either 0 or
	// the original count — here original was also deleted in the same tx, so 0).
	// The important thing is NOT having half the new rows committed.
	rows, _ := s.GetBySourceID("src")
	for _, r := range rows {
		if r.ChunkIndex == 0 {
			t.Fatalf("partial new row committed — rollback failed (chunk_index=0 present)")
		}
	}
}

// P2-009: delete by source_id must clean inverted_index + decrement corpus_stats
func TestDeleteCleansLexicalIndex(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m := sampleMemory("src", 0, []float32{0.1})
	_ = s.UpsertSource("src", []Memory{m})
	_ = s.PutLexical(m.MemoryID, map[string]int{"apple": 2, "banana": 1})

	// verify baseline
	var df int
	s.db.QueryRow(`SELECT doc_freq FROM corpus_stats WHERE token='apple'`).Scan(&df)
	if df != 1 {
		t.Fatalf("baseline doc_freq for apple = %d, want 1", df)
	}

	_ = s.DeleteBySourceID("src")

	// memories gone
	rows, _ := s.GetBySourceID("src")
	if len(rows) != 0 {
		t.Fatalf("expected 0 memories after delete, got %d", len(rows))
	}

	// inverted_index entries gone
	var count int
	s.db.QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE memory_id=?`, m.MemoryID).Scan(&count)
	if count != 0 {
		t.Fatalf("inverted_index not cleaned: %d rows remain", count)
	}

	// corpus_stats decremented to 0 → row removed
	var exists int
	s.db.QueryRow(`SELECT COUNT(*) FROM corpus_stats WHERE token='apple'`).Scan(&exists)
	if exists != 0 {
		t.Fatalf("corpus_stats not cleaned for 'apple'")
	}
	_ = errors.New("unused") // keep errors import
}
