package sources

import (
	"encoding/json"
	"fmt"
	"os"
)

// FileDataset is the on-disk shape produced by tools/scripts/seed (task 2.8).
type FileDataset struct {
	Name    string        `json:"name"`
	Paged   []Publication `json:"paged"`
	Cursor  []Publication `json:"cursor"`
	Webhook []Publication `json:"webhook"`
}

func (d FileDataset) ToDataset() Dataset {
	return Dataset{
		Paged:   append([]Publication(nil), d.Paged...),
		Cursor:  append([]Publication(nil), d.Cursor...),
		Webhook: append([]Publication(nil), d.Webhook...),
	}
}

func LoadDatasetFile(path string) (Dataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, fmt.Errorf("read seed: %w", err)
	}
	var file FileDataset
	if err := json.Unmarshal(raw, &file); err != nil {
		return Dataset{}, fmt.Errorf("parse seed: %w", err)
	}
	if len(file.Paged) == 0 && len(file.Cursor) == 0 && len(file.Webhook) == 0 {
		return Dataset{}, fmt.Errorf("seed file is empty")
	}
	return file.ToDataset(), nil
}
