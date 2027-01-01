package catalog

import (
	"context"
	"errors"
	"testing"
)

type fixture struct {
	kind  string
	items []Item
	fail  bool
}

func (f fixture) Libraries(context.Context) ([]Library, error) { return []Library{{Kind: f.kind}}, nil }
func (f fixture) Browse(_ context.Context, _ Library, start int) (Page, error) {
	if start == 0 {
		n := 25
		return Page{Next: &n}, nil
	}
	if f.fail {
		return Page{}, errors.New("offline")
	}
	return Page{Items: f.items}, nil
}
func TestFriendsInventory(t *testing.T) {
	scan := func(kind string, items ...Item) *Index {
		x, e := Scan(t.Context(), []Provider{fixture{kind, items, false}}, kind)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	x := scan("movie", Item{Title: "Example", Year: 1994, IDs: []string{"tmdb://123"}}, Item{Title: "Second", Year: 2020})
	if !x.Movie(123, "Localized", 0) || x.Movie(456, "Example", 1994) || !x.Movie(7, " SECOND ", 2020) || x.Movie(7, "Second", 1999) {
		t.Fatal("movie identity")
	}
	a, b := 1, 2
	x = scan("episode", Item{Series: "The Show", Season: &a, Episode: &b})
	if !x.Episode("the  show", 1, 2) || x.Episode("The Show", 1, 3) || x.Episode("Other", 1, 2) {
		t.Fatal("episode identity")
	}
	x = scan("audiobook", Item{Title: "Book", Author: "Writer", IDs: []string{"asin://ABC"}})
	if !x.Audiobook("abc", "", "") || !x.Audiobook("", "book", "writer") || x.Audiobook("", "Book", "") || x.Audiobook("", "Book", "another") {
		t.Fatal("book identity")
	}
	for _, sources := range [][]Provider{nil, {fixture{kind: "episode"}}, {fixture{kind: "movie"}, fixture{kind: "movie", fail: true}}} {
		if idx, e := Scan(t.Context(), sources, "movie"); idx != nil || e == nil {
			t.Fatal("partial inventory treated as complete")
		}
	}
}
