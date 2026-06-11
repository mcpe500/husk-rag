package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/storage"
)

func newEngineServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "api.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	eng := engine.New(st, engine.Config{EmbedDim: 256, Theta: 0.35, TopNClusters: 3, FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64})
	return NewRouter(eng)
}

func postJSON(srv http.Handler, path string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w
}

func TestIngestEndpoint201(t *testing.T) { // P8-001
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/ingest", map[string]any{
		"source_id": "d1", "content": "hello world ingest test", "metadata": map[string]string{"type": "document"},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var res map[string]any
	json.Unmarshal(w.Body.Bytes(), &res)
	if res["status"] != "ok" {
		t.Fatalf("status: %v", res)
	}
}

func TestIngestMissingSourceID422(t *testing.T) { // P8-004
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/ingest", map[string]any{"content": "x"})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestIngestEmptyContent422(t *testing.T) { // P8-006
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "d1", "content": "   "})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestQueryEndpoint200(t *testing.T) { // P8-007
	srv := newEngineServer(t)
	postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "d1", "content": "quantum physics waves", "metadata": map[string]string{"type": "document"}})
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "quantum waves", "top_k": 5})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var results []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &results); err != nil {
		t.Fatalf("bad json array: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected results")
	}
}

func TestQueryBothModes422(t *testing.T) { // P8-009
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "x", "query_vector": []float32{0.1}, "top_k": 5})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestQueryNeither422(t *testing.T) { // P8-010
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/query", map[string]any{"top_k": 5})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestQueryEmptyDBReturnsArray(t *testing.T) { // P8-012
	srv := newEngineServer(t)
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "anything", "top_k": 5})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if got := w.Body.String(); got != "[]\n" && got != "[]" {
		t.Fatalf("expected empty array, got %q", got)
	}
}

func TestQueryResponseShape(t *testing.T) { // P8-016
	srv := newEngineServer(t)
	postJSON(srv, "/api/v1/ingest", map[string]any{"source_id": "d1", "content": "shape verification content here", "metadata": map[string]string{"type": "document"}})
	w := postJSON(srv, "/api/v1/query", map[string]any{"text": "shape content", "top_k": 1})
	var results []map[string]any
	json.Unmarshal(w.Body.Bytes(), &results)
	if len(results) == 0 {
		t.Fatal("no results")
	}
	r := results[0]
	for _, field := range []string{"memory_id", "source_id", "content", "score", "cluster_id"} {
		if _, ok := r[field]; !ok {
			t.Errorf("missing field %q in response", field)
		}
	}
}
