# Husk-RAG: Core Engine & Database Specification
Repository: github.com/mcpe500/husk-rag.git

## 1. Executive Summary
Husk-RAG is a high-performance backend engine dedicated entirely to database management, document ingestion, and vector retrieval. Operating under a strict intentional minimalism aesthetic, it is explicitly decoupled from Large Language Model (LLM) interaction. Its singular function is to act as the memory system, serving accurate, high-speed context payloads to the upstream Husk-CLI proxy.

## 2. Architectural Boundaries
To maintain absolute system clarity and performance, the following boundary constraints are hardcoded into the RAG architecture:
- **Zero LLM Execution**: Husk-RAG contains no logic for text generation or inference endpoint calling.
- **State Agnosticism**: It does not track the CLI's ReAct agent state. It operates purely on stateless ingest and query commands.
- **Format Strictness**: Data input and output follow rigid, schema-defined JSON payloads.

## 3. Storage Layer & Infrastructure
The backend must optimize for rapid I/O to prevent blocking the upstream proxy. Two primary implementations are viable for development:

| Database Layer | Technical Advantages |
| :--- | :--- |
| **SQLite (WAL Mode)** | Zero-dependency, high-concurrency local storage. Optimal if the engine is built in Rust or Zig for bare-metal speed and maximum memory control. |
| **Pocketbase** | Provides highly accelerated MVP iteration. Embeds SQLite natively while offering out-of-the-box API routing, suitable if building the backend in Golang. |

## 4. Core API Specification (Internal CLI Interface)
Husk-RAG exposes lightweight endpoints over local networking, explicitly designed for low latency consumption by Husk-CLI.

### [POST] /api/v1/ingest
- **Description**: Processes raw files or strings into chunks, generates local embeddings, and writes to storage.
- **Payload**: 
  ```json
  { 
    "source_id": "unique_string", 
    "content": "raw_markdown_or_code", 
    "metadata": { "type": "document" } 
  }
  ```

### [POST] /api/v1/query
- **Description**: Executes L2/Cosine similarity vector search and retrieves top-K results.
- **Payload**: 
  ```json
  { 
    "query_vector": [...], // Or raw text if RAG handles embedding locally
    "top_k": 5 
  }
  ```
- **Response**: Array of chunked text and metadata ready for 16k Sliding Context injection.

## 5. Development Lifecycle
- **Engineering Cycle**: Development follows the Spiral Model, prioritizing database I/O stability and chunking algorithm accuracy in the first iteration before scaling to massive codebases.
- **Target Environments**: The engine is designed to run silently as a background daemon, fully compatible with WSL2 and standard Ubuntu VPS deployments.
