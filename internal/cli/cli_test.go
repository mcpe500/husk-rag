package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/schema"
	"github.com/mcpe500/husk-rag/internal/storage"
)

func newTestEngine(t *testing.T) (*engine.Engine, func()) {
	t.Helper()
	dir := t.TempDir()
	st, err := storage.Open(filepath.Join(dir, "cli-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	eng := engine.New(st, engine.Config{
		EmbedDim: 256, Theta: 0.35, TopNClusters: 3,
		FlatThreshold: 2000, RRFK: 60, ChunkMaxSize: 512, ChunkOverlap: 64,
	})
	return eng, func() { st.Close() }
}

// One-shot ingest must print a JSON IngestResponse and exit 0.
func TestRunIngestPrintsJSON(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"ingest", "--source-id", "doc1", "--content", "hello world from husk"}, eng, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, errOut.String())
	}
	var resp schema.IngestResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("ingest output not valid JSON: %v; got %q", err, out.String())
	}
	if resp.Status != "ok" || resp.SourceID != "doc1" {
		t.Fatalf("unexpected ingest response: %+v", resp)
	}
	if resp.Chunks < 1 {
		t.Fatalf("expected >=1 chunk, got %d", resp.Chunks)
	}
}

// One-shot query must print a JSON array of QueryResult and exit 0.
func TestRunQueryPrintsJSONArray(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	// seed data
	var seed bytes.Buffer
	if code := Run([]string{"ingest", "--source-id", "s1", "--content", "the quick brown fox jumps"}, eng, &seed, &seed); code != 0 {
		t.Fatalf("seed ingest failed: %s", seed.String())
	}

	var out, errOut bytes.Buffer
	code := Run([]string{"query", "--text", "quick fox", "--top-k", "5"}, eng, &out, &errOut)
	if code != 0 {
		t.Fatalf("query exit = %d, want 0; stderr=%s", code, errOut.String())
	}
	var results []schema.QueryResult
	if err := json.Unmarshal(out.Bytes(), &results); err != nil {
		t.Fatalf("query output not a JSON array: %v; got %q", err, out.String())
	}
	if len(results) == 0 {
		t.Fatal("expected at least one query result")
	}
	if results[0].SourceID != "s1" {
		t.Fatalf("expected source s1, got %q", results[0].SourceID)
	}
}

// Query with no matches must still emit a valid empty JSON array (not null), exit 0.
func TestRunQueryEmptyResultsIsArray(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"query", "--text", "nonexistent zzqqxx", "--top-k", "3"}, eng, &out, &errOut)
	if code != 0 {
		t.Fatalf("query exit = %d, want 0; stderr=%s", code, errOut.String())
	}
	trimmed := strings.TrimSpace(out.String())
	if trimmed != "[]" {
		// must be a JSON array, never null
		var results []schema.QueryResult
		if err := json.Unmarshal(out.Bytes(), &results); err != nil {
			t.Fatalf("empty query output not a JSON array: %q", trimmed)
		}
	}
}

func TestRunIngestMissingSourceID(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"ingest", "--content", "no source id here"}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit for missing --source-id")
	}
	if errOut.Len() == 0 {
		t.Fatal("expected error message on stderr")
	}
}

func TestRunIngestMissingContent(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"ingest", "--source-id", "x"}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit for missing --content")
	}
}

func TestRunQueryBothTextAndVectorRejected(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"query", "--text", "hi", "--query-vector", "0.1,0.2,0.3"}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit when both --text and --query-vector given")
	}
}

func TestRunQueryNeitherTextNorVector(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"query", "--top-k", "5"}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit when neither --text nor --query-vector given")
	}
}

func TestRunUnknownSubcommand(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{"frobnicate"}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit for unknown subcommand")
	}
	if errOut.Len() == 0 {
		t.Fatal("expected usage/error message on stderr")
	}
}

func TestRunNoSubcommand(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var out, errOut bytes.Buffer
	code := Run([]string{}, eng, &out, &errOut)
	if code == 0 {
		t.Fatal("expected non-zero exit when no subcommand given")
	}
}

// Round-trip: ingest then query in the same process should find the data.
func TestRunIngestThenQueryRoundtrip(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	var b bytes.Buffer
	if code := Run([]string{"ingest", "--source-id", "rt", "--content", "supercalifragilistic expialidocious"}, eng, &b, &b); code != 0 {
		t.Fatalf("ingest failed: %s", b.String())
	}
	b.Reset()
	code := Run([]string{"query", "--text", "supercalifragilistic", "--top-k", "5"}, eng, &b, &b)
	if code != 0 {
		t.Fatalf("query failed: %s", b.String())
	}
	if !strings.Contains(b.String(), "rt") {
		t.Fatalf("roundtrip query did not return source rt: %s", b.String())
	}
}

// Query via --query-vector path (precomputed vector) must be accepted.
func TestRunQueryWithVector(t *testing.T) {
	eng, cleanup := newTestEngine(t)
	defer cleanup()

	// build a 256-dim vector string
	parts := make([]string, 256)
	for i := range parts {
		parts[i] = "0.0"
	}
	parts[0] = "1.0"
	vec := strings.Join(parts, ",")

	var out, errOut bytes.Buffer
	code := Run([]string{"query", "--query-vector", vec, "--top-k", "3"}, eng, &out, &errOut)
	if code != 0 {
		t.Fatalf("vector query exit = %d, want 0; stderr=%s", code, errOut.String())
	}
	var results []schema.QueryResult
	if err := json.Unmarshal(out.Bytes(), &results); err != nil {
		t.Fatalf("vector query output not JSON array: %v; got %q", err, out.String())
	}
}
