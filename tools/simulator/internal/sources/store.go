package sources

import (
	"fmt"
	"strconv"
)

type Store struct {
	data Dataset
}

func NewStore(data Dataset) *Store {
	return &Store{data: data}
}

func (s *Store) Page(page, limit int) (PageResponse, error) {
	if page < 1 {
		return PageResponse{}, fmt.Errorf("page must be >= 1")
	}
	if limit < 1 || limit > 100 {
		return PageResponse{}, fmt.Errorf("limit must be between 1 and 100")
	}

	start := (page - 1) * limit
	if start >= len(s.data.Paged) {
		return PageResponse{Items: []Publication{}, NextPage: nil}, nil
	}
	end := start + limit
	if end > len(s.data.Paged) {
		end = len(s.data.Paged)
	}
	items := append([]Publication(nil), s.data.Paged[start:end]...)

	var next *int
	if end < len(s.data.Paged) {
		n := page + 1
		next = &n
	}
	return PageResponse{Items: items, NextPage: next}, nil
}

func (s *Store) Cursor(cursor string, limit int) (CursorResponse, error) {
	if limit < 1 || limit > 100 {
		return CursorResponse{}, fmt.Errorf("limit must be between 1 and 100")
	}

	start := 0
	if cursor != "" {
		idx, err := decodeCursor(cursor)
		if err != nil {
			return CursorResponse{}, fmt.Errorf("invalid cursor")
		}
		start = idx
	}
	if start < 0 || start > len(s.data.Cursor) {
		return CursorResponse{}, fmt.Errorf("invalid cursor")
	}
	if start == len(s.data.Cursor) {
		return CursorResponse{Items: []Publication{}, NextCursor: nil}, nil
	}

	end := start + limit
	if end > len(s.data.Cursor) {
		end = len(s.data.Cursor)
	}
	items := append([]Publication(nil), s.data.Cursor[start:end]...)

	var next *string
	if end < len(s.data.Cursor) {
		tok := encodeCursor(end)
		next = &tok
	}
	return CursorResponse{Items: items, NextCursor: next}, nil
}

func (s *Store) WebhookPublications() []Publication {
	return append([]Publication(nil), s.data.Webhook...)
}

func encodeCursor(offset int) string {
	return "batch-" + strconv.Itoa(offset) + "-token"
}

func decodeCursor(cursor string) (int, error) {
	// Accept tokens produced by encodeCursor: batch-<offset>-token
	const prefix = "batch-"
	const suffix = "-token"
	if len(cursor) < len(prefix)+len(suffix)+1 || cursor[:len(prefix)] != prefix {
		return 0, fmt.Errorf("bad cursor")
	}
	rest := cursor[len(prefix):]
	if len(rest) <= len(suffix) || rest[len(rest)-len(suffix):] != suffix {
		return 0, fmt.Errorf("bad cursor")
	}
	num := rest[:len(rest)-len(suffix)]
	return strconv.Atoi(num)
}
