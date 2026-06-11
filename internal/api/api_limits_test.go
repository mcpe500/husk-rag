package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTopKExceedsMax verifies that top_k > MaxTopK returns 422.
func TestTopKExceedsMax(t *testing.T) {
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "hello", "top_k": 1001})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for top_k=1001, got %d: %s", w.Code, w.Body.String())
	}
}

// TestContentExceedsMax verifies that content > MaxContentBytes returns 422.
func TestContentExceedsMax(t *testing.T) {
	srv := newEngineServer(t)
	// 11 MB content — exceeds the 10 MB MaxContentBytes limit
	huge := strings.Repeat("a", 11*1024*1024)
	w := postJSON(srv, "/api/v1/ingest", map[string]any{
		"source_id": "big",
		"content":   huge,
	})
	// Either 413 (MaxBytesReader) or 422 (schema validation) is acceptable.
	if w.Code != http.StatusRequestEntityTooLarge && w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 413 or 422 for oversized content, got %d: %s", w.Code, w.Body.String())
	}
}

// TestDeleteSourceEndpoint verifies DELETE /api/v1/source/{id} returns 200.
func TestDeleteSourceEndpoint(t *testing.T) {
	srv := newEngineServer(t)
	// ingest first
	w := postJSON(srv, "/api/v1/ingest", map[string]any{
		"source_id": "del-me", "content": "some content to delete",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("ingest: expected 201, got %d", w.Code)
	}
	// delete
	req := newRequest(http.MethodDelete, "/api/v1/source/del-me", srv)
	if req.Code != http.StatusOK && req.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 200/204, got %d: %s", req.Code, req.Body.String())
	}
}

// TestDeleteNonExistentSource verifies DELETE on unknown source_id is idempotent.
func TestDeleteNonExistentSource(t *testing.T) {
	srv := newEngineServer(t)
	req := newRequest(http.MethodDelete, "/api/v1/source/does-not-exist", srv)
	if req.Code != http.StatusOK && req.Code != http.StatusNoContent {
		t.Fatalf("expected 200/204 for delete of non-existent source, got %d", req.Code)
	}
}

func newRequest(method, path string, srv http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w
}
