package schema

import (
	"encoding/json"
	"testing"
)

// ---- IngestRequest validation (P1-001..007) ----

func TestIngestValidPayload(t *testing.T) { // P1-001
	body := `{"source_id":"doc1","content":"hello world","metadata":{"type":"document"}}`
	var r IngestRequest
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if r.SourceID != "doc1" || r.Content != "hello world" {
		t.Fatalf("fields wrong: %+v", r)
	}
}

func TestIngestMissingSourceID(t *testing.T) { // P1-002
	var r IngestRequest
	_ = json.Unmarshal([]byte(`{"content":"x"}`), &r)
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for missing source_id")
	}
}

func TestIngestMissingContent(t *testing.T) { // P1-003
	var r IngestRequest
	_ = json.Unmarshal([]byte(`{"source_id":"x"}`), &r)
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for missing content")
	}
}

func TestIngestWhitespaceContent(t *testing.T) { // P1-004
	var r IngestRequest
	_ = json.Unmarshal([]byte(`{"source_id":"x","content":"   \n\t "}`), &r)
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for whitespace-only content")
	}
}

func TestIngestMetadataOptional(t *testing.T) { // P1-005
	var r IngestRequest
	_ = json.Unmarshal([]byte(`{"source_id":"x","content":"y"}`), &r)
	if err := r.Validate(); err != nil {
		t.Fatalf("metadata should be optional: %v", err)
	}
	if r.Metadata != nil {
		t.Fatalf("expected nil metadata, got %v", r.Metadata)
	}
}

func TestIngestSourceIDTooLong(t *testing.T) { // P1-006
	long := make([]byte, MaxSourceIDLen+1)
	for i := range long {
		long[i] = 'a'
	}
	r := IngestRequest{SourceID: string(long), Content: "y"}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for over-long source_id")
	}
}

func TestIngestMetadataNotObject(t *testing.T) { // P1-007
	var r IngestRequest
	// metadata as array should fail to unmarshal into map → caught at decode or validate
	err := json.Unmarshal([]byte(`{"source_id":"x","content":"y","metadata":[1,2]}`), &r)
	if err == nil {
		t.Fatal("expected unmarshal error for non-object metadata")
	}
}

// ---- QueryRequest validation (P1-008..015) ----

func TestQueryTextOnly(t *testing.T) { // P1-008
	r := QueryRequest{Text: "find me", TopK: 5}
	if err := r.Validate(); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
}

func TestQueryVectorOnly(t *testing.T) { // P1-009
	r := QueryRequest{QueryVector: []float32{0.1, 0.2}, TopK: 5}
	if err := r.Validate(); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
}

func TestQueryBothModes(t *testing.T) { // P1-010
	r := QueryRequest{Text: "x", QueryVector: []float32{0.1}, TopK: 5}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error: both text and query_vector")
	}
}

func TestQueryNeitherMode(t *testing.T) { // P1-011
	r := QueryRequest{TopK: 5}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error: neither text nor query_vector")
	}
}

func TestQueryTopKDefault(t *testing.T) { // P1-012
	var r QueryRequest
	_ = json.Unmarshal([]byte(`{"text":"x"}`), &r)
	r.ApplyDefaults()
	if r.TopK != DefaultTopK {
		t.Fatalf("expected default top_k=%d, got %d", DefaultTopK, r.TopK)
	}
}

func TestQueryTopKInvalid(t *testing.T) { // P1-013
	for _, k := range []int{0, -1} {
		r := QueryRequest{Text: "x", TopK: k}
		r.applied = true // skip defaults so 0 is treated as explicit
		if err := r.Validate(); err == nil {
			t.Fatalf("expected error for top_k=%d", k)
		}
	}
}

func TestQueryVectorWrongDim(t *testing.T) { // P1-014
	r := QueryRequest{QueryVector: []float32{0.1, 0.2}, TopK: 5}
	if err := r.ValidateDim(256); err == nil {
		t.Fatal("expected dim mismatch error")
	}
}

func TestQueryDataTypeParses(t *testing.T) { // P1-015
	var r QueryRequest
	_ = json.Unmarshal([]byte(`{"text":"x","data_type":"code"}`), &r)
	if r.DataType != "code" {
		t.Fatalf("expected data_type=code, got %q", r.DataType)
	}
}
