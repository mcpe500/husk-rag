package engine

import (
	"testing"
)

// TestIngestRollbackOnDBFailure verifies that when UpsertSource fails, the
// in-memory lexical index and cluster state are fully restored to their
// pre-ingest state (C1 consistency requirement).
func TestIngestRollbackOnDBFailure(t *testing.T) {
	e := newTestEngine(t)

	// Seed initial state.
	_, err := e.Ingest("src1", "hello world test document content", nil, "document")
	if err != nil {
		t.Fatalf("initial ingest: %v", err)
	}

	// Capture pre-failure BM25 state: 'hello' must be indexed.
	pre := e.lexIndex.Search("hello", 5)
	if len(pre) == 0 {
		t.Fatal("precondition: 'hello' not in lexical index after initial ingest")
	}

	// Close the store to simulate a DB failure on the next write.
	e.store.Close()

	// Re-ingest should fail because DB is closed.
	_, err = e.Ingest("src1", "completely different new content here", nil, "document")
	if err == nil {
		t.Fatal("expected error on ingest with closed DB, got nil")
	}

	// After rollback, 'hello' must still be in the lexical index.
	post := e.lexIndex.Search("hello", 5)
	if len(post) == 0 {
		t.Fatal("rollback failed: 'hello' disappeared from lexical index after failed re-ingest")
	}

	// 'different' must NOT be in the index (new content was not committed).
	newTerm := e.lexIndex.Search("different", 5)
	if len(newTerm) > 0 {
		t.Fatal("rollback failed: new content leaked into lexical index despite DB failure")
	}
}

// TestIngestRollbackClusterCountPreserved verifies cluster member counts are
// restored after a failed re-ingest.
func TestIngestRollbackClusterCountPreserved(t *testing.T) {
	e := newTestEngine(t)

	_, err := e.Ingest("src1", "cluster member count test document", nil, "document")
	if err != nil {
		t.Fatalf("initial ingest: %v", err)
	}

	// Record cluster total before failure.
	preTotal := e.clusters.Total()
	if preTotal == 0 {
		t.Fatal("precondition: no cluster members after initial ingest")
	}

	// Break DB.
	e.store.Close()

	// Failed re-ingest.
	_, _ = e.Ingest("src1", "new content that should not persist", nil, "document")

	// Cluster total must equal pre-failure total.
	postTotal := e.clusters.Total()
	if postTotal != preTotal {
		t.Fatalf("cluster total diverged after rollback: pre=%d post=%d", preTotal, postTotal)
	}
}
