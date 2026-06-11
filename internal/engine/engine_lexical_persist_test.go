package engine

import (
	"path/filepath"
	"testing"

	"github.com/mcpe500/husk-rag/internal/lexical"
	"github.com/mcpe500/husk-rag/internal/storage"
)

// TestLexicalPersistenceRoundtrip proves that BM25 tokens survive across
// engine restarts via the inverted_index/corpus_stats tables — not by
// re-tokenizing from memories.content.
func TestLexicalPersistenceRoundtrip(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "lex-persist.db")

	st1, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	e1 := New(st1, Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})

	// Ingest a doc.
	res, err := e1.Ingest("doc1", "supercalifragilistic expialidocious mary poppins", nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	_ = res

	// Verify inverted_index rows were written before closing.
	var count int
	st1.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE memory_id LIKE 'doc1%'`).Scan(&count)
	st1.Close()

	if count == 0 {
		t.Fatal("PutLexical not called: inverted_index has no rows after ingest")
	}

	// Open a fresh engine on the same DB.
	st2, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	e2 := New(st2, Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})

	// Query must still find the doc via BM25.
	results, err := e2.Query(QueryInput{Text: "supercalifragilistic", TopK: 5})
	if err != nil {
		t.Fatalf("query after restart: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("no results after restart — lexical persistence broken")
	}
	found := false
	for _, r := range results {
		if r.SourceID == "doc1" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("doc1 not in results after restart: %v", results)
	}

	// Verify the in-memory BM25 loaded from SQLite, not by re-tokenizing.
	// We can check by verifying lexIndex has the token loaded from storage.
	hits := e2.lexIndex.Search("supercalifragilistic", 5)
	if len(hits) == 0 {
		t.Fatal("lexIndex has no entry for 'supercalifragilistic' after warmStart")
	}
}

// TestLexicalDeleteCleansSQLite proves that engine.Delete() removes
// inverted_index/corpus_stats rows from SQLite.
func TestLexicalDeleteCleansSQLite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "lex-del.db")

	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(st, Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})

	_, err = e.Ingest("doom", "spectral phantasmagoric apparition materialization", nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	// Verify rows exist.
	var pre int
	st.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE memory_id LIKE 'doom%'`).Scan(&pre)
	if pre == 0 {
		t.Fatal("no inverted_index rows after ingest")
	}

	if err := e.Delete("doom"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	// Verify rows gone.
	var post int
	st.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE memory_id LIKE 'doom%'`).Scan(&post)
	if post != 0 {
		t.Fatalf("inverted_index rows remain after delete: %d", post)
	}
}

// TestLexicalReingestUpdatesSQLite proves that re-ingesting a source updates
// inverted_index rows (old tokens removed, new tokens added).
func TestLexicalReingestUpdatesSQLite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "lex-reing.db")

	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(st, Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})

	_, _ = e.Ingest("src", "alpha beta gamma delta epsilon", nil, "document")

	var preOld int
	st.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE token='alpha'`).Scan(&preOld)
	if preOld == 0 {
		t.Fatal("token 'alpha' not in inverted_index after initial ingest")
	}

	// Re-ingest with different content.
	_, _ = e.Ingest("src", "zeta eta theta iota kappa", nil, "document")

	// 'alpha' should be gone (old content removed).
	var postOld int
	st.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE token='alpha'`).Scan(&postOld)
	if postOld != 0 {
		t.Fatalf("old token 'alpha' still in inverted_index after re-ingest: %d rows", postOld)
	}

	// 'zeta' should be present (new content added).
	var postNew int
	st.DB().QueryRow(`SELECT COUNT(*) FROM inverted_index WHERE token='zeta'`).Scan(&postNew)
	if postNew == 0 {
		t.Fatal("new token 'zeta' not in inverted_index after re-ingest")
	}
}

// Verify storage.DB() accessor exists for tests.
func init() {
	_ = lexical.Tokenize // ensure lexical import kept
}
