package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/storage"
)

// P10-001: router wired to a real engine responds /health 200
func TestDaemonHealthEndpoint(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "daemon.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	eng := engine.New(st, engine.Config{EmbedDim: 256, Theta: 0.35, TopNClusters: 3, FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64})
	srv := NewRouter(eng)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status=ok, got %v", body)
	}
}

// P10-004: DB file is created at the given path when engine is opened
func TestDaemonDBFileAutoCreated(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "flat.db")
	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	st.Close()
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Fatalf("DB file not created at %s", dbPath)
	}
}

// P10-002 proxy: graceful shutdown is exercised by httptest.Server.Close.
// Real SIGTERM is process-level; we verify the HTTP server stops accepting.
func TestDaemonGracefulShutdownDrainsRequests(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "shutdown.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	eng := engine.New(st, engine.Config{EmbedDim: 256, Theta: 0.35, TopNClusters: 3, FlatThreshold: 2000, RRFK: 60})
	ts := httptest.NewServer(NewRouter(eng))

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	ts.Close()
	st.Close()

	_, err = http.Get(ts.URL + "/health")
	if err == nil {
		t.Fatal("expected connection refused after shutdown")
	}
}
