package main

import (
	"flag"
	"fmt"
	"os"

	"mediapulse/tools/scripts/seed/internal/dataset"
	"mediapulse/tools/scripts/seed/internal/generate"
)

func main() {
	out := flag.String("out", "testdata/out", "output directory for dataset.json and expected.json")
	preset := flag.String("preset", "tiny", "preset: default|control|tiny|medium|large|custom")
	name := flag.String("name", "", "dataset name (defaults to preset)")
	paged := flag.Int("paged", 0, "paged source size (custom preset)")
	cursor := flag.Int("cursor", 0, "cursor source size (custom preset)")
	webhook := flag.Int("webhook", 0, "webhook source size (custom preset)")
	workspace := flag.Int("workspace", 1, "workspace_id written into expected.json")
	flag.Parse()

	file, expected, err := generate.Run(generate.Options{
		Name:        *name,
		Preset:      *preset,
		Paged:       *paged,
		Cursor:      *cursor,
		Webhook:     *webhook,
		WorkspaceID: *workspace,
	})
	if err != nil {
		fail(err)
	}
	if err := dataset.WriteBundle(*out, file, expected); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s (total_mentions=%d unique_keys=%d)\n", *out, expected.TotalMentions, expected.UniqueKeys)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "generate: %v\n", err)
	os.Exit(1)
}
