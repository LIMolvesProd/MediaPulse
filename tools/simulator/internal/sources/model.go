package sources

// Publication matches contracts/openapi/sources.yaml Publication schema.
type Publication struct {
	ExternalID  string `json:"external_id"`
	Version     int64  `json:"version"`
	PublishedAt string `json:"published_at"`
	Text        string `json:"text"`
}

type PageResponse struct {
	Items    []Publication `json:"items"`
	NextPage *int          `json:"next_page"`
}

type CursorResponse struct {
	Items      []Publication `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
