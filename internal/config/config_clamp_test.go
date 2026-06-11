package config

import "testing"

// TestConfigClampOutOfRange verifies that out-of-range env values are clamped
// to safe defaults rather than being passed through unchanged.
func TestConfigClampOutOfRange(t *testing.T) {
	t.Setenv("HUSK_PORT", "99999")          // > 65535 → clamp to 8080
	t.Setenv("HUSK_THETA", "5.0")           // > 2 → clamp to 0.35
	t.Setenv("HUSK_EMBED_DIM", "2")         // < 8 → clamp to 256
	t.Setenv("HUSK_TOP_N_CLUSTERS", "200")  // > 100 → clamp to 3
	t.Setenv("HUSK_FLAT_THRESHOLD", "0")    // < 1 → clamp to 2000
	t.Setenv("HUSK_RRF_K", "-1")            // < 1 → clamp to 60
	t.Setenv("HUSK_CHUNK_MAX_SIZE", "10")   // < 32 → clamp to 512

	c := Load()

	if c.Port != 8080 {
		t.Errorf("Port: expected 8080 for out-of-range input, got %d", c.Port)
	}
	if c.Theta != 0.35 {
		t.Errorf("Theta: expected 0.35 for out-of-range input, got %f", c.Theta)
	}
	if c.EmbedDim != 256 {
		t.Errorf("EmbedDim: expected 256 for out-of-range input, got %d", c.EmbedDim)
	}
	if c.TopNClusters != 3 {
		t.Errorf("TopNClusters: expected 3 for out-of-range input, got %d", c.TopNClusters)
	}
	if c.FlatThreshold != 2000 {
		t.Errorf("FlatThreshold: expected 2000 for out-of-range input, got %d", c.FlatThreshold)
	}
	if c.RRFK != 60 {
		t.Errorf("RRFK: expected 60 for out-of-range input, got %d", c.RRFK)
	}
	if c.ChunkMaxSize != 512 {
		t.Errorf("ChunkMaxSize: expected 512 for out-of-range input, got %d", c.ChunkMaxSize)
	}
}

// TestConfigClampBoundaryValues verifies that boundary values within range are
// accepted as-is (not clamped).
func TestConfigClampBoundaryValues(t *testing.T) {
	t.Setenv("HUSK_PORT", "1")               // min valid
	t.Setenv("HUSK_EMBED_DIM", "8")          // min valid
	t.Setenv("HUSK_FLAT_THRESHOLD", "50000") // max valid
	t.Setenv("HUSK_RRF_K", "10000")          // max valid

	c := Load()

	if c.Port != 1 {
		t.Errorf("Port boundary: expected 1, got %d", c.Port)
	}
	if c.EmbedDim != 8 {
		t.Errorf("EmbedDim boundary: expected 8, got %d", c.EmbedDim)
	}
	if c.FlatThreshold != 50000 {
		t.Errorf("FlatThreshold boundary: expected 50000, got %d", c.FlatThreshold)
	}
	if c.RRFK != 10000 {
		t.Errorf("RRFK boundary: expected 10000, got %d", c.RRFK)
	}
}
