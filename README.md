# Husk-RAG

Single-binary hybrid retrieval engine. Acts as the long-term memory bank for the Husk-CLI proxy.

- **Zero external dependencies**: one binary + one `.db` file
- **Multi-lane retrieval**: BM25 (lexical) + feature-hashed n-gram vectors, fused with RRF
- **Pure-Go SQLite** via `modernc.org/sqlite` — no CGO, cross-compiles to ARM/Termux/VPS

## Build

```sh
go build ./cmd/huskd
```

## Run

```sh
./huskd
```

## Environment Variables

| Variable              | Default         | Description                                         |
|-----------------------|-----------------|-----------------------------------------------------|
| `HUSK_DB_PATH`        | `./husk-rag.db` | SQLite database path                                |
| `HUSK_PORT`           | `8080`          | HTTP listen port (1–65535)                          |
| `HUSK_THETA`          | `0.35`          | Cluster spawn cosine-distance threshold (0–2)       |
| `HUSK_EMBED_DIM`      | `256`           | Lane-V vector dimension (8–4096)                    |
| `HUSK_TOP_N_CLUSTERS` | `3`             | Clusters searched per query (1–100)                 |
| `HUSK_FLAT_THRESHOLD` | `2000`          | Chunk count below which flat scan is used (1–50000) |
| `HUSK_RRF_K`          | `60`            | RRF fusion constant k (1–10000)                     |
| `HUSK_CHUNK_MAX_SIZE` | `512`           | Max chunk size in runes (32–65536)                  |
| `HUSK_CHUNK_OVERLAP`  | `64`            | Overlap between adjacent chunks in runes            |

## API

### POST /api/v1/ingest

```json
{
  "source_id": "doc1",
  "content": "The text to ingest",
  "metadata": {}
}
```

### POST /api/v1/query

```json
{
  "text": "search query",
  "top_k": 5
}
```

### DELETE /api/v1/source/:source_id

Remove all chunks for a source.

### GET /api/v1/health

Returns `{"status":"ok"}`.

## Test

```sh
go test ./... -count=1
```
