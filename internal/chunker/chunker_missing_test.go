package chunker

import (
	"strings"
	"testing"
)

// P3-010: pure code input produces chunks that are syntactically whole at fences
func TestPureCodeInputAtomicFences(t *testing.T) {
	c := New(Options{MaxSize: 80, Overlap: 0})
	// Input is entirely fenced code blocks — none should be split mid-fence
	input := strings.Join([]string{
		"```go",
		"func Alpha() int { return 1 }",
		"```",
		"",
		"```go",
		"func Beta() string { return \"hello\" }",
		"```",
		"",
		"```go",
		"func Gamma() bool { return true }",
		"```",
	}, "\n")

	chunks := c.Chunk(input)
	if len(chunks) == 0 {
		t.Fatal("no chunks for code input")
	}

	for _, ch := range chunks {
		opens := strings.Count(ch.Text, "```")
		// each chunk that contains a fence open must also contain the close
		// (opens must be even: open+close pairs)
		if strings.Contains(ch.Text, "```") && opens%2 != 0 {
			t.Fatalf("unmatched fence in chunk %d: %q", ch.Index, ch.Text)
		}
	}
}
