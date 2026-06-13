package engine

import (
	"encoding/json"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mcpe500/husk-rag/internal/chunker"
	"github.com/mcpe500/husk-rag/internal/cluster"
	"github.com/mcpe500/husk-rag/internal/datatype"
	"github.com/mcpe500/husk-rag/internal/embed"
	"github.com/mcpe500/husk-rag/internal/fusion"
	"github.com/mcpe500/husk-rag/internal/lexical"
	"github.com/mcpe500/husk-rag/internal/storage"
)

// Config tunes the engine.
type Config struct {
	EmbedDim      int
	Theta         float64
	TopNClusters  int
	FlatThreshold int
	RRFK          int
	ChunkMaxSize  int
	ChunkOverlap  int
}

// Engine orchestrates chunking, embedding, lexical indexing, clustering, and
// fused retrieval over the storage layer.
type Engine struct {
	store    *storage.Store
	cfg      Config
	embedder *embed.Embedder
	chunker  *chunker.Chunker
	clusters *cluster.Manager
	lexIndex *lexical.Index
	mu       sync.RWMutex
	embedDim int
}

// IngestResult summarizes an ingest operation.
type IngestResult struct {
	Chunks     int
	ClusterIDs []int64
}

// QueryInput is either a text query or a precomputed vector (exactly one).
type QueryInput struct {
	Text     string
	Vector   []float32
	TopK     int
	DataType string
}

// QueryHit is one ranked result.
type QueryHit struct {
	MemoryID  string
	SourceID  string
	Content   string
	Metadata  json.RawMessage
	Score     float64
	ClusterID int64
}

// New builds an engine and warm-starts cluster + lexical state from storage.
func New(store *storage.Store, cfg Config) *Engine {
	if cfg.EmbedDim <= 0 {
		cfg.EmbedDim = 256
	}
	if cfg.RRFK <= 0 {
		cfg.RRFK = 60
	}
	e := &Engine{
		store:    store,
		cfg:      cfg,
		embedDim: cfg.EmbedDim,
		embedder: embed.New(cfg.EmbedDim),
		chunker:  chunker.New(chunker.Options{MaxSize: cfg.ChunkMaxSize, Overlap: cfg.ChunkOverlap}),
		clusters: cluster.NewManager(cluster.Config{
			Theta: cfg.Theta, TopN: cfg.TopNClusters, FlatThreshold: cfg.FlatThreshold,
		}),
		lexIndex: lexical.NewIndex(),
	}
	e.warmStart()
	return e
}

// warmStart rebuilds in-memory cluster + lexical indexes from persisted data.
// Lexical state is loaded from the inverted_index/corpus_stats tables if they
// contain data. Falls back to re-tokenizing from memories.content if empty.
func (e *Engine) warmStart() {
	rows, err := e.store.LoadClusters()
	if err != nil {
		log.Fatalf("engine: warmStart LoadClusters: %v", err)
	}
	for _, c := range rows {
		e.clusters.Load(c.ID, c.Centroid, c.DataType, c.MemberCount)
	}

	// Try loading lexical state from persisted inverted_index.
	lexRows, err := e.store.LoadLexical()
	if err != nil {
		log.Printf("engine: warmStart LoadLexical failed: %v", err)
	}
	if len(lexRows) > 0 {
		// Reconstruct docLen by re-tokenizing content (needed for BM25 avgdl).
		memMap := map[string]string{}
		mems, merr := e.store.AllMemories()
		if merr != nil {
			log.Printf("engine: warmStart AllMemories failed: %v", merr)
		} else {
			for _, m := range mems {
				memMap[m.MemoryID] = m.Content
			}
		}
		data := make([]struct {
			MemoryID string
			Tokens   map[string]int
			DocLen   int
		}, 0, len(lexRows))
		for _, lr := range lexRows {
			dl := len(lexical.Tokenize(memMap[lr.MemoryID]))
			data = append(data, struct {
				MemoryID string
				Tokens   map[string]int
				DocLen   int
			}{lr.MemoryID, lr.Tokens, dl})
		}
		e.lexIndex.LoadFromRows(data)
		return
	}

	// Fallback: no persisted lexical state — rebuild from content.
	mems, err := e.store.AllMemories()
	if err != nil {
		log.Printf("engine: warmStart AllMemories failed (BM25 index empty): %v", err)
		return
	}
	for _, m := range mems {
		e.lexIndex.Add(m.MemoryID, m.Content)
	}
}

