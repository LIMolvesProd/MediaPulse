package generate

import (
	"testing"

	"mediapulse/tools/scripts/seed/internal/reconcile"
)

func TestPresetDefault_matchesExpectedCounts(t *testing.T) {
	file, expected, err := Run(Options{Preset: "default", WorkspaceID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if expected.TotalMentions != 29 {
		t.Fatalf("total = %d, want 29", expected.TotalMentions)
	}
	if expected.UniqueKeys != 29 {
		t.Fatalf("unique = %d, want 29", expected.UniqueKeys)
	}
	if expected.BySource["paged"] != 25 || expected.BySource["cursor"] != 3 || expected.BySource["webhook"] != 1 {
		t.Fatalf("by_source = %#v", expected.BySource)
	}
	report := reconcile.Compare(expected, reconcile.FromDataset(file))
	if !report.OK {
		t.Fatal(report.Error())
	}
}

func TestPresetControl(t *testing.T) {
	file, expected, err := Run(Options{Preset: "control"})
	if err != nil {
		t.Fatal(err)
	}
	if expected.TotalMentions != 3 || expected.UniqueKeys != 3 {
		t.Fatalf("expected=%+v", expected)
	}
	// Same external_id across sources still yields distinct keys.
	ids := map[string]int{}
	for _, item := range file.Paged {
		ids["paged:"+item.ExternalID]++
	}
	for _, item := range file.Cursor {
		ids["cursor:"+item.ExternalID]++
	}
	if ids["paged:post-42"] != 1 || ids["cursor:post-42"] != 1 {
		t.Fatalf("control ids = %#v", ids)
	}
}

func TestCustomSizes(t *testing.T) {
	file, expected, err := Run(Options{Preset: "custom", Name: "demo", Paged: 10, Cursor: 2, Webhook: 1})
	if err != nil {
		t.Fatal(err)
	}
	if file.Name != "demo" || expected.TotalMentions != 13 || expected.UniqueKeys != 13 {
		t.Fatalf("file=%+v expected=%+v", file, expected)
	}
}

func TestRejectEmptyCustom(t *testing.T) {
	if _, _, err := Run(Options{Preset: "custom"}); err == nil {
		t.Fatal("expected error")
	}
}
