package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// P8-002: duplicate ingest → upsert (no dup rows, 201 both times)
func TestIngestDuplicateUpserts(t *testing.T) {
	srv := newEngineServer(t)
	body := map[string]any{"source_id": "dup1", "content": "original content here", "metadata": map[string]string{"type": "document"}}
	w1 := postJSON(srv, "/api/v1/ingest", body)
	if w1.Code != http.StatusCreated {
		t.Fatalf("first ingest: %d", w1.Code)
	}
	body["content"] = "replacement content here"
	w2 := postJSON(srv, "/api/v1/ingest", body)
	if w2.Code != http.StatusCreated {
		t.Fatalf("second ingest: %d %s", w2.Code, w2.Body.String())
	}
	// both return chunks=1; second must not have doubled chunks
	var r2 map[string]any
	json.Unmarshal(w2.Body.Bytes(), &r2)
	chunks := r2["chunks"].(float64)
	if chunks != 1 {
		t.Fatalf("expected 1 chunk after upsert, got %v", chunks)
	}
}

// P8-005: missing content → 422
func TestIngestMissingContent422(t *testing.T) {
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "d1"})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

// P8-014: invalid top_k → 422
func TestQueryInvalidTopK422(t *testing.T) {
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "hello", "top_k": 0})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for top_k=0, got %d %s", w.Code, w.Body.String())
	}
	w2 := postJSON(srv, "/api/v1/query", map[string]any{"text": "hello", "top_k": -1})
	if w2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for top_k=-1, got %d", w2.Code)
	}
}

// P8-013: top_k > stored → returns all available (no error, no padding)
func TestQueryTopKGreaterThanStored(t *testing.T) {
	srv := newEngineServer(t)
	postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "only1", "content": "single stored document", "metadata": map[string]string{"type": "document"}})
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "single document", "top_k": 100})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var results []map[string]any
	json.Unmarshal(w.Body.Bytes(), &results)
	if len(results) > 1 {
		t.Fatalf("expected <=1 result (only 1 stored), got %d", len(results))
	}
}

// P8-015: data_type filter restricts results to matching type only
func TestQueryDataTypeFilter(t *testing.T) {
	srv := newEngineServer(t)
	postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "c1", "content": "func getUser() returns the user object from database", "metadata": map[string]string{"type": "code"}})
	postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "d1", "content": "the user went to the market to buy some fruit today", "metadata": map[string]string{"type": "document"}})

	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "user", "top_k": 5, "data_type": "code"})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var results []map[string]any
	json.Unmarshal(w.Body.Bytes(), &results)
	for _, r := range results {
		if r["source_id"].(string) != "c1" {
			t.Fatalf("data_type=code filter returned non-code result: source_id=%v", r["source_id"])
		}
	}
}
