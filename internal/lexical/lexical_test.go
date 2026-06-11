package lexical

import (
	"reflect"
	"testing"
)

func TestTokenizeBasic(t *testing.T) { // P5-001
	got := Tokenize("Hello, World! foo_bar getUserName")
	want := []string{"hello", "world", "foo_bar", "getusername"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTokenizeKeepsCodeIdentifiers(t *testing.T) { // P5-006 support
	got := Tokenize("call get_user() and setValue2")
	// underscores kept inside identifiers; digits kept
	want := []string{"call", "get_user", "and", "setvalue2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestIndexPopulatesTFDF(t *testing.T) { // P5-002
	idx := NewIndex()
	idx.Add("m1", "apple banana apple")
	idx.Add("m2", "banana cherry")

	if tf := idx.TermFreq("m1", "apple"); tf != 2 {
		t.Errorf("tf(m1,apple)=%d want 2", tf)
	}
	if df := idx.DocFreq("banana"); df != 2 {
		t.Errorf("df(banana)=%d want 2", df)
	}
	if df := idx.DocFreq("cherry"); df != 1 {
		t.Errorf("df(cherry)=%d want 1", df)
	}
}

func TestBM25MoreMatchesRankHigher(t *testing.T) { // P5-003
	idx := NewIndex()
	idx.Add("m1", "the database connection is open")
	idx.Add("m2", "database database connection pool database")
	idx.Add("m3", "completely unrelated text about cooking")

	results := idx.Search("database connection", 10)
	if len(results) < 2 {
		t.Fatalf("expected >=2 results, got %d", len(results))
	}
	if results[0].MemoryID != "m2" {
		t.Fatalf("expected m2 first (more matches), got %s", results[0].MemoryID)
	}
}

func TestBM25RareTermWeightedHigher(t *testing.T) { // P5-004
	idx := NewIndex()
	// "the" is common (high df), "quasar" is rare (low df)
	idx.Add("m1", "the the the the the quasar")
	idx.Add("m2", "the the the the the the")
	idx.Add("m3", "the the the the the the")

	results := idx.Search("the quasar", 10)
	if results[0].MemoryID != "m1" {
		t.Fatalf("rare-term doc should rank first, got %s", results[0].MemoryID)
	}
}

func TestSearchNoMatchEmpty(t *testing.T) { // P5-005
	idx := NewIndex()
	idx.Add("m1", "alpha beta gamma")
	results := idx.Search("zzz nonexistent", 10)
	if len(results) != 0 {
		t.Fatalf("expected empty, got %d", len(results))
	}
}

func TestExactCodeIdentifierRetrieval(t *testing.T) { // P5-006
	idx := NewIndex()
	idx.Add("m1", "func getUserName returns the name")
	idx.Add("m2", "some other unrelated content here")
	results := idx.Search("getUserName", 10)
	if len(results) == 0 || results[0].MemoryID != "m1" {
		t.Fatalf("expected m1 for code identifier, got %v", results)
	}
}

func TestRemoveUpdatesDF(t *testing.T) { // P5-007
	idx := NewIndex()
	idx.Add("m1", "shared token here")
	idx.Add("m2", "shared token there")
	if df := idx.DocFreq("shared"); df != 2 {
		t.Fatalf("df before remove=%d want 2", df)
	}
	idx.Remove("m1")
	if df := idx.DocFreq("shared"); df != 1 {
		t.Fatalf("df after remove=%d want 1", df)
	}
	// querying removed doc's unique token should not return it
	results := idx.Search("here", 10)
	for _, r := range results {
		if r.MemoryID == "m1" {
			t.Fatal("removed doc still returned")
		}
	}
}
