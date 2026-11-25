package sources

import "testing"

func TestPage_pagination(t *testing.T) {
	s := NewStore(DefaultSeed())

	first, err := s.Page(1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 10 || first.NextPage == nil || *first.NextPage != 2 {
		t.Fatalf("first page = %+v", first)
	}

	last, err := s.Page(3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(last.Items) != 5 || last.NextPage != nil {
		t.Fatalf("last page = %+v", last)
	}
	tail := last.Items[len(last.Items)-1]
	if tail.ExternalID != "post-42" || tail.Version != 2 || tail.Text != "Edited text" {
		t.Fatalf("control publication missing: %+v", tail)
	}
}

func TestCursor_batches(t *testing.T) {
	s := NewStore(DefaultSeed())

	first, err := s.Cursor("", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.NextCursor == nil {
		t.Fatalf("first cursor batch = %+v", first)
	}
	if first.Items[0].ExternalID != "post-42" {
		t.Fatalf("want post-42, got %+v", first.Items[0])
	}

	second, err := s.Cursor(*first.NextCursor, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 2 || second.NextCursor != nil {
		t.Fatalf("second batch = %+v", second)
	}
}

func TestCursor_invalid(t *testing.T) {
	s := NewStore(DefaultSeed())
	if _, err := s.Cursor("nope", 10); err == nil {
		t.Fatal("expected invalid cursor error")
	}
}
