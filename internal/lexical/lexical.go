package lexical

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// Tokenize lowercases and splits text into tokens, keeping underscores and
// digits so code identifiers (get_user, setValue2) survive intact.
func Tokenize(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, strings.ToLower(f))
	}
	return out
}

// BM25 tuning constants.
const (
	k1 = 1.5
	b  = 0.75
)

// Result is one scored hit.
type Result struct {
	MemoryID string
	Score    float64
}

// Index is an in-memory BM25 inverted index.
type Index struct {
	tf       map[string]map[string]int // memoryID -> token -> freq
	df       map[string]int            // token -> doc count
	docLen   map[string]int            // memoryID -> token count
	totalLen int
}

func NewIndex() *Index {
	return &Index{
		tf:     make(map[string]map[string]int),
		df:     make(map[string]int),
		docLen: make(map[string]int),
	}
}

// Add indexes a document. Re-adding the same id replaces the prior entry.
func (ix *Index) Add(memoryID, content string) {
	if _, exists := ix.tf[memoryID]; exists {
		ix.Remove(memoryID)
	}
	tokens := Tokenize(content)
	freq := make(map[string]int)
	for _, t := range tokens {
		freq[t]++
	}
	ix.tf[memoryID] = freq
	ix.docLen[memoryID] = len(tokens)
	ix.totalLen += len(tokens)
	for tok := range freq {
		ix.df[tok]++
	}
}

// Remove deletes a document, decrementing doc frequencies.
func (ix *Index) Remove(memoryID string) {
	freq, ok := ix.tf[memoryID]
	if !ok {
		return
	}
	for tok := range freq {
		ix.df[tok]--
		if ix.df[tok] <= 0 {
			delete(ix.df, tok)
		}
	}
	ix.totalLen -= ix.docLen[memoryID]
	delete(ix.tf, memoryID)
	delete(ix.docLen, memoryID)
}

func (ix *Index) TermFreq(memoryID, token string) int {
	if f, ok := ix.tf[memoryID]; ok {
		return f[token]
	}
	return 0
}

func (ix *Index) DocFreq(token string) int { return ix.df[token] }

func (ix *Index) numDocs() int { return len(ix.tf) }

func (ix *Index) avgDocLen() float64 {
	n := ix.numDocs()
	if n == 0 {
		return 0
	}
	return float64(ix.totalLen) / float64(n)
}

// LoadFromRows restores the index from pre-computed token maps (loaded from
// persistent storage). Each entry provides the memory_id, its token→freq map,
// and the total token count (docLen). This avoids re-tokenizing all content.
func (ix *Index) LoadFromRows(rows []struct {
	MemoryID string
	Tokens   map[string]int
	DocLen   int
}) {
	for _, r := range rows {
		ix.tf[r.MemoryID] = r.Tokens
		ix.docLen[r.MemoryID] = r.DocLen
		ix.totalLen += r.DocLen
		for tok := range r.Tokens {
			ix.df[tok]++
		}
	}
}

// Search ranks documents by BM25 over the query tokens, returning up to topK
// non-zero results, highest score first.
func (ix *Index) Search(query string, topK int) []Result {
	qTokens := Tokenize(query)
	if len(qTokens) == 0 || ix.numDocs() == 0 {
		return nil
	}
	n := float64(ix.numDocs())
	avgdl := ix.avgDocLen()
	// Guard: if avgdl == 0 (all docs have zero tokens), fall back to pure IDF
	// to avoid NaN from dl/avgdl = 0/0.
	safeAvgdl := avgdl
	if safeAvgdl == 0 {
		safeAvgdl = 1
	}

	scores := make(map[string]float64)
	for _, qt := range qTokens {
		df := ix.df[qt]
		if df == 0 {
			continue
		}
		idf := math.Log((n-float64(df)+0.5)/(float64(df)+0.5) + 1)
		for id, freq := range ix.tf {
			f := freq[qt]
			if f == 0 {
				continue
			}
			dl := float64(ix.docLen[id])
			denom := float64(f) + k1*(1-b+b*dl/safeAvgdl)
			scores[id] += idf * (float64(f) * (k1 + 1)) / denom
		}
	}

	results := make([]Result, 0, len(scores))
	for id, sc := range scores {
		if sc > 0 {
			results = append(results, Result{MemoryID: id, Score: sc})
		}
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].MemoryID < results[j].MemoryID // stable tiebreak
		}
		return results[i].Score > results[j].Score
	})
	if topK > 0 && len(results) > topK {
		results = results[:topK]
	}
	return results
}
