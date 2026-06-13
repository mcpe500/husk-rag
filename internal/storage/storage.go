package storage

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Memory is one stored chunk with its Lane-V vector.
type Memory struct {
	MemoryID   string
	SourceID   string
	ChunkIndex int
	ClusterID  int64
	Content    string
	Metadata   json.RawMessage
	Vector     []float32
	CreatedAt  float64
	UpdatedAt  float64
}

// Store wraps a SQLite (WAL) connection.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the SQLite database at path, enables WAL,
// and ensures the schema exists.
func Open(path string) (*Store, error) {
	// Sanitize path: reject URI injection characters that could override SQLite pragmas.
	if strings.ContainsAny(path, "?&") {
		return nil, fmt.Errorf("db path contains invalid characters ('?' or '&'): %q", path)
	}
	path = filepath.Clean(path)
	// Ensure parent directory exists so SQLite can create the database file.
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}
	// _txlock=immediate makes db.Begin() emit `BEGIN IMMEDIATE` so the upsert/
	// delete write transactions acquire the write lock up front (spec §6),
	// avoiding deferred-to-immediate upgrade deadlocks. _pragma busy_timeout
	// avoids "database is locked" under concurrency.
	dsn := fmt.Sprintf("file:%s?_txlock=immediate&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows only one writer. Serialize all access through a single
	// connection to eliminate SQLITE_BUSY contention. WAL still gives the
	// process consistent reads; this is the recommended pattern for
	// database/sql + SQLite on a local single-process engine.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// DB returns the underlying *sql.DB for diagnostic queries (tests only).
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	_, err := s.db.Exec(schemaSQL)
	return err
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS clusters (
    cluster_id      INTEGER PRIMARY KEY AUTOINCREMENT,
    centroid_vector BLOB    NOT NULL,
    data_type       TEXT,
    member_count    INTEGER NOT NULL DEFAULT 0,
    updated_at      REAL    NOT NULL
);
CREATE TABLE IF NOT EXISTS memories (
    memory_id    TEXT    PRIMARY KEY,
    source_id    TEXT    NOT NULL,
    chunk_index  INTEGER NOT NULL,
    cluster_id   INTEGER,
    content      TEXT    NOT NULL,
    metadata     TEXT,
    vector       BLOB    NOT NULL,
    created_at   REAL    NOT NULL,
    updated_at   REAL    NOT NULL,
    UNIQUE(source_id, chunk_index)
);
CREATE INDEX IF NOT EXISTS idx_mem_source  ON memories(source_id);
CREATE INDEX IF NOT EXISTS idx_mem_cluster ON memories(cluster_id);
CREATE TABLE IF NOT EXISTS inverted_index (
    token       TEXT    NOT NULL,
    memory_id   TEXT    NOT NULL,
    term_freq   INTEGER NOT NULL,
    PRIMARY KEY (token, memory_id)
);
CREATE TABLE IF NOT EXISTS corpus_stats (
    token       TEXT PRIMARY KEY,
    doc_freq    INTEGER NOT NULL
);
`

// --- vector (de)serialization: float32 little-endian ---

func encodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(f))
	}
	return b
}

// decodeVectorInto decodes little-endian float32 blob into an existing slice,
// avoiding allocation when dst already has the right capacity.
func decodeVectorInto(dst []float32, b []byte) []float32 {
	n := len(b) / 4
	if cap(dst) >= n {
		dst = dst[:n]
	} else {
		dst = make([]float32, n)
	}
	for i := 0; i < n; i++ {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return dst
}

func decodeVector(b []byte) []float32 { return decodeVectorInto(nil, b) }

// --- CRUD ---

// InsertMemory inserts a single row. Returns error on UNIQUE violation.
func (s *Store) InsertMemory(m Memory) error {
	return insertMemoryTx(s.db, m)
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertMemoryTx(e execer, m Memory) error {
	var meta any
	if len(m.Metadata) > 0 {
		meta = string(m.Metadata)
	}
	var cluster any
	if m.ClusterID != 0 {
		cluster = m.ClusterID
	}
	_, err := e.Exec(
		`INSERT INTO memories
		 (memory_id, source_id, chunk_index, cluster_id, content, metadata, vector, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		m.MemoryID, m.SourceID, m.ChunkIndex, cluster, m.Content, meta,
		encodeVector(m.Vector), m.CreatedAt, m.UpdatedAt,
	)
	return err
}

func scanMemory(rs interface{ Scan(...any) error }) (Memory, error) {
	var (
		m       Memory
		cluster sql.NullInt64
		meta    sql.NullString
		vecBlob []byte
	)
	if err := rs.Scan(&m.MemoryID, &m.SourceID, &m.ChunkIndex, &cluster,
		&m.Content, &meta, &vecBlob, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return Memory{}, err
	}
	if cluster.Valid {
		m.ClusterID = cluster.Int64
	}
	if meta.Valid {
		m.Metadata = json.RawMessage(meta.String)
	}
	m.Vector = decodeVector(vecBlob)
	return m, nil
}

const selectCols = `memory_id, source_id, chunk_index, cluster_id, content, metadata, vector, created_at, updated_at`

func (s *Store) GetByMemoryID(id string) (Memory, error) {
	row := s.db.QueryRow(`SELECT `+selectCols+` FROM memories WHERE memory_id=?`, id)
	return scanMemory(row)
}

func (s *Store) GetBySourceID(source string) ([]Memory, error) {
	rows, err := s.db.Query(
		`SELECT `+selectCols+` FROM memories WHERE source_id=? ORDER BY chunk_index ASC`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpsertSource atomically replaces all chunks for a source_id: delete old
// (including lexical entries), insert new (including lexical entries), in a
// single transaction (P2-007, P2-008).
func (s *Store) UpsertSource(source string, mems []Memory) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := deleteSourceTx(tx, source); err != nil {
		tx.Rollback()
		return err
	}
	for _, m := range mems {
		if err := insertMemoryTx(tx, m); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func deleteSourceTx(tx *sql.Tx, source string) error {
	// Batch: decrement doc_freq for all tokens belonging to any chunk of this source.
	if _, err := tx.Exec(
		`UPDATE corpus_stats SET doc_freq = doc_freq - 1
		 WHERE token IN (
		   SELECT DISTINCT token FROM inverted_index
		   WHERE memory_id IN (SELECT memory_id FROM memories WHERE source_id=?)
		 )`, source); err != nil {
		return err
	}
	// Remove corpus_stats rows whose doc_freq has dropped to zero.
	if _, err := tx.Exec(`DELETE FROM corpus_stats WHERE doc_freq <= 0`); err != nil {
		return err
	}
	// Batch: remove inverted_index rows for all chunks of this source.
	if _, err := tx.Exec(
		`DELETE FROM inverted_index
		 WHERE memory_id IN (SELECT memory_id FROM memories WHERE source_id=?)`, source); err != nil {
		return err
	}
	// Finally remove the memory rows.
	if _, err := tx.Exec(`DELETE FROM memories WHERE source_id=?`, source); err != nil {
		return err
	}
	return nil
}

// CountChunks returns the total number of stored memory chunks.
func (s *Store) CountChunks() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM memories`).Scan(&n)
	return n, err
}
