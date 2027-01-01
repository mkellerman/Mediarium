package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/catalog/plex"
	"github.com/rdborg/mediarium/internal/mediaservers"
)

// Use the caller's existing connection. Never invoke the watchlist importer,
// register a media server, refresh a library or return upstream structures.
func (s *Server) handlePlexPreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	uid, _ := requester(r)
	if uid == 0 {
		writeError(w, 401, "Sign in first.")
		return
	}
	row, found, err := s.watchlistRow(uid)
	if err != nil {
		writeError(w, 500, "Could not read Plex connection.")
		return
	}
	if !found || row.Token == "" {
		writeError(w, 409, "An existing Plex Watchlist connection is required.")
		return
	}
	tv, err := s.watchlistPlexTV()
	if err != nil {
		writeError(w, 500, "Plex client unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	resources, err := tv.Servers(ctx, row.Token)
	if err != nil {
		writeError(w, 502, "Could not verify shared Plex servers.")
		return
	}
	servePlexPreview(ctx, w, r, resources)
}

type previewServer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// This is a hint from plex.tv, never a file-level authorization.
	AllowSync *bool `json:"allowSync"`
}

func servePlexPreview(ctx context.Context, w http.ResponseWriter, r *http.Request, resources []mediaservers.PlexResource) {
	q := r.URL.Query()
	selected, library := q.Get("server"), q.Get("library")
	offset := 0
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || n < 0 || n > 1_000_000 || library == "" {
			writeError(w, 400, "Invalid page offset.")
			return
		}
		offset = n
	}
	if selected == "" && library != "" {
		writeError(w, 400, "Select a shared server first.")
		return
	}
	servers := []previewServer{}
	for _, res := range resources {
		if res.Owned || res.ClientIdentifier == "" {
			continue
		}
		if selected == "" {
			servers = append(servers, previewServer{res.ClientIdentifier, res.Name, res.AllowSync})
			continue
		}
		if res.ClientIdentifier != selected {
			continue
		}
		var urls []string
		for _, c := range res.Connections {
			if !c.Local && !c.Relay {
				urls = append(urls, c.URI)
			}
		}
		source, err := plex.Connect(ctx, selected, res.AccessToken, urls)
		if err != nil {
			writeError(w, 502, "No verified direct HTTPS connection.")
			return
		}
		serveCatalog(ctx, w, source, library, offset)
		return
	}
	if selected != "" {
		writeError(w, 404, "Shared server unavailable.")
		return
	}
	writeJSON(w, 200, servers)
}

// An Audiobookshelf adapter can reuse this path with its own account discovery.
func serveCatalog(ctx context.Context, w http.ResponseWriter, p catalog.Provider, library string, offset int) {
	libs, err := p.Libraries(ctx)
	if err != nil {
		writeError(w, 502, "Could not verify library access.")
		return
	}
	if library == "" {
		writeJSON(w, 200, libs)
		return
	}
	for _, l := range libs {
		if l.ID != library {
			continue
		}
		page, err := p.Browse(ctx, l, offset)
		if err != nil {
			writeError(w, 502, "Library metadata unavailable.")
			return
		}
		writeJSON(w, 200, page)
		return
	}
	writeError(w, 404, "Library unavailable.")
}
