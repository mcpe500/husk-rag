package schema

import (
	"strings"
	"testing"
)

// TestIngestInvalidUTF8 verifies that content with invalid UTF-8 bytes is rejected.
func TestIngestInvalidUTF8(t *testing.T) {
	r := &IngestRequest{
		SourceID: "src",
		Content:  "valid prefix\xc3\x28invalid suffix", // \xc3\x28 = invalid 2-byte sequence
	}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for invalid UTF-8 content, got nil")
	}
}

// TestIngestValidUTF8Multibyte verifies that valid multi-byte UTF-8 (e.g. CJK)
// is accepted.
func TestIngestValidUTF8Multibyte(t *testing.T) {
	r := &IngestRequest{
		SourceID: "src",
		Content:  "\xe4\xb8\xad\xe6\x96\x87 Chinese text content", // 中文
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("valid multi-byte UTF-8 rejected: %v", err)
	}
}

// TestIngestContentExactlyMaxBytes verifies that content at exactly MaxContentBytes
// is accepted, while one byte over is rejected.
func TestIngestContentMaxBoundary(t *testing.T) {
	exact := strings.Repeat("a", MaxContentBytes)
	r := &IngestRequest{SourceID: "s", Content: exact}
	if err := r.Validate(); err != nil {
		t.Fatalf("content at exact max boundary rejected: %v", err)
	}

	over := exact + "a"
	r2 := &IngestRequest{SourceID: "s", Content: over}
	if err := r2.Validate(); err == nil {
		t.Fatal("expected error for content one byte over MaxContentBytes, got nil")
	}
}

// TestIngestSourceIDExactlyMaxLen verifies boundary at MaxSourceIDLen.
func TestIngestSourceIDMaxBoundary(t *testing.T) {
	exact := strings.Repeat("x", MaxSourceIDLen)
	r := &IngestRequest{SourceID: exact, Content: "hello world"}
	if err := r.Validate(); err != nil {
		t.Fatalf("source_id at exact max length rejected: %v", err)
	}

	over := exact + "x"
	r2 := &IngestRequest{SourceID: over, Content: "hello world"}
	if err := r2.Validate(); err == nil {
		t.Fatal("expected error for source_id one char over MaxSourceIDLen, got nil")
	}
}
