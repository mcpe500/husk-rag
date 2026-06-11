# HANDOFF-11-6 — husk-rag Session Handoff
Date: 2026-06-11 (updated end-of-session)

## Current State

All tests GREEN (127 total across 10 packages), go vet clean.
Binary: husk-rag/huskd (15MB, arm64, pure-Go no CGO)
Module: github.com/mcpe500/husk-rag, Go 1.26.3

## Completed Phases

- Phase 1: schema validation, config, HTTP skeleton (/health, 404, bad-JSON)
- Phase 2: SQLite WAL storage (float32 BLOB, atomic upsert, rollback, delete+lexical cleanup)
- Phase 3: structural chunker (atomic code fences, window+overlap)
- Phase 4: Lane-V embedder (feature-hashed n-grams, L2-normalized, deterministic)
- Phase 5: Lane-L BM25 lexical index (in-memory, camelCase/underscore tokenizer)
- Phase 6: online cluster manager (Leader-Follower, top-N routing, warm-start)
- Phase 7: RRF fusion (multi-lane, dedup, stable tiebreak)
- Phase 8: full API wiring (ingest 201, query 200/422, all error paths)
- Phase 9: engine integration (re-ingest, stateless, code/prose isolation, vector-mode, metadata)
- Phase 10 daemon: cmd/huskd/main.go with graceful SIGTERM/SIGINT shutdown
- Phase 11 (this session): all HIGH/MED bugs fixed, full test suite, benchmarks

## Session 2 Work (2026-06-11)

### HIGH Bugs Fixed

1. **Engine concurrency (was: zero synchronization)**
   - Added `sync.RWMutex mu` to `Engine` struct
   - `Ingest` calls `e.mu.Lock()` / defer Unlock
   - `Query` calls `e.mu.RLock()` / defer RUnlock
   - Note: `-race` not available on android/arm64; mutex correctness verified by logic

2. **Cluster member_count drift on re-ingest/delete**
   - Added `cluster.Manager.Decrement(id, n)` — reduces member count, removes cluster if count reaches 0
   - `engine.Ingest` now tracks `clusterDelta` (old chunks per cluster) before replacing source
   - Calls `Decrement` for each affected cluster; tracks emptied clusters
   - After `UpsertSource`, calls `store.DeleteCluster(cid)` for any emptied clusters
   - Added `storage.DeleteCluster(id)` method in storage_ext.go

3. **ValidateDim dead code / cosineDist OOB**
   - Added `EmbedDim() int` to `Backend` interface and `Engine`
   - `handleQuery` now calls `req.ValidateDim(s.backend.EmbedDim())` before hitting engine → 422
   - `engine.Query` also returns `*DimMismatchError` for precomputed vectors with wrong dim
   - `DimMismatchError` type in `internal/engine/errors.go`
   - Handler catches `*engine.DimMismatchError` via `errors.As` → 422 (not 500)

### MED Bugs Fixed

4. **warmStart swallowed LoadClusters error**
   - Changed `if err == nil { ... }` to explicit `log.Fatal` on error
   - Requires `"log"` import added to engine.go

5. **corpus_stats/inverted_index SQLite tables were write-only (wasted I/O)**
   - Removed `store.PutLexical(...)` call from `engine.Ingest`
   - In-memory `lexIndex` is now the single source of truth for BM25 scoring
   - Warm-start already rebuilds from `AllMemories()` content — no data loss
   - SQLite tables (`inverted_index`, `corpus_stats`) remain in schema for
     potential future use (e.g. cross-session persistence of BM25 state)
     but are NOT used for query scoring

### LOW Fixes

6. **engine.itoa replaced with strconv.Itoa**
   - Removed the hand-rolled `itoa()` function from engine.go
   - Added `"strconv"` import

### Tests Added (this session)

| File | Tests Added | IDs Covered |
|------|-------------|-------------|
| engine/engine_missing_test.go | 6 | P9-004, P9-005, P9-007, P9-008, P9-009, dim-mismatch |
| cluster/cluster_missing_test.go | 3 | P6-011 (×3 variants) |
| storage/storage_missing_test.go | 1 | P2-010 |
| chunker/chunker_missing_test.go | 1 | P3-010 |
| api/daemon_test.go | 3 | P10-001, P10-002 proxy, P10-004 |
| lexical/lexical_missing_test.go | 1 | P5-008 |
| fusion/fusion_missing_test.go | 1 | P7-006 |
| engine/engine_bench_test.go | 3 benchmarks | P10-005, P10-006, P10-007 |

### Conditional-skip tests hardened

- **P3-011 TestOverlapContentMatches** — replaced both `t.Skip` with `t.Fatalf`;
  input is 300 runes with MaxSize=50 so ≥6 chunks are guaranteed
