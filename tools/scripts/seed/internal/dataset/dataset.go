package dataset

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Publication matches contracts/openapi/sources.yaml Publication schema.
type Publication struct {
	ExternalID  string `json:"external_id"`
	Version     int64  `json:"version"`
	PublishedAt string `json:"published_at"`
	Text        string `json:"text"`
}

// File is the simulator seed payload (SEED_PATH).
type File struct {
	Name    string        `json:"name"`
	Paged   []Publication `json:"paged"`
	Cursor  []Publication `json:"cursor"`
	Webhook []Publication `json:"webhook"`
}

// Expected is the control summary for reconcile after ETL (task 2.8).
// Shape of BySource matches Platform report snapshots.
type Expected struct {
	Name          string         `json:"name"`
	WorkspaceID   int            `json:"workspace_id"`
	TotalMentions int            `json:"total_mentions"`
	UniqueKeys    int            `json:"unique_keys"`
	BySource      map[string]int `json:"by_source"`
}

// Actual is what verify compares against Expected.
type Actual struct {
	TotalMentions int            `json:"total_mentions"`
	UniqueKeys    int            `json:"unique_keys"`
	BySource      map[string]int `json:"by_source"`
}

func (f File) Expected(workspaceID int) Expected {
	bySource := map[string]int{
		"paged":   len(f.Paged),
		"cursor":  len(f.Cursor),
		"webhook": len(f.Webhook),
	}
	// Drop empty sources so report-style maps stay compact.
	for key, count := range bySource {
		if count == 0 {
			delete(bySource, key)
		}
	}
	unique := uniqueKeyCount(f)
	total := len(f.Paged) + len(f.Cursor) + len(f.Webhook)
	return Expected{
		Name:          f.Name,
		WorkspaceID:   workspaceID,
		TotalMentions: total,
		UniqueKeys:    unique,
		BySource:      bySource,
	}
}

func uniqueKeyCount(f File) int {
	seen := make(map[string]struct{}, len(f.Paged)+len(f.Cursor)+len(f.Webhook))
	add := func(source string, items []Publication) {
		for _, item := range items {
			seen[source+"\x00"+item.ExternalID] = struct{}{}
		}
	}
	add("paged", f.Paged)
	add("cursor", f.Cursor)
	add("webhook", f.Webhook)
	return len(seen)
}

func WriteBundle(dir string, file File, expected Expected) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "dataset.json"), file); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, "expected.json"), expected)
}

func ReadFile(path string) (File, error) {
	var out File
	if err := readJSON(path, &out); err != nil {
		return File{}, err
	}
	return out, nil
}

func ReadExpected(path string) (Expected, error) {
	var out Expected
	if err := readJSON(path, &out); err != nil {
		return Expected{}, err
	}
	return out, nil
}

func ReadActual(path string) (Actual, error) {
	var out Actual
	if err := readJSON(path, &out); err != nil {
		return Actual{}, err
	}
	return out, nil
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func readJSON(path string, dest any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// SortedBySourceKeys returns source keys in stable order for diffs.
func SortedBySourceKeys(bySource map[string]int) []string {
	keys := make([]string, 0, len(bySource))
	for key := range bySource {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
