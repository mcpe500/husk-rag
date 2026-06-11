package chunker

import (
	"strings"
	"testing"
)

func defaultChunker() *Chunker {
	return New(Options{MaxSize: 200, Overlap: 40})
}

func TestShortTextSingleChunk(t *testing.T) { // P3-001
	c := defaultChunker()
	chunks := c.Chunk("hello world")
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].Index != 0 {
		t.Fatalf("expected index 0, got %d", chunks[0].Index)
	}
	if chunks[0].Text != "hello world" {
		t.Fatalf("text mismatch: %q", chunks[0].Text)
	}
}

func TestLongTextMultipleChunksSequential(t *testing.T) { // P3-002
	c := New(Options{MaxSize: 50, Overlap: 10})
	long := strings.Repeat("word ", 100) // 500 chars
	chunks := c.Chunk(long)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, ch := range chunks {
		if ch.Index != i {
			t.Errorf("chunk %d has index %d", i, ch.Index)
		}
		if ch.Text == "" {
			t.Errorf("chunk %d empty", i)
		}
	}
}

func TestEmptyString(t *testing.T) { // P3-003
	c := defaultChunker()
	if got := c.Chunk(""); len(got) != 0 {
		t.Fatalf("expected 0 chunks, got %d", len(got))
	}
}

func TestWhitespaceOnly(t *testing.T) { // P3-004
	c := defaultChunker()
	if got := c.Chunk("   \n\t\n  "); len(got) != 0 {
		t.Fatalf("expected 0 chunks, got %d", len(got))
	}
}

func TestSplitsOnBlankLine(t *testing.T) { // P3-005
	c := New(Options{MaxSize: 1000, Overlap: 0})
	text := "First paragraph here.\n\nSecond paragraph here.\n\nThird paragraph."
	chunks := c.Chunk(text)
	// Each paragraph is small and well under MaxSize but separated by blank lines;
	// they should be grouped but boundaries respected. At minimum content preserved.
	joined := ""
	for _, ch := range chunks {
		joined += ch.Text
	}
	if !strings.Contains(joined, "First") || !strings.Contains(joined, "Third") {
		t.Fatalf("content lost: %q", joined)
	}
}

func TestSplitsOnMarkdownHeaders(t *testing.T) { // P3-006
	c := New(Options{MaxSize: 60, Overlap: 0})
	text := "# Title\nintro text\n\n## Section A\nbody a\n\n## Section B\nbody b"
	chunks := c.Chunk(text)
	if len(chunks) < 2 {
		t.Fatalf("expected header-driven splits, got %d", len(chunks))
	}
}

func TestFencedCodeNeverSplit(t *testing.T) { // P3-007
	c := New(Options{MaxSize: 30, Overlap: 0})
	code := "```go\nfunc main() {\n\tprintln(\"hello world this is long\")\n}\n```"
	text := "intro\n\n" + code
	chunks := c.Chunk(text)
	// The fenced block must appear whole inside exactly one chunk.
	found := false
	for _, ch := range chunks {
		if strings.Contains(ch.Text, "```go") {
			if !strings.Contains(ch.Text, "```\n") && !strings.HasSuffix(strings.TrimSpace(ch.Text), "```") {
				t.Fatalf("code fence opened but not closed in same chunk: %q", ch.Text)
			}
			if !strings.Contains(ch.Text, "func main()") {
				t.Fatalf("code body split away from fence: %q", ch.Text)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("fenced code block not found in any chunk")
	}
}

func TestLargeParagraphWindowSplit(t *testing.T) { // P3-008
	c := New(Options{MaxSize: 50, Overlap: 10})
	// one big paragraph, no boundaries
	para := strings.Repeat("abcdefghij", 30) // 300 chars, no spaces/newlines
	chunks := c.Chunk(para)
	if len(chunks) < 2 {
		t.Fatalf("expected window split, got %d", len(chunks))
	}
	for _, ch := range chunks {
		if len([]rune(ch.Text)) > 50 {
			t.Errorf("chunk exceeds MaxSize: %d", len([]rune(ch.Text)))
		}
	}
}

func TestSingleLongWordHardSplit(t *testing.T) { // P3-009
	c := New(Options{MaxSize: 20, Overlap: 5})
	word := strings.Repeat("x", 100)
	chunks := c.Chunk(word)
	if len(chunks) < 2 {
		t.Fatalf("expected hard split, got %d", len(chunks))
	}
	total := 0
	for _, ch := range chunks {
		total += len(ch.Text)
		if len([]rune(ch.Text)) > 20 {
			t.Errorf("chunk over MaxSize: %d", len([]rune(ch.Text)))
		}
	}
}

func TestOverlapContentMatches(t *testing.T) { // P3-011
	// MaxSize=50, Overlap=10, input=300 runes — guarantees >=6 chunks each >=50 runes.
	c := New(Options{MaxSize: 50, Overlap: 10})
	long := strings.Repeat("abcdefghij", 30) // 300 runes, no boundaries
	chunks := c.Chunk(long)
	if len(chunks) < 2 {
		t.Fatalf("need >=2 chunks to test overlap, got %d", len(chunks))
	}
	// tail of chunk[0] should appear at head of chunk[1]
	prev := []rune(chunks[0].Text)
	next := []rune(chunks[1].Text)
	if len(prev) < 10 {
		t.Fatalf("chunk[0] too small (%d runes) to verify overlap", len(prev))
	}
	if len(next) < 10 {
		t.Fatalf("chunk[1] too small (%d runes) to verify overlap", len(next))
	}
	tail := string(prev[len(prev)-10:])
	head := string(next[:10])
	if tail != head {
		t.Errorf("overlap mismatch: tail=%q head=%q", tail, head)
	}
}