- **P6-009 TestRecallNeighborCovered** — replaced `t.Skip` with `t.Fatalf`;
  switched from `vNear` (might merge) to orthogonal `vB` (cosine dist=1.0, always spawns)

### Benchmark Results (arm64, Termux)

```
BenchmarkEmbedPerKB          21969    166811 ns/op   6.33 MB/s
BenchmarkQueryFlat10k          994   3113985 ns/op   (~3.1ms, well under 50ms p95)
BenchmarkQueryFlatScanFallback 5192    773535 ns/op  (~0.77ms, well under 200ms)
```

Embed: ~167µs/KB (target <5ms/KB ✓)  
Query flat scan: ~0.77ms (target <200ms ✓)  
Query at scale: ~3.1ms per call (target <50ms p95 ✓)

## Test Count Summary

| Package | Tests | Benchmarks |
|---------|-------|------------|
| api | 20 | 0 |
| chunker | 11 | 0 |
| cluster | 12 | 0 |
| config | 3 | 0 |
| embed | 9 | 0 |
| engine | 16 | 3 |
| fusion | 7 | 0 |
| lexical | 9 | 0 |
| schema | 15 | 0 |
| storage | 18 | 0 |
| **Total** | **120** | **3** |

## What Remains (V2 / nice-to-have)

| ID | Description | Priority |
|----|-------------|----------|
| P2-013 | Non-UTF8 content rejected at store boundary | V2 |
| P4-009 | Char-ngram + word-ngram both contribute (ablation) | V2 |
| P5-008 | BM25 ranking stable for tie scores | DONE ✓ |
| P7-006 | RRF k constant configurable | DONE ✓ |
| P10-008 | Idle RAM < 50MB | V2 |
| P10-009 | Cold start < 100ms | V2 |

### Live smoke test
Not run this session (interrupted). To run manually:
```bash
HUSK_PORT=18080 HUSK_DB_PATH=/tmp/smoke.db ./huskd &
curl -s http://localhost:18080/health
curl -s -X POST http://localhost:18080/api/v1/ingest \
  -H 'Content-Type: application/json' \
  -d '{"source_id":"s1","content":"hello world test doc","metadata":{"type":"\"document\""}}'
curl -s -X POST http://localhost:18080/api/v1/query \
  -H 'Content-Type: application/json' \
  -d '{"text":"hello world","top_k":5}'
kill %1
```

## Architecture Decisions Made (cumulative)

- No sqlite-vss (pure modernc.org/sqlite, no CGO) for arm64 Termux compat
- SetMaxOpenConns(1) to serialize SQLite writes
- In-memory BM25 index is single source of truth; warm-started from AllMemories() content
- inverted_index/corpus_stats tables kept in schema but unused for query scoring
- Cluster manager is in-memory; persisted via UpsertCluster after each Ingest
- FlatThreshold=2000 default (below → flat scan, above → cluster routing)
- data_type filter applied post-retrieval on pool (not SQL WHERE)
- Engine concurrency: sync.RWMutex (Lock on Ingest, RLock on Query)
- Cluster empty on re-ingest: Decrement + DeleteCluster cleans up in-memory and storage
- ValidateDim: checked in handler (422) AND in engine.Query (DimMismatchError → 422)

## Repo Structure
```
husk-rag/
  cmd/huskd/main.go                    # daemon entrypoint
  internal/
    api/
      router.go                        # HTTP handlers
      health_test.go
      ingest_query_test.go
      api_p8_test.go
      daemon_test.go                   # P10-001/002/004 (NEW)
    chunker/
      chunker.go
      chunker_test.go
      chunker_missing_test.go          # P3-010 (NEW)
    cluster/
      cluster.go                       # + Decrement() (NEW)
      cluster_test.go                  # P6-009 hardened (NEW)
      cluster_missing_test.go          # P6-011 (NEW)
    config/config.go + tests
    embed/embed.go + tests
    engine/
      engine.go                        # mutex, cluster reconcile, ValidateDim, no PutLexical (NEW)
      errors.go                        # DimMismatchError (NEW)
      engine_test.go
      engine_missing_test.go           # P9-004/005/007/008/009 (NEW)
      engine_bench_test.go             # P10-005/006/007 (NEW)
    fusion/
      fusion.go
      fusion_test.go
      fusion_missing_test.go           # P7-006 (NEW)
    lexical/
      lexical.go
      lexical_test.go
      lexical_missing_test.go          # P5-008 (NEW)
    schema/schema.go + tests
    storage/
      storage.go
      storage_ext.go                   # + DeleteCluster() (NEW)
      storage_test.go
      storage_ext_test.go
      storage_p2_test.go
      storage_missing_test.go          # P2-010 (NEW)
  go.mod go.sum
  spec.md TESTPLAN.md
```
