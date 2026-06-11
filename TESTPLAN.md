# Husk-RAG TEST PLAN (TDD Blueprint)

Strict test-first. Each phase: write failing tests (RED) → minimal code (GREEN) →
clean up (REFACTOR). A phase is "done" only when all its P0+P1 tests pass and the
package builds with zero warnings (`go vet ./...` clean).

Conventions:
- Go + `testify` (`require`/`assert`). Table-driven tests where sensible.
- Test DB: temp file per test (`t.TempDir()`), WAL on. No shared global state.
- Vector type: `[]float32`. Distance: cosine on L2-normalized vectors.
- IDs: ULID (time-sortable). Time: float64 unix seconds.
- Priorities: P0 = must pass to ship, P1 = important, P2 = nice-to-have / V2.

Legend: ID • category • what • input → expected • priority

---

## PHASE 1 — Schema / JSON Validation / Config / Health
Goal: request models validate strictly; daemon answers liveness; config loads.

- P1-001 • unit • IngestRequest valid payload parses • `{source_id,content,metadata}` → ok, no error • P0
- P1-002 • unit • IngestRequest missing source_id → validation error • P0
- P1-003 • unit • IngestRequest missing content → validation error • P0
- P1-004 • unit • IngestRequest empty/whitespace content → validation error • P0
- P1-005 • unit • IngestRequest metadata optional (absent) → ok, metadata=nil • P0
- P1-006 • unit • IngestRequest source_id over max len (e.g. 256) → error • P1
- P1-007 • unit • IngestRequest metadata not an object → error • P1
- P1-008 • unit • QueryRequest with text only → ok • P0
- P1-009 • unit • QueryRequest with query_vector only → ok • P0
- P1-010 • unit • QueryRequest with BOTH text and query_vector → error (422) • P0
- P1-011 • unit • QueryRequest with NEITHER → error (422) • P0
- P1-012 • unit • QueryRequest top_k absent → default (e.g. 5) • P1
- P1-013 • unit • QueryRequest top_k=0 / negative / non-int → error • P0
- P1-014 • unit • QueryRequest query_vector wrong dimension → error • P1
- P1-015 • unit • QueryRequest optional data_type filter parses • P1
- P1-016 • unit • Config reads env vars (db path, port, theta, dim, top_n_clusters) • P0
- P1-017 • unit • Config sane defaults when env unset • P0
- P1-018 • integ • GET /health → 200 {"status":"ok"} • P0
- P1-019 • integ • POST unknown route → 404 • P1
- P1-020 • integ • non-JSON body / bad content-type → 400 (or 415) • P1

## PHASE 2 — Storage Layer (SQLite WAL)
Goal: durable CRUD, upsert atomicity, float32 BLOB fidelity.

- P2-001 • unit • Open creates schema on fresh file (all tables/indexes) • P0
- P2-002 • unit • PRAGMA journal_mode is WAL after open • P0
- P2-003 • unit • Insert memory row with all fields → retrievable by memory_id • P0
- P2-004 • unit • float32 vector BLOB round-trip is bit-exact • P0
- P2-005 • unit • Get by source_id returns all chunks ordered by chunk_index • P0
- P2-006 • unit • UNIQUE(source_id,chunk_index) enforced (dup insert fails) • P0
- P2-007 • unit • Upsert: re-ingest same source_id replaces old chunks (no dup, count correct) • P0
- P2-008 • unit • Upsert wrapped in one tx: failure mid-way rolls back (no partial state) • P0
- P2-009 • unit • Delete by source_id removes memories + inverted_index entries + decrements corpus_stats • P0
- P2-010 • unit • Delete updates cluster member_count / removes empty cluster • P1
- P2-011 • unit • Concurrent writers (2 goroutines) don't corrupt; WAL allows reader during write • P1
- P2-012 • unit • Metadata JSON round-trip (nested object) lossless • P1
- P2-013 • unit • Non-UTF8 / invalid content rejected at store boundary • P2

## PHASE 3 — Structural-Aware Chunker
Goal: structure-respecting splits, no code-block mangling, sequential indices.

