package config

import (
	"testing"
)

func TestConfigDefaults(t *testing.T) { // P1-017
	t.Setenv("HUSK_DB_PATH", "")
	t.Setenv("HUSK_PORT", "")
	t.Setenv("HUSK_THETA", "")
	t.Setenv("HUSK_EMBED_DIM", "")
	t.Setenv("HUSK_TOP_N_CLUSTERS", "")
	t.Setenv("HUSK_FLAT_THRESHOLD", "")
	c := Load()
	if c.DBPath == "" {
		t.Error("DBPath should have default")
	}
	if c.Port == 0 {
		t.Error("Port should have default")
	}
	if c.Theta <= 0 || c.Theta >= 1 {
		t.Errorf("Theta out of range: %f", c.Theta)
	}
	if c.EmbedDim <= 0 {
		t.Errorf("EmbedDim invalid: %d", c.EmbedDim)
	}
	if c.TopNClusters <= 0 {
		t.Errorf("TopNClusters invalid: %d", c.TopNClusters)
	}
	if c.FlatThreshold <= 0 {
		t.Errorf("FlatThreshold invalid: %d", c.FlatThreshold)
	}
}

func TestConfigFromEnv(t *testing.T) { // P1-016
	t.Setenv("HUSK_DB_PATH", "/tmp/test.db")
	t.Setenv("HUSK_PORT", "9090")
	t.Setenv("HUSK_THETA", "0.42")
	t.Setenv("HUSK_EMBED_DIM", "128")
	t.Setenv("HUSK_TOP_N_CLUSTERS", "4")
	t.Setenv("HUSK_FLAT_THRESHOLD", "500")
	c := Load()
	if c.DBPath != "/tmp/test.db" {
		t.Errorf("DBPath: got %q", c.DBPath)
	}
	if c.Port != 9090 {
		t.Errorf("Port: got %d", c.Port)
	}
	if c.Theta != 0.42 {
		t.Errorf("Theta: got %f", c.Theta)
	}
	if c.EmbedDim != 128 {
		t.Errorf("EmbedDim: got %d", c.EmbedDim)
	}
	if c.TopNClusters != 4 {
		t.Errorf("TopNClusters: got %d", c.TopNClusters)
	}
	if c.FlatThreshold != 500 {
		t.Errorf("FlatThreshold: got %d", c.FlatThreshold)
	}
}

func TestConfigBadEnvFallsBack(t *testing.T) {
	t.Setenv("HUSK_PORT", "notanumber")
	t.Setenv("HUSK_THETA", "banana")
	c := Load()
	// Should fall back to defaults, not panic
	if c.Port == 0 {
		t.Error("Port should fallback to default on bad value")
	}
	if c.Theta <= 0 {
		t.Error("Theta should fallback to default on bad value")
	}
}
