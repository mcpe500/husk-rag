package storage

// ClusterRow is the persisted form of a cluster.
type ClusterRow struct {
	ID          int64
	Centroid    []float32
	DataType    string
	MemberCount int
	UpdatedAt   float64
}

// AllMemories returns every stored chunk (used for flat-scan retrieval).
func (s *Store) AllMemories() ([]Memory, error) {
	// Pre-size the result slice to avoid repeated append growth.
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM memories`).Scan(&count); err != nil {
		count = 0
	}
	out := make([]Memory, 0, count)

	rows, err := s.db.Query(`SELECT ` + selectCols + ` FROM memories`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MemoriesByClusters returns chunks whose cluster_id is in the given set.
func (s *Store) MemoriesByClusters(ids []int64) ([]Memory, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q := `SELECT ` + selectCols + ` FROM memories WHERE cluster_id IN (`
	args := make([]any, len(ids))
	for i, id := range ids {
		if i > 0 {
			q += ","
		}
		q += "?"
		args[i] = id
	}
	q += ")"
	rows, err := s.db.Query(q, args...)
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

// DeleteSource removes all memory rows for the given sourceID.
// DeleteSource removes all memory rows and their lexical index entries for
// the given sourceID in a single transaction.
func (s *Store) DeleteSource(sourceID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := deleteSourceTx(tx, sourceID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// DeleteCluster removes a cluster row by id.
func (s *Store) DeleteCluster(id int64) error {
	_, err := s.db.Exec(`DELETE FROM clusters WHERE cluster_id=?`, id)
	return err
}

// UpsertCluster persists (insert-or-replace) a cluster row.
func (s *Store) UpsertCluster(c ClusterRow) error {
	_, err := s.db.Exec(
		`INSERT INTO clusters (cluster_id, centroid_vector, data_type, member_count, updated_at)
		 VALUES (?,?,?,?,?)
		 ON CONFLICT(cluster_id) DO UPDATE SET
		   centroid_vector=excluded.centroid_vector,
		   data_type=excluded.data_type,
		   member_count=excluded.member_count,
		   updated_at=excluded.updated_at`,
		c.ID, encodeVector(c.Centroid), nullStr(c.DataType), c.MemberCount, c.UpdatedAt,
	)
	return err
}

// LoadClusters returns all persisted clusters (for warm-starting the manager).
func (s *Store) LoadClusters() ([]ClusterRow, error) {
	rows, err := s.db.Query(`SELECT cluster_id, centroid_vector, data_type, member_count, updated_at FROM clusters`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClusterRow
	for rows.Next() {
		var (
			c    ClusterRow
			blob []byte
			dt   nullString
		)
		if err := rows.Scan(&c.ID, &blob, &dt, &c.MemberCount, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Centroid = decodeVector(blob)
		c.DataType = dt.String()
		out = append(out, c)
	}
	return out, rows.Err()
}

// PutLexical writes the token→freq map for a memory into the inverted index
// and bumps corpus_stats doc_freq for each distinct token.
func (s *Store) PutLexical(memoryID string, tokens map[string]int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	for tok, tf := range tokens {
		if _, err := tx.Exec(
			`INSERT INTO inverted_index (token, memory_id, term_freq) VALUES (?,?,?)
			 ON CONFLICT(token, memory_id) DO UPDATE SET term_freq=excluded.term_freq`,
			tok, memoryID, tf); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec(
			`INSERT INTO corpus_stats (token, doc_freq) VALUES (?,1)
			 ON CONFLICT(token) DO UPDATE SET doc_freq = doc_freq + 1`, tok); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// LexicalRow holds one memory's token→freq map for BM25 warm-start.
type LexicalRow struct {
	MemoryID string
	Tokens   map[string]int
}

// LoadLexical reads all inverted_index rows grouped by memory_id for warm-start.
func (s *Store) LoadLexical() ([]LexicalRow, error) {
	rows, err := s.db.Query(`SELECT memory_id, token, term_freq FROM inverted_index`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]map[string]int{}
	for rows.Next() {
		var (
			mid string
			tok string
			tf  int
		)
		if err := rows.Scan(&mid, &tok, &tf); err != nil {
			return nil, err
		}
		if byID[mid] == nil {
			byID[mid] = map[string]int{}
		}
		byID[mid][tok] = tf
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]LexicalRow, 0, len(byID))
	for mid, toks := range byID {
		out = append(out, LexicalRow{MemoryID: mid, Tokens: toks})
	}
	return out, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type nullString struct {
	s     string
	valid bool
}

func (n *nullString) Scan(v any) error {
	if v == nil {
		n.valid = false
		return nil
	}
	switch t := v.(type) {
	case string:
		n.s, n.valid = t, true
	case []byte:
		n.s, n.valid = string(t), true
	}
	return nil
}

func (n nullString) String() string { return n.s }
