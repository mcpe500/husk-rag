// Package cli implements the one-shot, stdin/stdout scripting mode required by
// spec §8 ("husk-rag ingest ...", "husk-rag query ..."). It complements the
// long-running HTTP daemon: the daemon serves concurrent callers, while this
// mode runs a single operation, prints strict JSON to stdout, and exits.
package cli

import (
	"encoding/json"
	"fmt"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/schema"
)

// IsSubcommand reports whether arg names a one-shot CLI subcommand. main() uses
// this to decide between daemon mode and one-shot mode.
func IsSubcommand(arg string) bool {
	switch arg {
	case "ingest", "query":
		return true
	default:
		return false
	}
}

// Run executes a single one-shot subcommand. args is the argument slice with the
// subcommand as args[0] (e.g. ["ingest", "--source-id", "x", ...]). Data is
// written to stdout as strict JSON; errors go to stderr. Returns a process exit
// code (0 = success).
func Run(args []string, eng *engine.Engine, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: husk-rag <ingest|query> [flags]")
		return 2
	}
	switch args[0] {
	case "ingest":
		return runIngest(args[1:], eng, stdout, stderr)
	case "query":
		return runQuery(args[1:], eng, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q (want: ingest|query)\n", args[0])
		return 2
	}
}

func runIngest(args []string, eng *engine.Engine, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sourceID := fs.String("source-id", "", "caller-supplied grouping key (required)")
	content := fs.String("content", "", "raw markdown or code to ingest (required)")
	dataType := fs.String("data-type", "", "optional data_type: code|chat|document")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*sourceID) == "" {
		fmt.Fprintln(stderr, "ingest: --source-id is required")
		return 2
	}
	if *content == "" {
		fmt.Fprintln(stderr, "ingest: --content is required")
		return 2
	}

	var meta map[string]json.RawMessage
	if *dataType != "" {
		meta = map[string]json.RawMessage{"type": json.RawMessage(strconv.Quote(*dataType))}
	}

	res, err := eng.Ingest(*sourceID, *content, meta, *dataType)
	if err != nil {
		fmt.Fprintf(stderr, "ingest: %v\n", err)
		return 1
	}
	resp := schema.IngestResponse{
		Status: "ok", SourceID: *sourceID, Chunks: res.Chunks, ClusterIDs: res.ClusterIDs,
	}
	return writeJSON(stdout, stderr, resp)
}

func runQuery(args []string, eng *engine.Engine, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("query", flag.ContinueOnError)
	fs.SetOutput(stderr)
	text := fs.String("text", "", "raw query text (mutually exclusive with --query-vector)")
	vecStr := fs.String("query-vector", "", "comma-separated float32 vector (mutually exclusive with --text)")
	topK := fs.Int("top-k", schema.DefaultTopK, "number of results to return")
	dataType := fs.String("data-type", "", "optional data_type pre-filter: code|chat|document")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	hasText := strings.TrimSpace(*text) != ""
	hasVec := strings.TrimSpace(*vecStr) != ""
	switch {
	case hasText && hasVec:
		fmt.Fprintln(stderr, "query: provide either --text or --query-vector, not both")
		return 2
	case !hasText && !hasVec:
		fmt.Fprintln(stderr, "query: one of --text or --query-vector is required")
		return 2
	}
	if *topK <= 0 {
		fmt.Fprintln(stderr, "query: --top-k must be a positive integer")
		return 2
	}
	if *topK > schema.MaxTopK {
		fmt.Fprintf(stderr, "query: --top-k exceeds maximum (%d)\n", schema.MaxTopK)
		return 2
	}

	var vec []float32
	if hasVec {
		parsed, err := parseVector(*vecStr)
		if err != nil {
			fmt.Fprintf(stderr, "query: invalid --query-vector: %v\n", err)
			return 2
		}
		if len(parsed) != eng.EmbedDim() {
			fmt.Fprintf(stderr, "query: --query-vector dimension %d != expected %d\n", len(parsed), eng.EmbedDim())
			return 2
		}
		vec = parsed
	}

	hits, err := eng.Query(engine.QueryInput{
		Text: *text, Vector: vec, TopK: *topK, DataType: *dataType,
	})
	if err != nil {
		fmt.Fprintf(stderr, "query: %v\n", err)
		return 1
	}

	out := make([]schema.QueryResult, 0, len(hits))
	for _, h := range hits {
		out = append(out, schema.QueryResult{
			MemoryID: h.MemoryID, SourceID: h.SourceID, Content: h.Content,
			Metadata: rawToMap(h.Metadata), Score: h.Score, ClusterID: h.ClusterID,
		})
	}
	return writeJSON(stdout, stderr, out)
}

func parseVector(s string) ([]float32, error) {
	fields := strings.Split(s, ",")
	out := make([]float32, 0, len(fields))
	for i, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			return nil, fmt.Errorf("empty element at position %d", i)
		}
		v, err := strconv.ParseFloat(f, 32)
		if err != nil {
			return nil, fmt.Errorf("element %d (%q): %w", i, f, err)
		}
		out = append(out, float32(v))
	}
	return out, nil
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

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "encode output: %v\n", err)
		return 1
	}
	return 0
}
