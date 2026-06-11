package engine

import (
	"testing"
)

// TestDeleteCleansLexicalIndex verifies that after engine.Delete(), queries
// for unique terms from the deleted source return no results.
func TestDeleteCleansLexicalIndex(t *testing.T) {
	e := newTestEngine(t)
	_, err := e.Ingest("src", "frumious bandersnatch jabberwock", nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	// Verify the term appears before deletion.
	pre := e.lexIndex.Search("bandersnatch", 5)
	if len(pre) == 0 {
		t.Fatal("precondition: term not indexed")
	}

	if err := e.Delete("src"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	// Term must be gone.
	post := e.lexIndex.Search("bandersnatch", 5)
	if len(post) > 0 {
		t.Fatalf("term still in lex index after delete: %v", post)
	}

	// Query must return zero results.
	results, err := e.Query(QueryInput{Text: "bandersnatch jabberwock", TopK: 5})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	for _, r := range results {
		if r.SourceID == "src" {
			t.Fatalf("deleted source still in results: %v", r)
		}
	}
}

// TestDeleteDecrementsClusters verifies that engine.Delete() reduces cluster
// member count and removes the cluster entry when it reaches zero.
func TestDeleteDecrementsClusters(t *testing.T) {
	e := newTestEngine(t)
	_, err := e.Ingest("only", "sole member of its cluster content here", nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	preTotal := e.clusters.Total()
	if preTotal == 0 {
		t.Fatal("precondition: no cluster members after ingest")
	}

	if err := e.Delete("only"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if e.clusters.Total() != 0 {
		t.Fatalf("cluster total after delete: got %d want 0", e.clusters.Total())
	}
}

// TestDeleteIdempotent verifies that deleting a non-existent source_id
// returns nil and does not panic.
func TestDeleteIdempotent(t *testing.T) {
	e := newTestEngine(t)
	if err := e.Delete("does-not-exist"); err != nil {
		t.Fatalf("delete non-existent: expected nil, got %v", err)
	}
}
