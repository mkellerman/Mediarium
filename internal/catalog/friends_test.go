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
		x, e := Scan(t.Context(), []Source{{Provider: fixture{kind, items, false}}}, kind)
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
	for _, sources := range [][]Source{nil, {{Provider: fixture{kind: "episode"}}}, {{Provider: fixture{kind: "movie"}}, {Provider: fixture{kind: "movie", fail: true}}}} {
		if idx, e := Scan(t.Context(), sources, "movie"); idx != nil || e == nil {
			t.Fatal("partial inventory treated as complete")
		}
	}
}

func TestFriendsLocations(t *testing.T) {
	n := 1
	for _, kind := range []string{"movie", "episode", "audiobook"} {
		var sources []Source
		for _, id := range []string{"a", "b"} {
			it := Item{ID: id + "-key", Title: "Title", Year: 2025, Author: "Author", Series: "Show", Season: &n, Episode: &n}
			sources = append(sources, Source{Provider: fixture{kind, []Item{it}, false}, Origin: Origin{ServerID: id}})
		}
		idx, err := Scan(t.Context(), sources, kind)
		if err != nil {
			t.Fatal(err)
		}
		var got []Location
		switch kind {
		case "movie":
			got = idx.MovieLocations(3, "Title", 2025)
		case "episode":
			got = idx.EpisodeLocations("Show", 1, 1)
		case "audiobook":
			got = idx.AudiobookLocations("", "Title", "Author")
		}
		if len(got) != 2 || got[0].Origin.ServerID != "a" || got[1].Origin.ServerID != "b" || got[1].ItemID != "b-key" {
			t.Fatalf("%s: wrong sources: %v", kind, got)
		}
	}
}
