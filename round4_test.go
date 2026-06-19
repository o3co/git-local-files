package main

import (
	"os"
	"path/filepath"
	"testing"
)

// containedWrite must be self-sufficient: it rejects a traversal/absolute rel on
// its own, not relying on upstream validation, so its containment contract holds
// regardless of caller.
func TestContainedWriteRejectsTraversalRel(t *testing.T) {
	anchor := t.TempDir()
	outside := filepath.Join(filepath.Dir(anchor), "glf-escapee")
	t.Cleanup(func() { os.Remove(outside) })

	if err := containedWrite(anchor, "../glf-escapee", []byte("X"), 0o600); err == nil {
		t.Error("containedWrite accepted a .. rel (escaped the anchor)")
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("containedWrite created a file outside the anchor")
	}

	// a legitimate nested rel still works
	if err := containedWrite(anchor, "sub/dir/file", []byte("Y"), 0o600); err != nil {
		t.Errorf("containedWrite rejected a legitimate nested rel: %v", err)
	}
}
