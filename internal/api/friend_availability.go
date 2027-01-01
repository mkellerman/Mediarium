package api

import (
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/rdborg/mediarium/internal/catalog"
)

type friendLink struct {
	Server   string `json:"server,omitempty"`
	Item     string `json:"item,omitempty"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	AppURL   string `json:"appUrl"`
	Language string `json:"language,omitempty"`
}
type friendAnswer struct {
	State    string                 `json:"state"`
	Links    []friendLink           `json:"links,omitempty"`
	Episodes map[int64][]friendLink `json:"episodes,omitempty"`
}

// Only single path segments from remote catalogs are accepted. Plex routes
// live in the fragment, so URL escaping alone is insufficient for them.
var friendSegment = regexp.MustCompile("^[a-zA-Z0-9_-]{1,256}$")

func friendLinks(kind string, locations []catalog.Location) []friendLink {
	// Rank before deduplication so the preferred library wins on a bilingual server.
	locations = append([]catalog.Location(nil), locations...)
	sort.SliceStable(locations, func(i, j int) bool {
		a, b := locations[i].Origin, locations[j].Origin
		if a == nil || b == nil {
			return b == nil && a != nil
		}
		if a.LanguageRank != b.LanguageRank {
			return a.LanguageRank < b.LanguageRank
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ServerID < b.ServerID
	})
	var links []friendLink
	seen := map[string]bool{}
	for _, loc := range locations {
		src := loc.Origin
		if src == nil || src.ServerID == "" || seen[src.ServerID] || !friendSegment.MatchString(loc.ItemID) {
			continue
		}
		name := strings.TrimSpace(src.Name)
		if name == "" {
			name = src.ServerID
		}
		var href, appURL string
		if kind == "audiobook" {
			u, err := url.Parse(src.WebBase)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
				continue
			}
			// iOS registers this scheme for launch. There is no verified book route.
			appURL = "audiobookshelf://"
			href = u.JoinPath("item", loc.ItemID).String()
		} else {
			if !friendSegment.MatchString(src.ServerID) {
				continue
			}
			appURL = "plex://libraries/" + src.ServerID + "/unmatched/" + url.QueryEscape("/library/metadata/"+loc.ItemID)
			href = "https://app.plex.tv/desktop/#!/server/" + src.ServerID + "/details?key=" + url.QueryEscape("/library/metadata/"+loc.ItemID)
		}
		seen[src.ServerID] = true
		link := friendLink{Name: name, URL: href, AppURL: appURL, Language: src.Language}
		if src.Importable && kind != "audiobook" {
			link.Server = src.ServerID
			link.Item = loc.ItemID
		}
		links = append(links, link)
	}
	return links
}

// Acquisition is household-wide. Server names and URLs are private to the
// administrator who enabled the specific source, even for another admin.
func (s *Server) badgeInventory(kind string, uid int64) (*catalog.Index, string) {
	f := &s.friends
	f.mu.Lock()
	defer f.mu.Unlock()
	owners, err := s.friendOwners()
	if err != nil {
		return nil, "unavailable"
	}
	if uid <= 0 || owners.owner(kind) != uid {
		return nil, "off"
	}
	scan := s.currentFriendScan(kind, uid, owners.Policy)
	if scan.until.IsZero() {
		return nil, "checking"
	}
	if scan.index == nil {
		return nil, "unavailable"
	}
	return scan.index, "ready"
}

func (s *Server) handleFriendAvailability(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	uid, _ := requester(r)
	if uid <= 0 {
		writeError(w, 401, "Sign in first.")
		return
	}
	var q struct {
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		TMDBID   int    `json:"tmdbId"`
		Year     int    `json:"year"`
		Author   string `json:"author"`
		ASIN     string `json:"asin"`
		SeriesID int64  `json:"seriesId"`
	}
	if decodeJSON(r, &q) != nil || (q.Kind != "episode" && q.Kind != "movie" && q.Kind != "audiobook") || (q.Kind == "episode" && q.SeriesID <= 0) {
		writeError(w, 400, "Choose a movie, show or audiobook.")
		return
	}
	idx, state := s.badgeInventory(q.Kind, uid)
	a := friendAnswer{State: state}
	if idx != nil {
		switch q.Kind {
		case "movie":
			a.Links = friendLinks(q.Kind, idx.MovieLocations(q.TMDBID, q.Title, q.Year))
		case "audiobook":
			a.Links = friendLinks(q.Kind, idx.AudiobookLocations(q.ASIN, q.Title, q.Author))
		case "episode":
			// Batch an entire series so expanding a season makes no per-row calls.
			series, err := s.MovieRepo.GetSeries(q.SeriesID)
			if err != nil {
				writeError(w, 404, "Series unavailable.")
				return
			}
			eps, err := s.MovieRepo.ListEpisodes(q.SeriesID)
			if err != nil {
				writeError(w, 500, "Episodes unavailable.")
				return
			}
			a.Episodes = map[int64][]friendLink{}
			for _, ep := range eps {
				if links := friendLinks(q.Kind, idx.EpisodeLocations(series.Title, ep.Season, ep.Episode)); len(links) > 0 {
					a.Episodes[ep.ID] = links
				}
			}
		}
	}
	writeJSON(w, 200, a)
}
