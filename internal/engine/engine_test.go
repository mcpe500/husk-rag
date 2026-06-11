package engine

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mcpe500/husk-rag/internal/storage"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "e.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	e := New(st, Config{
		EmbedDim:      256,
		Theta:         0.35,
		TopNClusters:  3,
		FlatThreshold: 2000,
		RRFK:          60,
		ChunkMaxSize:  512,
		ChunkOverlap:  64,
	})
	return e
}

func TestIngestReturnsChunks(t *testing.T) {
	e := newTestEngine(t)
	res, err := e.Ingest("doc1", "hello world this is a test document", nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if res.Chunks < 1 {
		t.Fatalf("expected >=1 chunk, got %d", res.Chunks)
	}
	if len(res.ClusterIDs) < 1 {
		t.Fatalf("expected cluster ids, got %v", res.ClusterIDs)
	}
}

func TestIngestPersists(t *testing.T) {
	e := newTestEngine(t)
	_, err := e.Ingest("doc1", "persisted content here", nil, "document")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := e.store.CountChunks()
	if n < 1 {
		t.Fatalf("nothing persisted")
	}
}

func TestQueryTextReturnsRelevant(t *testing.T) { // P9-001
	e := newTestEngine(t)
	e.Ingest("d1", "the cat sat on the mat", nil, "document")
	e.Ingest("d2", "quantum mechanics and wave functions", nil, "document")
	e.Ingest("d3", "baking sourdough bread at home", nil, "document")

	results, err := e.Query(QueryInput{Text: "quantum wave function physics", TopK: 1})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("no results")
	}
	if results[0].SourceID != "d2" {
		t.Fatalf("expected d2 top, got %s", results[0].SourceID)
	}
}

func TestQueryEmptyDB(t *testing.T) { // P8-012
	e := newTestEngine(t)
	results, err := e.Query(QueryInput{Text: "anything", TopK: 5})
	if err != nil {
		t.Fatalf("query on empty db should not error: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected empty, got %d", len(results))
	}
}

func TestQueryTopKRespected(t *testing.T) { // P8-011
	e := newTestEngine(t)
	for _, w := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
		e.Ingest(w, "content about "+w+" topic matter", nil, "document")
	}
	results, err := e.Query(QueryInput{Text: "content topic", TopK: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) > 2 {
		t.Fatalf("top_k=2 violated: got %d", len(results))
	}
}

func TestReingestReplaces(t *testing.T) { // P9-003
	e := newTestEngine(t)
	e.Ingest("d1", "original obscureword content", nil, "document")
	e.Ingest("d1", "completely different replacement text", nil, "document")

	results, _ := e.Query(QueryInput{Text: "obscureword", TopK: 5})
	for _, r := range results {
		if strings.Contains(r.Content, "obscureword") {
			t.Fatal("old content still retrievable after re-ingest")
		}
	}
}

func TestStatelessQueries(t *testing.T) { // P9-006
	e := newTestEngine(t)
	e.Ingest("d1", "stateless test content alpha", nil, "document")
	r1, _ := e.Query(QueryInput{Text: "stateless alpha", TopK: 5})
	r2, _ := e.Query(QueryInput{Text: "stateless alpha", TopK: 5})
	if len(r1) != len(r2) {
		t.Fatalf("non-deterministic query: %d vs %d", len(r1), len(r2))
	}
}

func TestCodeProseIsolation(t *testing.T) { // P9-002
	e := newTestEngine(t)
	e.Ingest("code1", "func handleLeak() { freeMemory() } // fix memory leak bug", nil, "code")
	e.Ingest("diary1", "today the roof had a bad water leak during the rain", nil, "document")

	results, err := e.Query(QueryInput{Text: "memory leak freeMemory", TopK: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 || results[0].SourceID != "code1" {
		t.Fatalf("expected code1 for code query, got %v", results)
	}
}

func TestQueryVectorMode(t *testing.T) { // P8-008
	e := newTestEngine(t)
	e.Ingest("d1", "vector mode search target content", nil, "document")
	vec := e.embedder.Embed("vector mode search target content")
	results, err := e.Query(QueryInput{Vector: vec, TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("vector-mode query returned nothing")
	}
}

func TestMetadataPreserved(t *testing.T) {
	e := newTestEngine(t)
	meta := map[string]json.RawMessage{"type": json.RawMessage(`"document"`), "lang": json.RawMessage(`"en"`)}
	e.Ingest("d1", "metadata bearing content here", meta, "document")
	results, _ := e.Query(QueryInput{Text: "metadata content", TopK: 1})
	if len(results) == 0 {
		t.Fatal("no results")
	}
	if len(results[0].Metadata) == 0 {
		t.Fatal("metadata lost through pipeline")
	}
}
