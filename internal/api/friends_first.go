package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/rdborg/mediarium/internal/books"
	"github.com/rdborg/mediarium/internal/catalog"

	"github.com/rdborg/mediarium/internal/library"
)

const friendsKey = "friends_first_v1"

var errPlexMatch = errors.New("Friends First: available on shared Plex. No download started.")
var errShelfMatch = errors.New("Friends First: available on Audiobookshelf. No download started.")
var errFriendsPending = errors.New("Friends First: library check incomplete. Check Download settings and retry.")

// Each switch uses the account of the admin who enabled it, including for
// scheduled jobs with no signed-in requester. Never pool other users' tokens.
type friendOwners struct {
	Plex, Shelf int64
	PolicyOwner int64
	Policy      plexPolicy
}
type friendState struct {
	mu    sync.Mutex
	scans map[string]*friendScan
}
type friendScan struct {
	owner  int64
	ready  chan struct{}
	cancel context.CancelFunc
	until  time.Time
	index  *catalog.Index
	health []plexHealth
	hold   bool
}

func (s *Server) friendOwners() (o friendOwners, err error) {
	v, err := s.Settings.Get(friendsKey)
	if err != nil {
		return o, err
	}
	if v != "" {
		err = json.Unmarshal([]byte(v), &o)
	}
	return
}
func (o friendOwners) owner(kind string) int64 {
	if kind == "audiobook" {
		return o.Shelf
	}
	return o.Plex
}

func (s *Server) handleFriendsFirst(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	uid, _ := requester(r)
	if uid <= 0 {
		writeError(w, 401, "Sign in first.")
		return
	}
	var req struct {
		Policy  *plexPolicy `json:"policy"`
		Source  string      `json:"source"`
		Enabled *bool       `json:"enabled"`
	}
	if r.Method == "PUT" && (decodeJSON(r, &req) != nil || req.Enabled == nil || (req.Source != "plex" && req.Source != "audiobookshelf")) {
		writeError(w, 400, "Choose a library source and switch.")
		return
	}
	f := &s.friends
	f.mu.Lock()
	defer f.mu.Unlock()
	o, err := s.friendOwners()
	if err != nil {
		writeError(w, 500, "Cannot read Friends First settings.")
		return
	}
	if r.Method == "PUT" {
		var owner int64
		if *req.Enabled {
			owner = uid
		}
		if req.Source == "plex" {
			if req.Policy != nil && (o.Plex != uid || !*req.Enabled || !req.Policy.valid() || !s.verifiedPolicy(uid, *req.Policy)) {
				writeError(w, 400, "Invalid Plex settings or source owner.")
				return
			}
			if owner > 0 && o.PolicyOwner != owner {
				o.Policy = plexPolicy{}
				o.PolicyOwner = owner
			}
			if req.Policy != nil {
				o.Policy = *req.Policy
			}
			o.Plex = owner
		} else {
			o.Shelf = owner
		}
		raw, _ := json.Marshal(o)
		if s.Settings.Set(friendsKey, string(raw), false) != nil {
			writeError(w, 500, "Cannot save Friends First settings.")
			return
		}
		for _, kind := range []string{"movie", "episode", "audiobook"} {
			if (kind == "audiobook") != (req.Source == "audiobookshelf") {
				continue
			}
			if prev := f.scans[kind]; prev != nil {
				if prev.cancel != nil {
					prev.cancel()
				}
				delete(f.scans, kind)
			}
			if owner > 0 {
				s.startFriendScan(kind, owner, o.Policy)
			}
		}
	}
	health := map[string][]plexHealth{}
	status := map[string]string{}
	for _, kind := range []string{"movie", "episode", "audiobook"} {
		if o.owner(kind) == 0 {
			continue
		}
		scan := f.scans[kind]
		if kind != "audiobook" && uid == o.Plex {
			if scan == nil {
				scan = s.startFriendScan(kind, uid, o.Policy)
			}
			rows := append([]plexHealth(nil), scan.health...)
			for i := range rows {
				rows[i].Verified = s.importVerified(uid, rows[i].ID, kind)
			}
			health[kind] = rows
		}
		switch {
		case scan == nil:
			status[kind] = "Checks on next request"
		case scan.until.IsZero():
			status[kind] = "Checking…"
		case scan.index == nil:
			status[kind] = "Unavailable or no matching library. Downloads held."
		case scan.hold:
			status[kind] = fmt.Sprintf("%d checked. Unconfirmed requests held.", scan.index.Count())
		case time.Now().After(scan.until):
			status[kind] = "Checks on next request"
		default:
			status[kind] = fmt.Sprintf("%d titles checked", scan.index.Count())
		}
	}
	reply := map[string]any{"plex": o.Plex != 0, "audiobookshelf": o.Shelf != 0, "status": status}
	if uid == o.Plex {
		reply["policy"] = o.Policy
		reply["health"] = health
	}
	writeJSON(w, 200, reply)
}