// Ingest chunks, embeds, clusters, and stores content under source_id.
// Re-ingesting an existing source_id replaces its prior chunks.
// In-memory state (lexIndex + clusters) is mutated BEFORE the DB write so that
// new cluster IDs are allocated inside the lock. On DB failure the in-memory
// changes are fully rolled back via a snapshot taken before the operation.
func (e *Engine) Ingest(sourceID, content string, metadata map[string]json.RawMessage, dataType string) (IngestResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Spec §4.3: if caller did not supply a data_type, detect it from content
	// using token-density/entropy/punctuation signatures.
	if dataType == "" {
		dataType = datatype.Detect(content)
	}

	// Fetch old chunks (nil slice = new source, no rollback needed for old data).
	old, _ := e.store.GetBySourceID(sourceID)

	// --- Phase 1: snapshot + mutate in-memory state ---

	// Remove old lex entries.
	for _, m := range old {
		e.lexIndex.Remove(m.MemoryID)
	}

	// Decrement old cluster counts; record which clusters were emptied.
	preSnap := e.clusters.SnapshotMembers() // used for rollback
	removedClusterIDs := map[int64]struct{}{}
	if len(old) > 0 {
		clusterDelta := map[int64]int{}
		for _, m := range old {
			clusterDelta[m.ClusterID]++
		}
		for cid, n := range clusterDelta {
			e.clusters.Decrement(cid, n)
			if e.clusters.MemberCount(cid) == 0 {
				removedClusterIDs[cid] = struct{}{}
			}
		}
	}

	// Build new memories (allocates cluster IDs inside the lock).
	chunks := e.chunker.Chunk(content)
	now := float64(time.Now().UnixNano()) / 1e9

	var metaRaw json.RawMessage
	if metadata != nil {
		if b, err2 := json.Marshal(metadata); err2 == nil {
			metaRaw = b
		}
	}

	newMems := make([]storage.Memory, 0, len(chunks))
	newClusterSet := map[int64]struct{}{}
	for _, ch := range chunks {
		vec := e.embedder.Embed(ch.Text)
		cid, _ := e.clusters.Route(vec, dataType)
		newClusterSet[cid] = struct{}{}
		newMems = append(newMems, storage.Memory{
			MemoryID:   sourceID + ":" + strconv.Itoa(ch.Index),
			SourceID:   sourceID,
			ChunkIndex: ch.Index,
			ClusterID:  cid,
			Content:    ch.Text,
			Metadata:   metaRaw,
			Vector:     vec,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
	}

	// --- Phase 2: DB write ---
	// Build centroid map before DB write in case we need to roll back.
	centroidSnap := make(map[int64][]float32)
	for id := range preSnap {
		if c := e.clusters.Centroid(id); c != nil {
			centroidSnap[id] = append([]float32(nil), c...)
		}
	}

	if err := e.store.UpsertSource(sourceID, newMems); err != nil {
		// Roll back: restore lex index for old chunks.
		for _, m := range old {
			e.lexIndex.Add(m.MemoryID, m.Content)
		}
		// Roll back: restore cluster manager to pre-snapshot state.
		e.clusters.RestoreSnapshot(preSnap, centroidSnap, dataType)
		return IngestResult{}, err
	}

	// --- Phase 3: finalize in-memory state (DB committed) ---
	// Add new lex entries to in-memory BM25 index + persist to SQLite.
	for _, m := range newMems {
		e.lexIndex.Add(m.MemoryID, m.Content)
		// Persist lexical state to inverted_index/corpus_stats so warmStart can
		// load BM25 without re-tokenizing all content.
		toks := lexical.Tokenize(m.Content)
		freq := make(map[string]int, len(toks))
		for _, t := range toks {
			freq[t]++
		}
		if err := e.store.PutLexical(m.MemoryID, freq); err != nil {
			log.Printf("engine: PutLexical %q failed: %v", m.MemoryID, err)
		}
	}
	// Delete empty clusters from storage.
	for cid := range removedClusterIDs {
		_ = e.store.DeleteCluster(cid)
	}
	// Persist updated cluster centroids.
	for cid := range newClusterSet {
		if info, ok := e.clusters.Get(cid); ok {
			_ = e.store.UpsertCluster(storage.ClusterRow{
				ID: cid, Centroid: info.Centroid, DataType: info.DataType,
				MemberCount: info.Members, UpdatedAt: now,
			})
		}
	}

	clusterIDs := make([]int64, 0, len(newClusterSet))
	for id := range newClusterSet {
		clusterIDs = append(clusterIDs, id)
	}
	return IngestResult{Chunks: len(newMems), ClusterIDs: clusterIDs}, nil
}

// Query runs hybrid retrieval (lexical BM25 + vector cosine) fused by RRF.
func (e *Engine) Query(in QueryInput) ([]QueryHit, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	topK := in.TopK
	if topK <= 0 {
		topK = 5
	}

	var qVec []float32
	if len(in.Vector) > 0 {
		if len(in.Vector) != e.embedDim {
			return nil, &DimMismatchError{Got: len(in.Vector), Want: e.embedDim}
		}
		qVec = in.Vector
	} else {
		qVec = e.embedder.Embed(in.Text)
	}

	// candidate pool: routed clusters, or flat scan for small DBs
	clusterIDs := e.clusters.QueryClusters(qVec, in.DataType)
	var pool []storage.Memory
	var err error
	if clusterIDs == nil {
		pool, err = e.store.AllMemories()
	} else {
		pool, err = e.store.MemoriesByClusters(clusterIDs)
	}
	if err != nil {
		return nil, err
	}
	// data_type filter: clusters are type-homogeneous, so filter the pool by
	// each memory's cluster type. Applies on BOTH flat-scan and routed paths.
	if in.DataType != "" {
		filtered := pool[:0:0]
		for _, m := range pool {
			if info, ok := e.clusters.Get(m.ClusterID); ok && info.DataType == in.DataType {
				filtered = append(filtered, m)
			}
		}
		pool = filtered
	}
	if len(pool) == 0 {
		return []QueryHit{}, nil
	}

	// Lane V: cosine over pool
	vecRanked := rankByCosine(qVec, pool)

	// Lane L: BM25 (only meaningful for text queries)
	var lexRanked []string
	if in.Text != "" {
		for _, r := range e.lexIndex.Search(in.Text, len(pool)) {
			lexRanked = append(lexRanked, r.MemoryID)
		}
	}

	fused := fusion.RRF([][]string{vecRanked, lexRanked}, e.cfg.RRFK, topK)

	byID := make(map[string]storage.Memory, len(pool))
	for _, m := range pool {
		byID[m.MemoryID] = m
	}
	hits := make([]QueryHit, 0, len(fused))
	for _, f := range fused {
		m, ok := byID[f.MemoryID]
		if !ok {
			continue
		}
		hits = append(hits, QueryHit{
			MemoryID: m.MemoryID, SourceID: m.SourceID, Content: m.Content,
			Metadata: m.Metadata, Score: f.Score, ClusterID: m.ClusterID,
		})
	}
	return hits, nil
}

// EmbedDim returns the configured embedding dimension.
func (e *Engine) EmbedDim() int { return e.embedDim }

// Delete removes all chunks for sourceID from storage and in-memory indexes.
// Returns nil if the source did not exist.
func (e *Engine) Delete(sourceID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	old, err := e.store.GetBySourceID(sourceID)
	if err != nil {
		return err
	}
	if len(old) == 0 {
		return nil // nothing to delete
	}

	// track cluster membership before deletion
	clusterDelta := map[int64]int{}
	for _, m := range old {
		e.lexIndex.Remove(m.MemoryID)
		clusterDelta[m.ClusterID]++
	}

	// remove from storage
	if err := e.store.DeleteSource(sourceID); err != nil {
		// re-add lexIndex entries that were already removed
		for _, m := range old {
			e.lexIndex.Add(m.MemoryID, m.Content)
		}
		return err
	}

	// update cluster counts and delete empty clusters
	for cid, n := range clusterDelta {
		e.clusters.Decrement(cid, n)
		if e.clusters.MemberCount(cid) == 0 {
			_ = e.store.DeleteCluster(cid)
		}
	}
	return nil
}

// --- helpers ---

func rankByCosine(q []float32, pool []storage.Memory) []string {
	scored := make([]scoredMem, 0, len(pool))
	for _, m := range pool {
		scored = append(scored, scoredMem{m.MemoryID, dot(q, m.Vector)})
	}
	sortSc(scored)
	out := make([]string, len(scored))
	for i := range scored {
		out[i] = scored[i].id
	}
	return out
}

type scoredMem struct {
	id  string
	sim float64
}

func sortSc(s []scoredMem) {
	slices.SortFunc(s, func(a, b scoredMem) int {
		if b.sim != a.sim {
			if b.sim > a.sim {
				return 1
			}
			return -1
		}
		return strings.Compare(a.id, b.id)
	})
}

func dot(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var d float64
	for i := 0; i < n; i++ {
		d += float64(a[i]) * float64(b[i])
	}
	return d
}

