package sources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDatasetFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dataset.json")
	raw := `{
  "name": "unit",
  "paged": [{"external_id":"a","version":1,"published_at":"2026-11-24T09:00:00Z","text":"A"}],
  "cursor": [],
  "webhook": [{"external_id":"w","version":1,"published_at":"2026-11-24T09:00:00Z","text":"W"}]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	ds, err := LoadDatasetFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Paged) != 1 || len(ds.Webhook) != 1 || len(ds.Cursor) != 0 {
		t.Fatalf("dataset = %+v", ds)
	}
}

func TestLoadDatasetFile_empty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(path, []byte(`{"name":"x","paged":[],"cursor":[],"webhook":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDatasetFile(path); err == nil {
		t.Fatal("expected error")
	}
}
