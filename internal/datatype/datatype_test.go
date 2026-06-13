package datatype

import (
	"strings"
	"testing"
)

func TestDetectCode(t *testing.T) {
	cases := []struct{ name, content string }{
		{"go func", "func main() {\n\tfmt.Println(\"hi\")\n\tfor i := 0; i < 10; i++ {\n\t\t_ = i\n\t}\n}"},
		{"semicolons+braces+low prose", "const x = 42; if (x > 0) { return x * 2; } else { return -1; }"},
		{"lots of symbols", "a = b.c->d[0] + e % f; g && h || i << 2"},
	}
	for _, c := range cases {
		if got := Detect(c.content); got != "code" {
			t.Errorf("%s: Detect=%q want code", c.name, got)
		}
	}
}

func TestDetectChat(t *testing.T) {
	chats := []string{
		"hey how are you? i'm good thanks",
		"lol that's awesome :)",
		"yeah i think we should do that",
		"u there? ok cool",
	}
	for _, c := range chats {
		if got := Detect(c); got != "chat" {
			t.Errorf("Detect(%q)=%q want chat", c, got)
		}
	}
}

func TestDetectDocument(t *testing.T) {
	docs := []string{
		"The system architecture consists of three primary components that work together to provide reliable service delivery across distributed environments. This document outlines the operational characteristics and integration patterns.",
		"Introduction. This specification defines the requirements for the retrieval engine. The engine shall operate as a standalone binary with zero external dependencies.",
	}
	for _, c := range docs {
		if got := Detect(c); got != "document" {
			t.Errorf("Detect(%q)=%q want document", c, got)
		}
	}
}

func TestDetectEmpty(t *testing.T) {
	if got := Detect(""); got != "document" {
		t.Errorf("Detect(\"\")=%q want document (safe default)", got)
	}
}

func TestDetectLongerCodeBlocks(t *testing.T) {
	// markdown with fenced code → code
	md := "Here is some code:\n\n```\nfunc add(a, b int) int {\n  return a + b\n}\n```\n\nThat was code."
	if got := Detect(md); got != "code" {
		t.Errorf("markdown-with-code: Detect=%q want code", got)
	}
}

// Signal-scores must be deterministic: same input → same output.
func TestDetectDeterministic(t *testing.T) {
	in := "func f() int { x := 1; return x + 2 }"
	a := Detect(in)
	b := Detect(in)
	if a != b {
		t.Fatalf("non-deterministic: %q vs %q", a, b)
	}
}

// Boundary: very short ambiguous input should still return a valid type.
func TestDetectShortInput(t *testing.T) {
	for _, in := range []string{"hi", "x", "42"} {
		got := Detect(in)
		switch got {
		case "code", "chat", "document":
		default:
			t.Errorf("Detect(%q)=%q invalid type", in, got)
		}
	}
}

// Prose-heavy text with a few symbols should still classify as document, not code.
func TestDetectProseWithMinorSymbols(t *testing.T) {
	prose := "The user interface supports drag-and-drop, copy/paste, and undo/redo. " +
		"It also handles file I/O and provides a 10x speedup over v1.0."
	if got := Detect(prose); got == "code" {
		t.Errorf("prose with minor symbols classified as code; got %q", got)
	}
	_ = strings.Contains // keep import
}
