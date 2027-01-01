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
		idx, e := catalog.Scan(t.Context(), []catalog.Provider{fakeFriend{k}}, k)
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
	s.friends.scans["movie"].index = nil
	if s.friendMovie(m) != errFriendsPending {
		t.Fatal("failed scan should hold")
	}
	if e = s.Settings.Set(friendsKey, "", false); e != nil || s.friendMovie(m) != nil {
		t.Fatal("off switch")
	}
}
