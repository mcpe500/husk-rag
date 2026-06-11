package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	MaxSourceIDLen  = 256
	MaxContentBytes = 10 * 1024 * 1024 // 10 MB
	MaxTopK         = 1000
	DefaultTopK     = 5
)

// IngestRequest is the payload for POST /api/v1/ingest.
type IngestRequest struct {
	SourceID string                     `json:"source_id"`
	Content  string                     `json:"content"`
	Metadata map[string]json.RawMessage `json:"metadata,omitempty"`
}

func (r *IngestRequest) Validate() error {
	if strings.TrimSpace(r.SourceID) == "" {
		return errors.New("source_id is required")
	}
	if len(r.SourceID) > MaxSourceIDLen {
		return errors.New("source_id exceeds max length")
	}
	if strings.TrimSpace(r.Content) == "" {
		return errors.New("content is required and must not be blank")
	}
	if len(r.Content) > MaxContentBytes {
		return errors.New("content exceeds maximum allowed size (10 MB)")
	}
	if !utf8.ValidString(r.Content) {
		return errors.New("content must be valid UTF-8")
	}
	return nil
}

// IngestResponse is returned on successful ingest.
type IngestResponse struct {
	Status    string  `json:"status"`
	SourceID  string  `json:"source_id"`
	Chunks    int     `json:"chunks"`
	ClusterIDs []int64 `json:"cluster_ids"`
}

// QueryRequest is the payload for POST /api/v1/query.
type QueryRequest struct {
	Text        string    `json:"text,omitempty"`
	QueryVector []float32 `json:"query_vector,omitempty"`
	TopK        int       `json:"top_k,omitempty"`
	DataType    string    `json:"data_type,omitempty"`
	applied     bool      // set by ApplyDefaults
	topKSet     bool      // true if top_k was explicitly present in JSON
}

// UnmarshalJSON records whether top_k was explicitly present so that an
// explicit top_k:0 can be rejected, while an absent top_k gets the default.
func (r *QueryRequest) UnmarshalJSON(data []byte) error {
	type alias QueryRequest
	aux := &struct {
		TopK *int `json:"top_k"`
		*alias
	}{alias: (*alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if aux.TopK != nil {
		r.TopK = *aux.TopK
		r.topKSet = true
	}
	return nil
}

func (r *QueryRequest) ApplyDefaults() {
	if !r.topKSet && r.TopK == 0 {
		r.TopK = DefaultTopK
	}
	r.applied = true
}

func (r *QueryRequest) Validate() error {
	hasText := strings.TrimSpace(r.Text) != ""
	hasVec := len(r.QueryVector) > 0
	switch {
	case hasText && hasVec:
		return errors.New("provide either text or query_vector, not both")
	case !hasText && !hasVec:
		return errors.New("one of text or query_vector is required")
	}
	if r.TopK <= 0 {
		return errors.New("top_k must be a positive integer")
	}
	if r.TopK > MaxTopK {
		return errors.New("top_k exceeds maximum allowed value (1000)")
	}
	return nil
}

// ValidateDim checks query_vector length against expected embedding dimension.
func (r *QueryRequest) ValidateDim(dim int) error {
	if len(r.QueryVector) > 0 && len(r.QueryVector) != dim {
		return errors.New("query_vector dimension mismatch")
	}
	return nil
}

// QueryResult is one item in the query response.
type QueryResult struct {
	MemoryID  string             `json:"memory_id"`
	SourceID  string             `json:"source_id"`
	Content   string             `json:"content"`
	Metadata  map[string]json.RawMessage `json:"metadata,omitempty"`
	Score     float64            `json:"score"`
	ClusterID int64              `json:"cluster_id"`
}

// ErrorResponse is the standard error envelope.
type ErrorResponse struct {
	Error string `json:"error"`
}
