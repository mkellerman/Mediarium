package api

import (
	"context"
	"database/sql"
	"github.com/rdborg/mediarium/internal/books"
	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/indexers"
	"github.com/rdborg/mediarium/internal/library"
	"github.com/rdborg/mediarium/internal/origin"
	"github.com/rdborg/mediarium/internal/queue"
	"github.com/rdborg/mediarium/internal/settings"
	_ "modernc.org/sqlite"
	"testing"
	"time"
)

type fakeFriend struct{ kind string }

func (f fakeFriend) Libraries(context.Context) ([]catalog.Library, error) {
	return []catalog.Library{{Kind: f.kind}}, nil
}
func (f fakeFriend) Browse(context.Context, catalog.Library, int) (catalog.Page, error) {
	a := 1
	return catalog.Page{Items: []catalog.Item{{Title: "Example", Year: 2021, Series: "Show", Season: &a, Episode: &a, Author: "Author"}}}, nil
}
func TestPreviewFriendsFirst(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT,encrypted BOOLEAN)"); e != nil {
		t.Fatal(e)
	}
	s := &Server{Settings: settings.New(db, nil)}
	m := library.Movie{Title: "Example", Year: 2021}
	b := books.Book{Title: "Example", Author: "Author"}
	if s.friendMovie(m) != nil || s.friendBook(b, books.Audiobook) != nil || s.friendTV(library.Series{}, nil) != nil {
		t.Fatal("enabled by default")
	}
	if e = s.Settings.Set(friendsKey, `{"Plex":7,"Shelf":7}`, false); e != nil {
		t.Fatal(e)
	}
	s.friends.scans = map[string]*friendScan{}
	for _, k := range []string{"movie", "episode", "audiobook"} {
		idx, e := catalog.Scan(t.Context(), []catalog.Source{{Provider: fakeFriend{k}}}, k)
		if e != nil {
			t.Fatal(e)
		}
		ready := make(chan struct{})
		close(ready)
		s.friends.scans[k] = &friendScan{owner: 7, ready: ready, index: idx, until: time.Now().Add(time.Minute)}
	}
	if _, e := s.grabMovieOpts(m, "", "", 1, indexers.ProtocolUsenet, grabAutomatic, grabOpts{}); e != errPlexMatch {
		t.Fatal(e)
	}
	if _, e := s.grabBook(b, books.Audiobook, "", "", 1, indexers.ProtocolUsenet, queue.PriorityManual, origin.Origin{}); e != errShelfMatch {
		t.Fatal(e)
	}
	if s.friendBook(b, books.Ebook) != nil || s.friendMovie(library.Movie{Title: "Missing"}) != nil {
		t.Fatal("false positive")
	}
	eps := []library.Episode{{Season: 1, Episode: 2}, {Season: 1, Episode: 1}}
	if s.friendTV(library.Series{Title: "Show"}, eps) != errPlexMatch || s.friendTV(library.Series{Title: "Show"}, eps[:1]) != nil {
		t.Fatal("mixed pack")
	}
	if x, state := s.badgeInventory("movie", 8); x != nil || state != "off" {
		t.Fatal("exposed another administrator's libraries")
	}
	if x, state := s.badgeInventory("movie", 7); x == nil || state != "ready" {
		t.Fatal("missing inventory")
	}
	s.friends.scans["movie"].index = nil
	if x, state := s.badgeInventory("movie", 7); x != nil || state != "unavailable" {
		t.Fatal("incorrect state for incomplete scan")
	}
	if s.friendMovie(m) != errFriendsPending {
		t.Fatal("failed scan should hold")
	}
	if e = s.Settings.Set(friendsKey, "", false); e != nil || s.friendMovie(m) != nil {
		t.Fatal("off switch")
	}
}

func TestPreviewFriendLinks(t *testing.T) {
	p := &catalog.Origin{Name: "Sam", ServerID: "alpha"}
	q := &catalog.Origin{Name: "Alex", ServerID: "beta"}
	locations := []catalog.Location{{Origin: p, ItemID: "13"}, {Origin: p, ItemID: "14"}, {Origin: q, ItemID: "13"}}
	for _, kind := range []string{"movie", "episode"} {
		links := friendLinks(kind, locations)
		if len(links) != 2 || links[0].Name != "Alex" || links[1].AppURL != "plex://libraries/alpha/unmatched/%2Flibrary%2Fmetadata%2F13" || links[1].URL != "https://app.plex.tv/desktop/#!/server/alpha/details?key=%2Flibrary%2Fmetadata%2F13" {
			t.Fatal(links)
		}
	}
	a := &catalog.Origin{Name: "Reader", ServerID: "shelf", WebBase: "https://books.example/abs"}
	loc := catalog.Location{Origin: a, ItemID: "abc-123"}
	links := friendLinks("audiobook", []catalog.Location{loc, loc})
	if len(links) != 1 || links[0].AppURL != "audiobookshelf://" || links[0].URL != "https://books.example/abs/item/abc-123" {
		t.Fatal(links)
	}
	for _, bad := range []string{"https://user:token@books.example", "https://books.example?token=secret", "javascript:alert(1)"} {
		a.WebBase = bad
		if len(friendLinks("audiobook", []catalog.Location{loc})) > 0 {
			t.Fatal("invalid web base")
		}
	}
	if len(friendLinks("movie", []catalog.Location{{Origin: p, ItemID: "../bad#"}})) > 0 {
		t.Fatal("invalid key")
	}
}
