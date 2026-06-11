# Husk-RAG: Core Engine & Database Specification
Repository: github.com/mcpe500/husk-rag.git

## 1. Executive Summary
Husk-RAG is a **single-binary, dependency-free** retrieval engine that acts as the
long-term memory bank for the upstream Husk-CLI proxy. It bundles its own embedding
logic, storage, chunker, and search inside one executable — no Python, no model
download, no external database server. It is explicitly decoupled from any Large
Language Model: it neither generates text nor calls inference endpoints. It only
ingests data and returns relevant context payloads on demand.

Design north star: **super light + fast + standalone**. The binary should start in
tens of milliseconds, hold a small RAM footprint, and embed all weights/tables it
needs (target embedded-asset budget ≈ 1 MB) directly in the executable.

## 2. Architectural Boundaries (hard constraints)
- **Zero LLM Execution**: no text generation, no inference endpoint calls.
- **State Agnosticism**: stateless. No ReAct/agent state. Only `ingest` and `query`.
- **Format Strictness**: rigid JSON in / JSON out, schema-validated.
- **Self-Contained**: one binary + one `.db` file. Auto-creates schema on first run.
  No CGO requirement (pure-Go SQLite) so cross-compile to ARM/Termux/WSL2/VPS is trivial.

## 3. Implementation Stack
| Concern | Choice | Reason |
| :--- | :--- | :--- |
| Language | **Go** | Single static binary, ~10s compile on ARM/Termux, low memory, trivial cross-compile. |
| Storage | **SQLite (WAL mode)** via `modernc.org/sqlite` (pure Go, no CGO) | Zero-dependency, concurrent reads, one-file backup. |
| Vector store | **BLOB columns + in-app distance** (no sqlite-vss) | Avoids fragile native extension; full control over fusion math. |
| Transport | `net/http` stdlib REST daemon OR stdin/stdout CLI mode | Light, no framework. |
| Tests | `go test` + `testify` | Built-in, fast TDD loop. |

> Pocketbase is explicitly rejected: it is a full CMS/auth server, far too heavy for a
> "super light" memory engine.

## 4. Embedding Strategy — Multi-Lane Hybrid Retrieval (corrected)
The engine does **not** use one heavy transformer, and it does **not** naively
concatenate heterogeneous signals into a single cosine vector (that is
mathematically meaningless — different scales and distributions). Instead it runs a
small number of **complementary retrieval lanes** and fuses their *rankings* with
Reciprocal Rank Fusion (RRF).

### 4.1 Lanes
- **Lane L — Lexical (BM25)**: inverted index over tokens. Exact keyword and
  code-identifier matching. Stored in SQLite. Tiny, instant, no learned weights.
- **Lane V — Vector (feature-hashed n-grams)**: a fixed-dimension dense vector built
  from hashed char-n-grams + word-n-grams, L2-normalized. Captures fuzzy / typo-tolerant
  similarity. Pure hashing → embedded code, no model file. Default dim: 256.
- **Lane V+ (OPTIONAL, pluggable)**: a quantized ONNX sentence model loaded only if a
  model file is present. Off by default. This is the honest path to *deep* semantic
  recall; the hashing lane alone is weaker on cross-vocabulary synonyms.

### 4.2 Fusion
Each lane returns its own ranked candidate list. Final score:

```
RRF(d) = Σ_lane  1 / (k + rank_lane(d))      # k = 60 (tunable)
```

Rationale: RRF combines rankings without needing the lanes to share scale or
dimensionality — the correct way to fuse lexical + vector signals.

### 4.3 What is NOT a retrieval lane
Token-density, entropy, and punctuation signatures are **type/structure features**.
They are used for `data_type` detection and clustering input, not as standalone
retrieval lanes (they are poor relevance signals on their own).

## 5. Dynamic Clustering (context isolation + fast routing)
To stop unrelated topics from polluting results as the store grows, ingested vectors
are organized by **online Leader-Follower clustering** (no fixed K, no full re-fit).

- On ingest: compute the Lane-V vector, find nearest cluster centroid (cosine).
  - distance ≤ θ (default 0.35) → join cluster; update centroid via running average.
  - distance > θ → spawn a new cluster; this vector becomes its first centroid.
- `data_type` (code / chat / document) is a **hard pre-filter** before centroid math.

### 5.1 Recall-safe routing (corrected)
Query does **not** search only the single nearest cluster (that drops relevant
neighbors). It searches the **top-N nearest clusters** (default N = 3), then does the
localized lane search within that union. For small databases (below a configurable
threshold, e.g. < 2,000 chunks) it falls back to a flat scan for maximum recall.

> V2: centroid drift / cluster split-and-merge when a cluster grows too heterogeneous.

