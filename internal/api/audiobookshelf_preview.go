package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/catalog/audiobookshelf"
)

// These accounts are separate from servers that receive refresh requests.
// IDs are local aliases. Never serialize an origin or a credential.
type shelfAccount struct {
	OwnerID int64  `json:"ownerId"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Token   string `json:"token"`
}

func (s *Server) handleAudiobookshelfPreview(w http.ResponseWriter, r *http.Request) {
	uid, _ := requester(r)
	shelfPreview(w, r, uid, os.Getenv("MEDIARIUM_ABS_ACCOUNTS_FILE"))
}

func shelfPreview(w http.ResponseWriter, r *http.Request, uid int64, path string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if uid == 0 {
		writeError(w, 401, "Sign in first.")
		return
	}
	if path == "" {
		writeError(w, 409, "No Audiobookshelf account file configured.")
		return
	}
	q := r.URL.Query()
	selected, library := q.Get("server"), q.Get("library")
	offset := 0
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || n < 0 || n > 1_000_000 || n%audiobookshelf.PageSize != 0 || library == "" {
			writeError(w, 400, "Invalid page offset.")
			return
		}
		offset = n
	}
	if selected == "" && library != "" {
		writeError(w, 400, "Select a server first.")
		return
	}
	fail := func() { writeError(w, 500, "Could not read Audiobookshelf account configuration.") }
	servers, providers, err := shelfProviders(path, uid)
	if err != nil {
		fail()
		return
	}
	if selected == "" {
		writeJSON(w, 200, servers)
		return
	}
	p := providers[selected]
	if p == nil {
		writeError(w, 404, "Server unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	serveCatalog(ctx, w, p, library, offset)
}

type shelfSummary struct {
	webBase string
	ID      string `json:"id"`
	Name    string `json:"name"`
}

func shelfProviders(path string, uid int64) ([]shelfSummary, map[string]catalog.Provider, error) {
	bad := os.ErrInvalid
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, bad
	}
	defer f.Close()
	const limit = 128 << 10
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	var accounts []shelfAccount
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &accounts) != nil || accounts == nil {
		return nil, nil, bad
	}
	servers := []shelfSummary{}
	providers := map[string]catalog.Provider{}
	for _, a := range accounts {
		if a.OwnerID <= 0 {
			return nil, nil, bad
		}
		if a.OwnerID != uid {
			continue
		}
		p, err := audiobookshelf.New(a.URL, a.Token)
		if err != nil || strings.TrimSpace(a.ID) == "" || providers[a.ID] != nil {
			return nil, nil, bad
		}
		providers[a.ID] = p
		servers = append(servers, shelfSummary{ID: a.ID, Name: a.Name, webBase: strings.TrimRight(a.URL, "/")})
	}

	return servers, providers, nil
}
