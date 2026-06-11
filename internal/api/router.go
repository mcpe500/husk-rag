package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/schema"
)

// Backend is the engine capability the API needs. An interface so handlers can
// be tested with nil (health/404/decode paths) or a real engine.
type Backend interface {
	Ingest(sourceID, content string, metadata map[string]json.RawMessage, dataType string) (engine.IngestResult, error)
	Query(in engine.QueryInput) ([]engine.QueryHit, error)
	Delete(sourceID string) error
	EmbedDim() int
}

// Server holds handler dependencies.
type Server struct {
	backend Backend
}

// NewRouter builds the HTTP mux. backend may be nil for routes that don't need it.
func NewRouter(backend Backend) http.Handler {
	s := &Server{backend: backend}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /api/v1/ingest", s.handleIngest)
	mux.HandleFunc("POST /api/v1/query", s.handleQuery)
	mux.HandleFunc("DELETE /api/v1/source/{id}", s.handleDeleteSource)
	return loggingMiddleware(mux)
}

// loggingMiddleware logs method, path, status, and latency for each request.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rw.code, time.Since(start))
	})
}

// responseWriter captures the status code for logging.
type responseWriter struct {
	http.ResponseWriter
	code int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.code = code
	rw.ResponseWriter.WriteHeader(code)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	sourceID := r.PathValue("id")
	if sourceID == "" {
		writeError(w, http.StatusBadRequest, "source id is required")
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend not configured")
		return
	}
	if err := s.backend.Delete(sourceID); err != nil {
		log.Printf("husk-rag: delete %q error: %v", sourceID, err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var req schema.IngestRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend not configured")
		return
	}
	dataType := dataTypeFromMeta(req.Metadata)
	res, err := s.backend.Ingest(req.SourceID, req.Content, req.Metadata, dataType)
	if err != nil {
		log.Printf("husk-rag: ingest %q error: %v", req.SourceID, err)
		writeError(w, http.StatusInternalServerError, "ingest failed")
		return
	}
	writeJSON(w, http.StatusCreated, schema.IngestResponse{
		Status: "ok", SourceID: req.SourceID, Chunks: res.Chunks, ClusterIDs: res.ClusterIDs,
	})
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var req schema.QueryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	req.ApplyDefaults()
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend not configured")
		return
	}
	// validate precomputed vector dimension before hitting the engine
	if len(req.QueryVector) > 0 {
		if err := req.ValidateDim(s.backend.EmbedDim()); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	hits, err := s.backend.Query(engine.QueryInput{
		Text: req.Text, Vector: req.QueryVector, TopK: req.TopK, DataType: req.DataType,
	})
	if err != nil {
		var dimErr *engine.DimMismatchError
		if errors.As(err, &dimErr) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		log.Printf("husk-rag: query error: %v", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	out := make([]schema.QueryResult, 0, len(hits))
	for _, h := range hits {
		out = append(out, schema.QueryResult{
			MemoryID: h.MemoryID, SourceID: h.SourceID, Content: h.Content,
			Metadata: rawToMap(h.Metadata), Score: h.Score, ClusterID: h.ClusterID,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// --- helpers ---

func dataTypeFromMeta(meta map[string]json.RawMessage) string {
	if meta == nil {
		return ""
	}
	if raw, ok := meta["type"]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	return ""
}

func rawToMap(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// maxBodyBytes limits request body to 10 MB to prevent OOM from oversized payloads.
const maxBodyBytes = 10 * 1024 * 1024

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "content-type must be application/json")
		return errDecode
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if err.Error() == "http: request body too large" {
			writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 10 MB limit")
			return errDecode
		}
		writeError(w, http.StatusBadRequest, "malformed JSON: "+err.Error())
		return errDecode
	}
	return nil
}

var errDecode = &decodeErr{"decode failed"}

type decodeErr struct{ msg string }

func (e *decodeErr) Error() string { return e.msg }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, schema.ErrorResponse{Error: msg})
}
