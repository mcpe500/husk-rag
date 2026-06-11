package storage

import (
	"path/filepath"
	"testing"
)

// TestOpenURIInjectionRejected verifies that HUSK_DB_PATH values containing
// '?' or '&' (SQLite URI injection characters) are rejected by storage.Open.
func TestOpenURIInjectionRejected(t *testing.T) {
	paths := []string{
		"/tmp/husk.db?_pragma=foreign_keys(off)",
		"/tmp/husk.db&journal_mode=delete",
		"husk.db?mode=memory",
	}
	for _, p := range paths {
		_, err := Open(p)
		if err == nil {
			t.Errorf("Open(%q): expected error for URI injection path, got nil", p)
		}
	}
}

// TestOpenMkdirAll verifies that storage.Open creates the parent directory
// if it does not exist, rather than crashing with an opaque SQLite error.
func TestOpenMkdirAll(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "nested", "sub", "husk.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open with missing parent dirs: %v", err)
	}
	defer st.Close()
	// Verify the DB is functional.
	_, err = st.AllMemories()
	if err != nil {
		t.Fatalf("AllMemories after MkdirAll open: %v", err)
	}
}

// TestOpenMemoryPath verifies that ":memory:" is accepted (special SQLite value).
func TestOpenMemoryPath(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:): %v", err)
	}
	defer st.Close()
}
