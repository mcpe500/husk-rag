package engine

import (
	"path/filepath"
	"testing"

	"github.com/mcpe500/husk-rag/internal/storage"
)

// newTestEngineAt opens/creates an engine backed by a file DB at a fixed path,
// so the same DB can be reopened in the same test.
func newTestEngineAt(t *testing.T, dbPath string) *Engine {
	t.Helper()
	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})
}

// TestWarmStartRestoresBM25 verifies that after a restart (new Engine over the
// same DB), the BM25 index is fully rebuilt so queries still return results.
func TestWarmStartRestoresBM25(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "warmstart.db")

	// First engine: ingest data.
	{
		e1 := newTestEngineAt(t, dbPath)
		_, err := e1.Ingest("doc1", "phosphorescent bioluminescence deep ocean creature", nil, "document")
		if err != nil {
			t.Fatalf("ingest: %v", err)
		}
	}

	// Second engine: warm-start from same DB.
	e2 := newTestEngineAt(t, dbPath)

	results, err := e2.Query(QueryInput{Text: "phosphorescent bioluminescence", TopK: 5})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("warm-start: no results after restart (BM25 index not rebuilt)")
	}
	found := false
	for _, r := range results {
		if r.SourceID == "doc1" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("warm-start: doc1 not in results after restart: %v", results)
	}
}

// TestWarmStartRestoresClusters verifies that cluster routing is restored
// from the persisted clusters table so subsequent ingests join existing clusters.
func TestWarmStartRestoresClusters(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "warmstart2.db")

	var preCID int64

	// First engine: ingest one doc and record its cluster id.
	{
		e1 := newTestEngineAt(t, dbPath)
		res, err := e1.Ingest("d1", "quantum entanglement particle physics experiment", nil, "document")
		if err != nil {
			t.Fatalf("ingest: %v", err)
		}
		if len(res.ClusterIDs) == 0 {
			t.Fatal("ingest returned no cluster ids")
		}
		preCID = res.ClusterIDs[0]
	}

	// Second engine: warm-start.
	e2 := newTestEngineAt(t, dbPath)

	// Cluster must be present in the manager.
	if e2.clusters.MemberCount(preCID) == 0 {
		t.Fatalf("warm-start: cluster %d has 0 members after restart", preCID)
	}
	if e2.clusters.Total() == 0 {
		t.Fatal("warm-start: cluster total is 0 after restart")
	}
}
