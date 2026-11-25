package reconcile

import (
	"testing"

	"mediapulse/tools/scripts/seed/internal/dataset"
)

func TestCompare_detectsMismatches(t *testing.T) {
	expected := dataset.Expected{
		TotalMentions: 3,
		UniqueKeys:    3,
		BySource:      map[string]int{"paged": 2, "cursor": 1},
	}
	actual := dataset.Actual{
		TotalMentions: 4,
		UniqueKeys:    3,
		BySource:      map[string]int{"paged": 2, "webhook": 1},
	}
	report := Compare(expected, actual)
	if report.OK {
		t.Fatal("expected failure")
	}
	if len(report.Issues) < 3 {
		t.Fatalf("issues = %#v", report.Issues)
	}
}

func TestCompare_ok(t *testing.T) {
	expected := dataset.Expected{
		TotalMentions: 2,
		UniqueKeys:    2,
		BySource:      map[string]int{"paged": 2},
	}
	actual := dataset.Actual{
		TotalMentions: 2,
		UniqueKeys:    2,
		BySource:      map[string]int{"paged": 2},
	}
	if report := Compare(expected, actual); !report.OK {
		t.Fatal(report.Error())
	}
}
