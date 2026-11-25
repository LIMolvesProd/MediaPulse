package generate

import (
	"fmt"
	"time"

	"mediapulse/tools/scripts/seed/internal/dataset"
)

const publishedAt = "2026-11-24T09:00:00Z"

type Options struct {
	Name        string
	Preset      string
	Paged       int
	Cursor      int
	Webhook     int
	WorkspaceID int
	BaseTime    time.Time
}

func Run(opts Options) (dataset.File, dataset.Expected, error) {
	if opts.WorkspaceID < 1 {
		opts.WorkspaceID = 1
	}
	if opts.Name == "" {
		opts.Name = opts.Preset
	}
	if opts.Name == "" {
		opts.Name = "custom"
	}

	var file dataset.File
	var err error
	switch opts.Preset {
	case "", "custom":
		file, err = custom(opts)
	case "default":
		file = defaultSeed(opts.Name)
	case "control":
		file = controlSeed(opts.Name)
	case "tiny":
		file, err = sized(opts.Name, 25, 3, 1)
	case "medium":
		file, err = sized(opts.Name, 10_000, 1_000, 100)
	case "large":
		file, err = sized(opts.Name, 100_000, 10_000, 1_000)
	default:
		return dataset.File{}, dataset.Expected{}, fmt.Errorf("unknown preset %q (default|control|tiny|medium|large|custom)", opts.Preset)
	}
	if err != nil {
		return dataset.File{}, dataset.Expected{}, err
	}
	return file, file.Expected(opts.WorkspaceID), nil
}

func custom(opts Options) (dataset.File, error) {
	if opts.Paged < 0 || opts.Cursor < 0 || opts.Webhook < 0 {
		return dataset.File{}, fmt.Errorf("counts must be >= 0")
	}
	if opts.Paged+opts.Cursor+opts.Webhook == 0 {
		return dataset.File{}, fmt.Errorf("at least one source must have items")
	}
	return sized(opts.Name, opts.Paged, opts.Cursor, opts.Webhook)
}

func sized(name string, paged, cursor, webhook int) (dataset.File, error) {
	return dataset.File{
		Name:    name,
		Paged:   makeSeries("page", "paged item", paged),
		Cursor:  makeSeries("cursor", "cursor item", cursor),
		Webhook: makeSeries("webhook", "webhook item", webhook),
	}, nil
}

func makeSeries(idPrefix, textPrefix string, n int) []dataset.Publication {
	out := make([]dataset.Publication, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, dataset.Publication{
			ExternalID:  fmt.Sprintf("%s-%d", idPrefix, i),
			Version:     1,
			PublishedAt: publishedAt,
			Text:        fmt.Sprintf("%s %d", textPrefix, i),
		})
	}
	return out
}

// defaultSeed mirrors tools/simulator DefaultSeed for local ETL smoke tests.
func defaultSeed(name string) dataset.File {
	paged := makeSeries("page", "paged item", 24)
	paged = append(paged, dataset.Publication{
		ExternalID:  "post-42",
		Version:     2,
		PublishedAt: "2026-11-24T12:00:00+03:00",
		Text:        "Edited text",
	})
	return dataset.File{
		Name:  name,
		Paged: paged,
		Cursor: []dataset.Publication{
			{ExternalID: "post-42", Version: 1, PublishedAt: publishedAt, Text: "A different source"},
			{ExternalID: "cursor-2", Version: 1, PublishedAt: "2026-11-24T09:05:00Z", Text: "Cursor batch two"},
			{ExternalID: "cursor-3", Version: 1, PublishedAt: "2026-11-24T09:10:00Z", Text: "Cursor batch three"},
		},
		Webhook: []dataset.Publication{
			{ExternalID: "post-7", Version: 1, PublishedAt: publishedAt, Text: "A webhook delivery"},
		},
	}
}

// controlSeed is the final-state subset of contracts/examples/mention-scenarios.json.
func controlSeed(name string) dataset.File {
	return dataset.File{
		Name: name,
		Paged: []dataset.Publication{
			{ExternalID: "post-42", Version: 2, PublishedAt: "2026-11-24T12:00:00+03:00", Text: "Edited text"},
		},
		Cursor: []dataset.Publication{
			{ExternalID: "post-42", Version: 1, PublishedAt: publishedAt, Text: "A different source"},
		},
		Webhook: []dataset.Publication{
			{ExternalID: "post-7", Version: 1, PublishedAt: publishedAt, Text: "A webhook delivery"},
		},
	}
}
