package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"mediapulse/tools/scripts/seed/internal/dataset"
	"mediapulse/tools/scripts/seed/internal/reconcile"
)

func main() {
	expectedPath := flag.String("expected", "", "path to expected.json (required)")
	datasetPath := flag.String("dataset", "", "optional dataset.json — self-check against expected")
	actualPath := flag.String("actual", "", "optional actual aggregates JSON from Platform")
	dsn := flag.String("dsn", "", "optional Platform Postgres DSN to load actual aggregates")
	workspace := flag.Int("workspace", 0, "workspace_id for --dsn (defaults to expected.workspace_id)")
	flag.Parse()

	if *expectedPath == "" {
		fail(fmt.Errorf("--expected is required"))
	}
	sources := 0
	if *datasetPath != "" {
		sources++
	}
	if *actualPath != "" {
		sources++
	}
	if *dsn != "" {
		sources++
	}
	if sources != 1 {
		fail(fmt.Errorf("provide exactly one of --dataset, --actual, or --dsn"))
	}

	expected, err := dataset.ReadExpected(*expectedPath)
	if err != nil {
		fail(err)
	}

	var actual dataset.Actual
	switch {
	case *datasetPath != "":
		file, err := dataset.ReadFile(*datasetPath)
		if err != nil {
			fail(err)
		}
		actual = reconcile.FromDataset(file)
	case *actualPath != "":
		actual, err = dataset.ReadActual(*actualPath)
		if err != nil {
			fail(err)
		}
	case *dsn != "":
		ws := *workspace
		if ws < 1 {
			ws = expected.WorkspaceID
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		actual, err = reconcile.FromPostgres(ctx, *dsn, ws)
		if err != nil {
			fail(err)
		}
	}

	report := reconcile.Compare(expected, actual)
	if !report.OK {
		fail(fmt.Errorf("%s", report.Error()))
	}
	fmt.Printf("ok: total_mentions=%d unique_keys=%d by_source=%v\n",
		actual.TotalMentions, actual.UniqueKeys, actual.BySource)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "verify: %v\n", err)
	os.Exit(1)
}
