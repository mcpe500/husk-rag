// Package datatype implements spec §4.3 data_type detection. Token-density,
// entropy, and punctuation signatures are used to classify content as one of
// the three retrieval lanes: code | chat | document. The detected type is a
// hard pre-filter before centroid math (spec §5).
package datatype

import (
	"math"
	"strings"
	"unicode"
)

// Detect classifies content as "code", "chat", or "document" using structural
// and statistical signatures (spec §4.3). Empty/ambiguous input defaults to
// "document" (the safest general-purpose lane).
func Detect(content string) string {
	if len(content) == 0 {
		return "document"
	}

	// --- Signal: fenced code blocks (strong code indicator) ---
	if strings.Count(content, "```") >= 2 {
		return "code"
	}

	// --- Signal: code keywords (strong) ---
	if hasCodeKeyword(content) {
		return "code"
	}

	// Compute statistical features over printable chars.
	runes := []rune(content)
	n := len(runes)
	if n == 0 {
		return "document"
	}

	// Counters for punctuation/structure signatures.
	var (
		letters, digits          int
		spaces                   int
		semicolons, braces       int
		parens, brackets         int
		operators                int // = + - * / % & | < > !
		quotes                   int // ' " `
		upperStart, lowerStart   int // sentence starts
		questionExclaim          int // ? !
		contractions             int // ' in chat
		newlines                 int
		tabs                     int
		commas                   int
		periods                  int
	)
	freq := make(map[rune]int)
	for _, r := range runes {
		freq[r]++
		switch {
		case unicode.IsLetter(r):
			letters++
		case unicode.IsDigit(r):
			digits++
		case r == ' ':
			spaces++
		case r == '\n':
			newlines++
		case r == '\t':
			tabs++
		case r == ';':
			semicolons++
		case r == '{' || r == '}':
			braces++
		case r == '(' || r == ')':
			parens++
		case r == '[' || r == ']':
			brackets++
		case r == '=' || r == '+' || r == '-' || r == '*' || r == '/' || r == '%' ||
			r == '&' || r == '|' || r == '<' || r == '>' || r == '!' || r == '~' ||
			r == '^' || r == '?':
			operators++
		case r == '"' || r == '\'' || r == '`':
			quotes++
		case r == ',':
			commas++
		case r == '.':
			periods++
		}
	}

	// Contraction signal (chat): "don't", "i'm", "you're", etc.
	lc := strings.ToLower(content)
	for _, c := range []string{"don't", "i'm", "you're", "can't", "it's", "that's", "we're", "they're", "isn't", "won't"} {
		contractions += strings.Count(lc, c)
	}

	// --- Chat signatures ---
	// chatMarker: lowercase sentence starts, contractions, ?/!, few semicolons.
	// Detect sentence starts: first rune after ". " or at start.
	sentenceStarts := sentenceStartLower(runes)
	for _, s := range sentenceStarts {
		if unicode.IsLower(s) {
			lowerStart++
		} else if unicode.IsUpper(s) {
			upperStart++
		}
	}
	_ = upperStart

	// Compute Shannon entropy over char distribution.
	var entropy float64
	total := float64(n)
	for _, c := range freq {
		p := float64(c) / total
		if p > 0 {
			entropy -= p * math.Log2(p)
		}
	}

	// Symbol density (code indicator): punctuation excluding prose punctuation.
	symbols := braces + semicolons + parens + brackets + operators
	symbolDensity := float64(symbols) / float64(n)

	// --- Scoring ---
	var codeScore, chatScore, docScore float64

	// Code signals
	codeScore += symbolDensity * 100 // high symbol density → code
	codeScore += float64(tabs) * 8   // indentation
	codeScore += float64(newlines) * 1.5
	if braces > 0 {
		codeScore += float64(braces) * 6
	}
	if semicolons > 0 {
		codeScore += float64(semicolons) * 5
	}
	if digits > 0 && letters > 0 {
		codeScore += float64(digits) / float64(letters+digits) * 20 // numeric density
	}
	_ = entropy // high entropy favors code; modest contribution
	if entropy > 4.2 {
		codeScore += (entropy - 4.2) * 15
	}

	// Chat signals
	chatScore += float64(contractions) * 25
	chatScore += float64(lowerStart) * 6   // lowercase sentence starts
	chatScore += float64(questionExclaim) * 3
	// Low symbol density + short words → chat
	if symbolDensity < 0.02 {
		chatScore += 20
	}
	// Colloquial abbreviations
	for _, slang := range []string{" lol", " ok ", " u ", " r ", " thx", " btw", " omg", "idk", "tbh"} {
		if strings.Contains(lc, slang) {
			chatScore += 15
		}
	}
	// Strong chat indicator: lowercase-only text (no capitals anywhere) + short
	// average word length + no code symbols. Casual chat is rarely capitalized.
	upperCount := 0
	for _, r := range runes {
		if unicode.IsUpper(r) {
			upperCount++
		}
	}
	if upperCount == 0 && symbolDensity < 0.03 && letters > 0 {
		chatScore += 35
	}
	// Very short average word length → chat (casual text uses short words)
	words := strings.Fields(content)
	if len(words) > 0 {
		totalWordLen := 0
		for _, w := range words {
			totalWordLen += len(w)
		}
		avgWordLen := float64(totalWordLen) / float64(len(words))
		if avgWordLen < 4.5 {
			chatScore += 12
		}
	}

	// Document signals
	docScore += float64(periods) * 1.5
	docScore += float64(commas) * 1.0
	docScore += float64(upperStart) * 2.0
	// Prose ratio: letters/(letters+symbols+spaces) high → document
	if letters > 0 {
		proseRatio := float64(letters) / float64(letters+symbols+spaces+1)
		docScore += proseRatio * 40
	}
	// Low newline + low symbol density + decent length → document
	if newlines < n/80 && symbolDensity < 0.03 {
		docScore += 15
	}

	// Pick max
	switch {
	case codeScore >= chatScore && codeScore >= docScore:
		return "code"
	case chatScore >= docScore:
		return "chat"
	default:
		return "document"
	}
}

// sentenceStartLower returns the first lowercase letter after each ". " or
// sentence boundary, used to detect chat-style lowercase sentence starts.
func sentenceStartLower(runes []rune) []rune {
	var out []rune
	prev := '.'
	for i, r := range runes {
		if (prev == '.' || prev == '!' || prev == '?' || prev == '\n') && unicode.IsLetter(r) {
			out = append(out, r)
			// skip rest of word by advancing prev past non-space
			_ = i
		}
		prev = r
	}
	return out
}

var codeKeywords = []string{
	"func ", "func(", "func\n", "def ", "function ", "function(",
	"var ", "const ", "let ", "import ", "package ", "return ",
	"public ", "private ", "class ", "void ", "int ", "string ",
	"if (", "for (", "while (", "switch ", "case ", "=>", "->",
	"#!/", "#!/", "#include", "package main",
}

func hasCodeKeyword(s string) bool {
	for _, kw := range codeKeywords {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}
