package config

import (
	"os"
	"path/filepath"
	"strconv"
)

// Config holds runtime settings, loaded from env with sane defaults.
type Config struct {
	DBPath        string
	Port          int
	Theta         float64 // cluster spawn distance threshold (cosine distance)
	EmbedDim      int     // Lane-V vector dimension
	TopNClusters  int     // clusters searched per query (recall-safe routing)
	FlatThreshold int     // below this chunk count, use flat scan
	RRFK          int     // RRF constant k
	ChunkMaxSize  int     // max chunk size in runes
	ChunkOverlap  int     // overlap between adjacent chunks in runes
}

func Load() Config {
	c := Config{
		DBPath:        envStr("HUSK_DB_PATH", defaultDBPath()),
		Port:          envInt("HUSK_PORT", 8080),
		Theta:         envFloat("HUSK_THETA", 0.35),
		EmbedDim:      envInt("HUSK_EMBED_DIM", 256),
		TopNClusters:  envInt("HUSK_TOP_N_CLUSTERS", 3),
		FlatThreshold: envInt("HUSK_FLAT_THRESHOLD", 2000),
		RRFK:          envInt("HUSK_RRF_K", 60),
		ChunkMaxSize:  envInt("HUSK_CHUNK_MAX_SIZE", 512),
		ChunkOverlap:  envInt("HUSK_CHUNK_OVERLAP", 64),
	}
	// Clamp config values to safe ranges.
	if c.Port < 1 || c.Port > 65535 {
		c.Port = 8080
	}
	if c.Theta <= 0 || c.Theta >= 2 {
		c.Theta = 0.35
	}
	if c.EmbedDim < 8 || c.EmbedDim > 4096 {
		c.EmbedDim = 256
	}
	if c.TopNClusters < 1 || c.TopNClusters > 100 {
		c.TopNClusters = 3
	}
	if c.FlatThreshold < 1 || c.FlatThreshold > 50000 {
		c.FlatThreshold = 2000
	}
	if c.RRFK < 1 || c.RRFK > 10000 {
		c.RRFK = 60
	}
	if c.ChunkMaxSize < 32 || c.ChunkMaxSize > 65536 {
		c.ChunkMaxSize = 512
	}
	if c.ChunkOverlap < 0 || c.ChunkOverlap >= c.ChunkMaxSize {
		c.ChunkOverlap = 64
	}
	return c
}

func defaultDBPath() string {
	if dir, err := os.Getwd(); err == nil {
		return filepath.Join(dir, "husk-rag.db")
	}
	return "husk-rag.db"
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}
