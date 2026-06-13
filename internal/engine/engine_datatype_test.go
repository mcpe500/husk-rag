package engine

import (
	"testing"
)

// Spec §4.3: when caller supplies no data_type, engine must auto-detect it
// from content using token-density/entropy/punctuation signatures.
func TestIngestAutoDetectsCode(t *testing.T) {
	e := newTestEngine(t)
	code := "func main() {\n\tfmt.Println(\"hello world\")\n\tfor i := 0; i < 10; i++ {\n\t\t_ = i\n\t}\n}"
	res, err := e.Ingest("code-src", code, nil, "") // empty dataType → auto-detect
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if len(res.ClusterIDs) == 0 {
		t.Fatal("no cluster assigned")
	}
	// Verify the auto-detected type persisted by querying the cluster row.
	info, ok := e.clusters.Get(res.ClusterIDs[0])
	if !ok {
		t.Fatal("cluster not found")
	}
	if info.DataType != "code" {
		t.Errorf("auto-detect: dataType=%q want code", info.DataType)
	}
}

func TestIngestAutoDetectsDocument(t *testing.T) {
	e := newTestEngine(t)
	doc := "The system architecture consists of three primary components that work together to provide reliable service delivery across distributed environments. This document outlines the operational characteristics and integration patterns."
	res, err := e.Ingest("doc-src", doc, nil, "")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	info, ok := e.clusters.Get(res.ClusterIDs[0])
	if !ok {
		t.Fatal("cluster not found")
	}
	if info.DataType != "document" {
		t.Errorf("auto-detect: dataType=%q want document", info.DataType)
	}
}

func TestIngestAutoDetectsChat(t *testing.T) {
	e := newTestEngine(t)
	chat := "hey how are you? i'm good thanks lol"
	res, err := e.Ingest("chat-src", chat, nil, "")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	info, ok := e.clusters.Get(res.ClusterIDs[0])
	if !ok {
		t.Fatal("cluster not found")
	}
	if info.DataType != "chat" {
		t.Errorf("auto-detect: dataType=%q want chat", info.DataType)
	}
}

// Explicit dataType must override auto-detection.
func TestIngestExplicitDataTypeOverridesAutoDetect(t *testing.T) {
	e := newTestEngine(t)
	code := "func main() { return }"
	// Caller explicitly says "document" even though content looks like code.
	res, err := e.Ingest("override-src", code, nil, "document")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	info, ok := e.clusters.Get(res.ClusterIDs[0])
	if !ok {
		t.Fatal("cluster not found")
	}
	if info.DataType != "document" {
		t.Errorf("explicit override ignored: dataType=%q want document", info.DataType)
	}
}
