package sources

// DefaultSeed builds a fixed dataset for local ETL tests (task 2.2).
// Workspace assignment stays on Platform; simulator only returns Publication fields.
func DefaultSeed() Dataset {
	paged := make([]Publication, 0, 25)
	for i := 1; i <= 24; i++ {
		paged = append(paged, Publication{
			ExternalID:  formatID("page", i),
			Version:     1,
			PublishedAt: "2026-11-24T09:00:00Z",
			Text:        formatText("paged item", i),
		})
	}
	// Matches OpenAPI / control-set final paged publication.
	paged = append(paged, Publication{
		ExternalID:  "post-42",
		Version:     2,
		PublishedAt: "2026-11-24T12:00:00+03:00",
		Text:        "Edited text",
	})

	cursor := []Publication{
		{
			ExternalID:  "post-42",
			Version:     1,
			PublishedAt: "2026-11-24T09:00:00Z",
			Text:        "A different source",
		},
		{
			ExternalID:  "cursor-2",
			Version:     1,
			PublishedAt: "2026-11-24T09:05:00Z",
			Text:        "Cursor batch two",
		},
		{
			ExternalID:  "cursor-3",
			Version:     1,
			PublishedAt: "2026-11-24T09:10:00Z",
			Text:        "Cursor batch three",
		},
	}

	webhook := []Publication{
		{
			ExternalID:  "post-7",
			Version:     1,
			PublishedAt: "2026-11-24T09:00:00Z",
			Text:        "A webhook delivery",
		},
	}

	return Dataset{
		Paged:   paged,
		Cursor:  cursor,
		Webhook: webhook,
	}
}

func formatID(prefix string, n int) string {
	return prefix + "-" + itoa(n)
}

func formatText(prefix string, n int) string {
	return prefix + " " + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

type Dataset struct {
	Paged   []Publication
	Cursor  []Publication
	Webhook []Publication
}