// Caller holds friends.mu. Concurrent hunts share one bounded scan. No
// provider I/O runs under either the queue lock or the settings lock.
func (s *Server) startFriendScan(kind string, owner int64, policy plexPolicy) *friendScan {
	f := &s.friends
	if f.scans == nil {
		f.scans = make(map[string]*friendScan)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	scan := &friendScan{owner: owner, ready: make(chan struct{}), cancel: cancel}
	f.scans[kind] = scan
	s.background(func() {
		defer cancel()
		var idx *catalog.Index
		var health []plexHealth
		var hold bool
		defer func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			scan.index = idx
			scan.health = health
			scan.hold = hold
			ttl := 10 * time.Minute
			if idx == nil || hold {
				ttl = time.Minute
			}
			scan.until = time.Now().Add(ttl)
			close(scan.ready)
		}()
		if kind != "audiobook" {
			idx, health, hold = s.scanPlex(ctx, kind, owner, policy)
			return
		}
		sources, err := s.shelfSources(owner)
		if err == nil {
			idx, _ = catalog.Scan(ctx, sources, kind)
		}
	})
	return scan
}

func (s *Server) shelfSources(owner int64) ([]catalog.Source, error) {
	var out []catalog.Source
	accounts, providers, err := shelfProviders(os.Getenv("MEDIARIUM_ABS_ACCOUNTS_FILE"), owner)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		out = append(out, catalog.Source{Provider: providers[a.ID], Origin: catalog.Origin{Name: a.Name, ServerID: a.ID, WebBase: a.webBase}})
	}
	return out, nil
}

// Caller holds friends.mu.
func (s *Server) currentFriendScan(kind string, owner int64, policy plexPolicy) *friendScan {
	f := &s.friends
	scan := f.scans[kind]
	if scan == nil || scan.owner != owner || (!scan.until.IsZero() && time.Now().After(scan.until)) {
		scan = s.startFriendScan(kind, owner, policy)
	}
	return scan
}

func (s *Server) friendIndex(kind string) (*catalog.Index, error) {
	f := &s.friends
	f.mu.Lock()
	o, err := s.friendOwners()
	if err != nil {
		f.mu.Unlock()
		return nil, errFriendsPending
	}
	owner := o.owner(kind)
	if owner == 0 {
		f.mu.Unlock()
		return nil, nil
	}
	scan := s.currentFriendScan(kind, owner, o.Policy)
	f.mu.Unlock()
	select {
	case <-scan.ready:
		f.mu.Lock()
		current := f.scans[kind] == scan
		f.mu.Unlock()
		if current && scan.index != nil {
			if scan.hold {
				return scan.index, errFriendsPending
			}
			return scan.index, nil
		}
	case <-time.After(8 * time.Second):
	}
	return nil, errFriendsPending
}

func (s *Server) friendMovie(m library.Movie) error {
	idx, err := s.friendIndex("movie")
	if idx != nil && idx.Movie(m.TMDBID, m.Title, m.Year) {
		return errPlexMatch
	}
	return err
}
func (s *Server) friendBook(b books.Book, f books.Format) error {
	if f != books.Audiobook {
		return nil
	}
	idx, err := s.friendIndex("audiobook")
	if idx != nil && idx.Audiobook(b.ASIN, b.Title, b.Author) {
		return errShelfMatch
	}
	return err
}
func (s *Server) friendTV(series library.Series, targets []library.Episode) error {
	idx, err := s.friendIndex("episode")
	if err != nil {
		return err
	}
	return checkSharedEpisodes(idx, series, targets)
}
func checkSharedEpisodes(idx *catalog.Index, series library.Series, targets []library.Episode) error {
	if idx == nil {
		return nil
	}
	if len(targets) == 0 {
		return errFriendsPending
	}
	for _, ep := range targets {
		if idx.Episode(series.Title, ep.Season, ep.Episode) {
			return errPlexMatch
		}
	}
	return nil
}
