package reconcile

import (
	"fmt"
	"strings"

	"mediapulse/tools/scripts/seed/internal/dataset"
)

type Report struct {
	OK     bool
	Issues []string
}

func Compare(expected dataset.Expected, actual dataset.Actual) Report {
	var issues []string
	if actual.TotalMentions != expected.TotalMentions {
		issues = append(issues, fmt.Sprintf("total_mentions: want %d, got %d", expected.TotalMentions, actual.TotalMentions))
	}
	if actual.UniqueKeys != expected.UniqueKeys {
		issues = append(issues, fmt.Sprintf("unique_keys: want %d, got %d", expected.UniqueKeys, actual.UniqueKeys))
	}
	issues = append(issues, diffBySource(expected.BySource, actual.BySource)...)
	return Report{OK: len(issues) == 0, Issues: issues}
}

func FromDataset(file dataset.File) dataset.Actual {
	exp := file.Expected(1)
	return dataset.Actual{
		TotalMentions: exp.TotalMentions,
		UniqueKeys:    exp.UniqueKeys,
		BySource:      exp.BySource,
	}
}

func diffBySource(want, got map[string]int) []string {
	merged := map[string]int{}
	for key, count := range want {
		merged[key] = count
	}
	for key := range got {
		if _, ok := merged[key]; !ok {
			merged[key] = 0
		}
	}
	var issues []string
	for _, key := range dataset.SortedBySourceKeys(merged) {
		if want[key] != got[key] {
			issues = append(issues, fmt.Sprintf("by_source.%s: want %d, got %d", key, want[key], got[key]))
		}
	}
	return issues
}

func (r Report) Error() string {
	if r.OK {
		return ""
	}
	return "reconcile failed:\n  - " + strings.Join(r.Issues, "\n  - ")
}