- P3-001 • unit • Short text (< max) → single chunk, index 0 • P0
- P3-002 • unit • Long prose → multiple chunks with overlap; indices 0..n sequential • P0
- P3-003 • unit • Empty string → zero chunks • P0
- P3-004 • unit • Whitespace-only → zero chunks • P0
- P3-005 • unit • Splits on blank line (\n\n) boundary • P0
- P3-006 • unit • Splits on markdown headers (#) • P1
- P3-007 • unit • Fenced code block ``` never split mid-block • P0
- P3-008 • unit • Paragraph larger than max → fallback window split with overlap • P0
- P3-009 • unit • Single very long word/no boundaries → hard window split • P1
- P3-010 • unit • Pure code input → chunks remain syntactically whole at fences • P1
- P3-011 • unit • Overlap region content matches between adjacent chunks • P1

## PHASE 4 — Lane-V Embedder (feature-hashed n-grams)
Goal: deterministic, normalized, fixed-dim dense vector with no model file.

- P4-001 • unit • Output length == configured dim (default 256) • P0
- P4-002 • unit • Same input → identical vector (determinism) • P0
- P4-003 • unit • Output is L2-normalized (‖v‖ ≈ 1.0) • P0
- P4-004 • unit • Different inputs → different vectors • P0
- P4-005 • unit • Empty string → zero vector (or defined sentinel), no panic • P0
- P4-006 • unit • Typo variant ("databse" vs "database") → high cosine sim • P1
- P4-007 • unit • Unrelated texts → low cosine sim • P1
- P4-008 • unit • Very long input handled (no overflow), bounded time • P1
- P4-009 • unit • Char-ngram + word-ngram both contribute (ablation sanity) • P2
- P4-010 • unit • Unicode/multilingual input does not panic • P1

## PHASE 5 — Lane-L Lexical (BM25)
Goal: correct inverted index + BM25 scoring for exact/keyword match.

- P5-001 • unit • Tokenizer lowercases + splits on non-alnum, keeps code identifiers • P0
- P5-002 • unit • Indexing populates inverted_index (tf) + corpus_stats (df) • P0
- P5-003 • unit • BM25 score higher for doc with more query-term matches • P0
- P5-004 • unit • Rare term (low df) weighted higher than common term • P1
- P5-005 • unit • Query with no matching tokens → empty result • P0
- P5-006 • unit • Exact code-identifier match retrievable (e.g. `getUserName`) • P1
- P5-007 • unit • df decremented correctly on delete (no stale stats) • P1
- P5-008 • unit • Ranking stable / deterministic for tie scores • P2

## PHASE 6 — Cluster Manager (Leader-Follower online clustering)
Goal: route-or-spawn at threshold, centroid update, recall-safe top-N routing.

- P6-001 • unit • First ingest into empty store → spawns cluster #1 as its centroid • P0
- P6-002 • unit • Vector within θ of centroid → joins that cluster • P0
- P6-003 • unit • Vector beyond θ of all centroids → spawns new cluster • P0
- P6-004 • unit • Centroid running-average shifts toward joined member • P0
- P6-005 • unit • member_count increments on join, set=1 on spawn • P1
- P6-006 • unit • data_type acts as hard pre-filter before centroid math • P1
- P6-007 • unit • Query routing returns top-N nearest clusters (N=3), not 1 • P0
- P6-008 • unit • Small DB (< flat_threshold) → flat scan path chosen • P0
- P6-009 • unit • Routing union covers a relevant chunk in a neighbor cluster (recall guard) • P0
- P6-010 • unit • θ configurable; changing θ changes spawn behavior • P1
- P6-011 • unit • Centroid recompute on member delete stays consistent • P1

## PHASE 7 — RRF Fusion Engine
Goal: correct rank fusion across lanes; scale-free combination.

- P7-001 • unit • RRF formula 1/(k+rank) computed correctly (k=60) • P0
- P7-002 • unit • Doc ranked high in BOTH lanes beats doc high in one • P0
- P7-003 • unit • Lane returning empty list contributes nothing (no crash) • P0
- P7-004 • unit • Final list deduplicated by memory_id, summed contributions • P0
- P7-005 • unit • top_k truncation applied after fusion • P0
- P7-006 • unit • k constant configurable • P2
- P7-007 • unit • Result ordering deterministic for equal RRF scores (stable tiebreak) • P1

## PHASE 8 — API Integration
Goal: full HTTP contract, all success + error paths, both query modes.

- P8-001 • integ • POST /ingest valid → 201, chunks>0, cluster_ids present • P0
- P8-002 • integ • POST /ingest duplicate source_id → upsert (no dup rows) • P0
- P8-003 • integ • POST /ingest malformed JSON → 400 • P0
- P8-004 • integ • POST /ingest missing source_id → 422 • P0
- P8-005 • integ • POST /ingest missing content → 422 • P0
- P8-006 • integ • POST /ingest empty content → 422 • P0
- P8-007 • integ • POST /query text mode → 200 with results • P0
- P8-008 • integ • POST /query query_vector mode → 200 with results • P0
- P8-009 • integ • POST /query both text+vector → 422 • P0
- P8-010 • integ • POST /query neither → 422 • P0
- P8-011 • integ • POST /query top_k respected (len ≤ top_k) • P0
- P8-012 • integ • POST /query empty DB → 200 with empty array (not error) • P0
- P8-013 • integ • POST /query top_k > stored → returns all available • P1
- P8-014 • integ • POST /query invalid top_k → 422 • P0
- P8-015 • integ • POST /query data_type filter restricts results • P1
- P8-016 • integ • Response shape matches schema (all fields present, score numeric) • P0
- P8-017 • integ • Wrong content-type → 415/400 • P1

## PHASE 9 — End-to-End Pipeline
Goal: real ingest→query relevance, isolation, concurrency, statelessness.

- P9-001 • e2e • Ingest 3 distinct docs → query returns the relevant one as top-1 • P0
- P9-002 • e2e • Ingest code + prose; query code term → code chunk ranks above prose ("bocor"/leak isolation) • P0
- P9-003 • e2e • Re-ingest same source_id with new content → old content no longer retrievable • P0
- P9-004 • e2e • Delete source_id → its chunks gone from results • P1
- P9-005 • e2e • Batch ingest 100 docs → query still correct + within latency target • P1
- P9-006 • e2e • Two consecutive queries share no state (stateless guarantee) • P0
- P9-007 • e2e • Concurrent ingests (N goroutines) → all chunks persisted, no corruption • P1
- P9-008 • e2e • Hybrid win: doc strong lexically + weak vector still surfaces via RRF • P1
- P9-009 • e2e • Typo query still retrieves via Lane-V • P1

## PHASE 10 — Daemon Lifecycle + Performance
Goal: runs headless, shuts down clean, meets perf budget.

- P10-001 • integ • Daemon starts, binds configured port, /health 200 • P0
- P10-002 • integ • SIGTERM → graceful shutdown (flush, close DB, exit 0) • P0
- P10-003 • integ • Runs with no console attached (no stdin dependency) • P1
- P10-004 • integ • DB file auto-created at configured path on first start • P0
- P10-005 • perf • Lane-V embed < 5 ms/KB (benchmark) • P1
- P10-006 • perf • Query p95 < 50 ms at ~10k clustered chunks • P1
- P10-007 • perf • Flat-scan fallback < 200 ms on small DB • P1
- P10-008 • perf • Idle RAM < 50 MB • P2
- P10-009 • perf • Cold start < 100 ms • P2

---

## Coverage Map (spec requirement → tests)
- Zero LLM execution → enforced by absence; no test calls any model. (static review)
- State agnosticism → P9-006.
- Format strictness (JSON) → P1-001..020, P8-*.
- SQLite WAL → P2-001/002.
- /ingest chunk+embed+store → P3-*, P4-*, P5-*, P2-*, P8-001..006.
- /query L2/cosine + top-K → P4-003, P6-007/009, P7-*, P8-007..016.
- Multi-lane + RRF (corrected) → P5-*, P4-*, P7-*, P9-008.
- Dynamic clustering + recall-safe routing → P6-*.
- Background daemon, WSL2/Termux/VPS → P10-001..004.
- High performance → P10-005..009.

## Totals
~120 test cases across 10 phases. P0 (ship-blocking) must all pass before any
"100% done" claim. P2 may defer to V2 (ONNX lane, cluster split/merge, RAM/coldstart
benchmarks) but must be tracked, not silently dropped.
