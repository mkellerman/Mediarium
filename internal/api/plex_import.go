package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/catalog/plex"
	"github.com/rdborg/mediarium/internal/library"
	"github.com/rdborg/mediarium/internal/origin"
	"github.com/rdborg/mediarium/internal/queue"
)

const plexProtocol = "plex"

var errPlexSource = errors.New("Plex import unavailable. Check server access, library selection and import permissions.")
var errPlexTarget = errors.New("Choose one missing movie or episode in the local library.")

type plexRequest struct {
	Movie   int64  `json:"movieId"`
	Episode int64  `json:"episodeId"`
	Server  string `json:"server"`
	Item    string `json:"item"`
}
type plexJob struct {
	Request   plexRequest
	Owner     int64
	Target    plex.Target
	File      plex.File
	Series    int64
	Automatic bool
}

func (s *Server) handlePlexImport(w http.ResponseWriter, r *http.Request) {
	uid, _ := requester(r)
	if uid <= 0 {
		writeError(w, 401, "Sign in first.")
		return
	}
	var req plexRequest
	if decodeJSON(r, &req) != nil || !friendSegment.MatchString(req.Server) || !friendSegment.MatchString(req.Item) || (req.Movie > 0) == (req.Episode > 0) || req.Movie < 0 || req.Episode < 0 {
		writeError(w, 400, errPlexTarget.Error())
		return
	}
	o, e := s.friendOwners()
	if e != nil || o.Plex != uid {
		writeError(w, 403, errPlexSource.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	id, e := s.requestPlex(ctx, uid, req, false, userOrigin(r, origin.Manual))
	if e != nil {
		writeError(w, 409, e.Error())
		return
	}
	writeJSON(w, 202, map[string]int64{"queueId": id})
}

func (s *Server) plexTarget(req plexRequest) (plex.Target, int64, error) {
	t := plex.Target{Item: req.Item}
	if req.Movie > 0 {
		m, e := s.MovieRepo.Get(req.Movie)
		if e != nil || m.Status != library.StatusMissing || m.FilePath != "" {
			return t, 0, errPlexTarget
		}
		t.Kind, t.Title, t.Year, t.TMDB = "movie", m.Title, m.Year, m.TMDBID
		return t, 0, nil
	}
	ep, e := s.MovieRepo.GetEpisodeByID(req.Episode)
	if e != nil || ep.Status != library.StatusMissing || ep.FilePath != "" || ep.Episode < 1 {
		return t, 0, errPlexTarget
	}
	sr, e := s.MovieRepo.GetSeries(ep.SeriesID)
	if e != nil {
		return t, 0, errPlexTarget
	}
	t.Kind, t.Title, t.Year, t.TMDB = "episode", sr.Title, sr.Year, sr.TMDBID
	t.Season, t.Episode = ep.Season, ep.Episode
	return t, sr.ID, nil
}

func (s *Server) requestPlex(ctx context.Context, owner int64, req plexRequest, automatic bool, by origin.Origin) (int64, error) {
	t, series, e := s.plexTarget(req)
	if e != nil {
		return 0, e
	}
	idx, _ := s.friendIndex(t.Kind)
	if idx == nil {
		return 0, errFriendsPending
	}
	var matches []catalog.Location
	if series > 0 {
		matches = idx.EpisodeLocations(t.Title, t.Season, t.Episode)
	} else {
		matches = idx.MovieLocations(t.TMDB, t.Title, t.Year)
	}
	for _, loc := range matches {
		if loc.Origin.Importable && loc.Origin.ServerID == req.Server && loc.ItemID == req.Item {
			t.Section = loc.Origin.Section
			break
		}
	}
	if t.Section == "" {
		return 0, errPlexSource
	}
	j := plexJob{Owner: owner, Request: req, Target: t, Series: series, Automatic: automatic}
	_, file, e := s.resolvePlex(ctx, j)
	if e != nil {
		return 0, e
	}
	j.File = file
	return s.enqueuePlex(j, by)
}

// Only the account's current shared resource can supply an address and token.
// Neither one is accepted from the client or stored in the queue.
func (s *Server) resolvePlex(ctx context.Context, j plexJob) (catalog.Provider, plex.File, error) {
	var zero plex.File
	o, e := s.friendOwners()
	rule := o.Policy.Servers[j.Request.Server]
	if e != nil || o.Plex != j.Owner || j.Owner <= 0 || rule.Disabled || !rule.Imports || (j.Automatic && (!s.automationEnabled() || !s.autoPlexAllowed(o, j.Request.Server, j.Target.Kind))) {
		return nil, zero, errPlexSource
	}
	row, found, e := s.watchlistRow(j.Owner)
	if e != nil || !found || row.Token == "" {
		return nil, zero, errPlexSource
	}
	tv, e := s.watchlistPlexTV()
	if e != nil {
		return nil, zero, errPlexSource
	}
	resources, e := tv.Servers(ctx, row.Token)
	if e != nil {
		return nil, zero, errPlexSource
	}
	for _, r := range resources {
		if r.Owned || r.ClientIdentifier != j.Request.Server || r.AllowSync != nil && !*r.AllowSync {
			continue
		}
		var urls []string
		for _, c := range r.Connections {
			if !c.Local && !c.Relay {
				urls = append(urls, c.URI)
			}
		}
		p, e := plex.Connect(ctx, r.ClientIdentifier, r.AccessToken, urls)
		if e != nil {
			return nil, zero, errPlexSource
		}
		libs, e := p.Libraries(ctx)
		if e != nil {
			return nil, zero, errPlexSource
		}
		for _, l := range libs {
			if l.Kind != j.Target.Kind || l.ID != j.Target.Section {
				continue
			}
			lr := rule.Libraries[l.ID]
			if _, ok := o.Policy.rank(sectionLanguage(l.Name, lr.Language)); !ok || lr.Disabled {
				return nil, zero, errPlexSource
			}
			file, err := plex.Resolve(ctx, p, j.Target)
			return p, file, err
		}
	}
	return nil, zero, errPlexSource
}

func (j plexJob) release() string {
	label := fmt.Sprintf("%s (%d)", j.Target.Title, j.Target.Year)
	if j.Series > 0 {
		label += fmt.Sprintf(" S%02dE%02d", j.Target.Season, j.Target.Episode)
	}
	return label + " Plex " + j.File.Resolution
}

func (s *Server) enqueuePlex(j plexJob, by origin.Origin) (int64, error) {
	raw, e := json.Marshal(j)
	if e != nil || s.box == nil {
		return 0, errPlexSource
	}
	sealed, e := s.box.Encrypt("plex-import-v1:" + string(raw))
	if e != nil {
		return 0, errPlexSource
	}
	item := queue.Item{MovieID: j.Request.Movie, SeriesID: j.Series, Season: j.Target.Season, Episode: j.Target.Episode, ReleaseTitle: j.release(), Protocol: plexProtocol, NZBURL: sealed, SizeBytes: j.File.Size, Priority: queue.PriorityManual, Origin: by}
	if j.Automatic {
		item.Priority = queue.PriorityAutomatic
	}
	var queued bool
	defer func() {
		if queued {
			s.kickDownloads()
		}
	}()
	s.grabMu.Lock()
	defer s.grabMu.Unlock()
	if j.Automatic {
		if !s.autoGrabRoom() || !s.automationEnabled() {
			return 0, errPlexSource
		}
		if err := s.checkAutoPlex(j); err != nil {
			return 0, err
		}
	}
	current, series, e := s.plexTarget(j.Request)
	current.Section = j.Target.Section
	if e != nil || current != j.Target || series != j.Series {
		return 0, errPlexTarget
	}
	if item.MovieID > 0 {
		if e = s.claimMovie(item.MovieID); e != nil {
			return 0, e
		}
	} else {
		if e = s.checkEpisodesNotDownloading(j.Series, item.Season, item.Episode, item.ReleaseTitle); e != nil {
			return 0, e
		}
		if e = s.MovieRepo.SetEpisodeStatus(j.Request.Episode, library.StatusDownloading, "", ""); e != nil {
			return 0, errPlexTarget
		}
	}
	id, e := s.QueueRepo.Enqueue(item)
	if e != nil {
		if j.Series > 0 {
			_ = s.MovieRepo.SetEpisodeStatus(j.Request.Episode, library.StatusMissing, "", "")
		}
		return 0, errors.New("Cannot add Plex import to the queue.")
	}
	if item.MovieID > 0 {
		_ = s.MovieRepo.SetStatus(item.MovieID, library.StatusDownloading, "", "")
	}
	queued = true
	return id, nil
}

func (s *Server) plexQueueJob(item queue.Item) (plexJob, error) {
	var j plexJob
	const prefix = "plex-import-v1:"
	if s.box == nil || item.Protocol != plexProtocol {
		return j, errPlexSource
	}
	raw, e := s.box.Decrypt(item.NZBURL)
	if e != nil || len(raw) <= len(prefix) || raw[:len(prefix)] != prefix || json.Unmarshal([]byte(raw[len(prefix):]), &j) != nil || item.MovieID != j.Request.Movie || item.SeriesID != j.Series || item.Episode != j.Target.Episode || item.Season != j.Target.Season || item.SizeBytes != j.File.Size || item.ReleaseTitle != j.release() {
		return j, errPlexSource
	}
	return j, nil
}

func (s *Server) downloadPlex(ctx context.Context, id int64, sealed string) (string, error) {
	item, e := s.QueueRepo.Get(id)
	if e != nil || item.NZBURL != sealed {
		return "", errPlexSource
	}
	j, e := s.plexQueueJob(item)
	if e != nil {
		return "", e
	}
	if j.Series > 0 {
		ep, err := s.MovieRepo.GetEpisode(j.Series, item.Season, item.Episode)
		sr, err2 := s.MovieRepo.GetSeries(j.Series)
		if err != nil || err2 != nil || sr.TMDBID != j.Target.TMDB || ep.ID != j.Request.Episode || ep.FilePath != "" {
			return "", errPlexTarget
		}
	} else {
		m, err := s.MovieRepo.Get(item.MovieID)
		if err != nil || m.TMDBID != j.Target.TMDB || m.FilePath != "" {
			return "", errPlexTarget
		}
	}
	if j.Automatic {
		if err := s.checkAutoPlex(j); err != nil {
			return "", err
		}
	}
	p, file, e := s.resolvePlex(ctx, j)
	if e != nil {
		return "", e
	}
	if file != j.File {
		return "", plex.ErrMismatch
	}
	root := s.workDirFor(id)
	if e = s.checkTempReady(root); e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0755); e != nil {
		return "", e
	}
	if e = s.checkRoomForRelease(root, file.Size); e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp(root, "plex-")
	if e != nil {
		return "", e
	}
	progress := newProgressSaver(func(pct float64) error { return s.QueueRepo.SetProgress(id, pct) })
	defer progress.Flush()
	if e = plex.Transfer(ctx, p, file, dir, progress.Report); e != nil {
		_ = os.RemoveAll(dir)
		return "", e
	}
	if ctx.Err() != nil {
		_ = os.RemoveAll(dir)
		return "", ctx.Err()
	}
	if e = s.QueueRepo.SetStatus(id, queue.StatusImporting, ""); e != nil {
		_ = os.RemoveAll(dir)
		return "", e
	}
	return dir, nil
}