## 6. Storage Schema (SQLite, WAL)
```sql
CREATE TABLE clusters (
    cluster_id      INTEGER PRIMARY KEY AUTOINCREMENT,
    centroid_vector BLOB    NOT NULL,   -- float32 array, Lane-V dim
    data_type       TEXT,               -- 'code' | 'chat' | 'document'
    member_count    INTEGER NOT NULL DEFAULT 0,
    updated_at      REAL    NOT NULL
);

CREATE TABLE memories (
    memory_id    TEXT    PRIMARY KEY,   -- ULID/UUID
    source_id    TEXT    NOT NULL,      -- caller-supplied grouping key
    chunk_index  INTEGER NOT NULL,
    cluster_id   INTEGER REFERENCES clusters(cluster_id),
    content      TEXT    NOT NULL,
    metadata     TEXT,                  -- JSON blob
    vector       BLOB    NOT NULL,      -- Lane-V float32 array
    created_at   REAL    NOT NULL,
    updated_at   REAL    NOT NULL,
    UNIQUE(source_id, chunk_index)
);
CREATE INDEX idx_mem_source  ON memories(source_id);
CREATE INDEX idx_mem_cluster ON memories(cluster_id);

-- Lane-L: BM25 lexical index
CREATE TABLE inverted_index (
    token       TEXT    NOT NULL,
    memory_id   TEXT    NOT NULL REFERENCES memories(memory_id),
    term_freq   INTEGER NOT NULL,
    PRIMARY KEY (token, memory_id)
);
CREATE TABLE corpus_stats (
    token       TEXT PRIMARY KEY,
    doc_freq    INTEGER NOT NULL
);
```
WAL mode: `PRAGMA journal_mode=WAL;` set at open. Re-ingest of an existing
`source_id` is an **upsert** wrapped in a single `BEGIN IMMEDIATE` transaction:
delete old chunks (and decrement index/centroid stats) → re-chunk → re-embed → insert.

## 7. Internal Pipeline
```
ingest:  content -> [Structural Chunker] -> [Lane-V embed + Lane-L tokenize]
                  -> [Cluster Manager: route/spawn] -> [SQLite WAL write]
query:   text|vector -> [Lane-V embed if text] -> [Top-N cluster routing]
                     -> [Lane-L BM25 + Lane-V cosine, localized]
                     -> [RRF fusion] -> [top_k JSON]
```

### 7.1 Structural-Aware Chunker
Splits on structural boundaries first (blank lines `\n\n`, markdown headers `#`,
fenced code blocks ```` ``` ````) before falling back to a max-size window with
overlap. Never splits inside a fenced code block. Emits sequential `chunk_index`.

## 8. Core API (CLI Interface)
Runs as a silent background daemon over local HTTP, and/or as a one-shot CLI for
scripting. Responses are strict JSON.

### [POST] /api/v1/ingest
```json
{ "source_id": "unique_string", "content": "raw_markdown_or_code",
  "metadata": { "type": "document" } }
```
→ `201` `{ "status": "ok", "source_id": "...", "chunks": N, "cluster_ids": [..] }`

### [POST] /api/v1/query
```json
{ "query_vector": [/* optional */], "text": "raw query (if no vector)",
  "top_k": 5, "data_type": "code" }
```
- Exactly one of `query_vector` or `text` (both present → `422`).
- → `200` array of `{ memory_id, source_id, content, metadata, score, cluster_id }`,
  ranked by RRF, ready for the CLI's 16k sliding-context injection.

### [GET] /health → `200 {"status":"ok"}` (daemon liveness)

CLI equivalents: `husk-rag ingest --source-id X --content '...'`,
`husk-rag query --text '...' --top-k 5` (JSON to stdout).

## 9. Performance Targets
- Embed (Lane-V hashing): < 5 ms / KB.
- Query (≤ 10k chunks, clustered): < 50 ms p95; flat-scan fallback < 200 ms.
- Idle RAM: < 50 MB. Binary embedded-asset budget ≈ 1 MB.
- Cold start: < 100 ms.

## 10. Development Lifecycle (strict TDD)
Spiral model, test-first. Phases (red→green→refactor each):
1. Schema/JSON validation + config + `/health`.
2. Storage layer (insert/upsert/delete, WAL, BLOB float32 round-trip).
3. Structural chunker.
4. Lane-V embedder (dim, determinism, L2-norm, empty handling).
5. Lane-L BM25 (tokenize, df/tf, scoring).
6. Cluster manager (route/spawn at θ, centroid running-avg, top-N routing).
7. RRF fusion engine.
8. API integration (all 2xx/4xx paths, both query modes).
9. E2E pipeline (ingest→query relevance, upsert, concurrency, no shared state).
10. Daemon lifecycle + performance benchmarks.

**Target Environments**: silent background daemon, ARM/Termux + WSL2 + Ubuntu VPS.
