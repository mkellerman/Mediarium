package api

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/rdborg/mediarium/internal/blocklist"
	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/library"
	"github.com/rdborg/mediarium/internal/origin"
	"github.com/rdborg/mediarium/internal/parser"
	"github.com/rdborg/mediarium/internal/quality"
	"github.com/rdborg/mediarium/internal/queue"
)

func proofKey(uid int64, id, kind string) string {
	return fmt.Sprintf("plex_manual_import_%d_%s_%s", uid, id, kind)
}
func (s *Server) importVerified(uid int64, id, kind string) bool {
	v, e := s.Settings.Get(proofKey(uid, id, kind))
	return e == nil && v == "1"
}

// Called only after the organizer committed a new file and the queue completed.
// Skipped conflicts, existing files and failed transfers cannot unlock automation.
func (s *Server) recordPlexSuccess(queueID int64, dest string) {
	item, e := s.QueueRepo.Get(queueID)
	if e != nil || item.Status != queue.StatusCompleted || item.Priority != queue.PriorityManual {
		return
	}
	j, e := s.plexQueueJob(item)
	if e != nil || j.Automatic {
		return
	}
	st, e := os.Stat(dest)
	if e != nil || !st.Mode().IsRegular() || st.Size() != j.File.Size {
		return
	}
	if j.Series > 0 {
		ep, e := s.MovieRepo.GetEpisodeByID(j.Request.Episode)
		if e != nil || ep.Status != library.StatusDownloaded || ep.FilePath != dest {
			return
		}
	} else {
		m, e := s.MovieRepo.Get(j.Request.Movie)
		if e != nil || m.Status != library.StatusDownloaded || m.FilePath != dest {
			return
		}
	}
	_ = s.Settings.Set(proofKey(j.Owner, j.Request.Server, j.Target.Kind), "1", false)
}

func (s *Server) verifiedPolicy(uid int64, p plexPolicy) bool {
	for id, r := range p.Servers {
		if r.AutoMovies && !s.importVerified(uid, id, "movie") || r.AutoEpisodes && !s.importVerified(uid, id, "episode") {
			return false
		}
	}
	return true
}
func (s *Server) autoPlexAllowed(o friendOwners, id, kind string) bool {
	r := o.Policy.Servers[id]
	enabled := kind == "movie" && r.AutoMovies || kind == "episode" && r.AutoEpisodes
	return enabled && o.Plex > 0 && !r.Disabled && r.Imports && s.importVerified(o.Plex, id, kind)
}
func (s *Server) checkAutoPlex(j plexJob) error {
	o, e := s.friendOwners()
	if e != nil || o.Plex != j.Owner || !s.autoPlexAllowed(o, j.Request.Server, j.Target.Kind) || j.File.Resolution == "" {
		return errPlexSource
	}
	profiles, e := s.loadProfiles()
	if e != nil {
		return errPlexSource
	}
	var profile quality.Profile
	if j.Series > 0 {
		ep, e := s.MovieRepo.GetEpisodeByID(j.Request.Episode)
		sr, e2 := s.MovieRepo.GetSeries(j.Series)
		if e != nil || e2 != nil || !s.tvEnabled() || !sr.Monitored || !ep.Monitored || ep.AirDate == "" || ep.AirDate > time.Now().UTC().Format("2006-01-02") || ep.AirsLater(time.Now()) {
			return errPlexTarget
		}
		profile = s.profileForSeries(profiles, sr)
	} else {
		m, e := s.MovieRepo.Get(j.Request.Movie)
		if e != nil || !s.moviesEnabled() || !m.Monitored || waitingForRelease(m.ReleaseDate) {
			return errPlexTarget
		}
		profile = s.profileForMovie(profiles, m)
	}
	name := j.release()
	if s.releaseBlocklisted(name, "", blocklist.Scope{MovieID: j.Request.Movie, SeriesID: j.Series}) {
		return errBlocklisted
	}
	rel := parser.Parse(name)
	for _, p := range profile.Chain() {
		if ok, _ := p.TitleAllowedRelSized(name, rel, j.File.Size); ok && p.Accepts(rel) {
			return nil
		}
	}
	return errPlexTarget
}

// Use the existing scheduled hunt, even on installations with no indexers.
// Bound remote preflights independently of Mediarium's hourly queue limit.
func (s *Server) huntPlex(ctx context.Context, movies []library.Movie) {
	o, e := s.friendOwners()
	if e != nil || o.Plex == 0 {
		return
	}
	var moviesOn, tvOn bool
	for id := range o.Policy.Servers {
		moviesOn = moviesOn || s.autoPlexAllowed(o, id, "movie")
		tvOn = tvOn || s.autoPlexAllowed(o, id, "episode")
	}
	if !moviesOn && !tvOn {
		return
	}
	profiles, e := s.loadProfiles()
	if e != nil {
		return
	}
	history, e := s.QueueRepo.List()
	if e != nil {
		return
	}
	blocked := map[plexRequest]bool{}
	for _, item := range history {
		if item.Protocol != plexProtocol || item.Status != queue.StatusFailed && item.Status != queue.StatusStopped {
			continue
		}
		j, err := s.plexQueueJob(item)
		if err == nil && j.Owner == o.Plex {
			blocked[j.Request] = true
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	budget := 20
	try := func(kind string, req plexRequest, locs []catalog.Location) {
		for _, link := range friendLinks(kind, locs) {
			if link.Server == "" || !s.autoPlexAllowed(o, link.Server, kind) {
				continue
			}
			req.Server, req.Item = link.Server, link.Item
			if blocked[req] {
				continue
			}
			if budget <= 0 || ctx.Err() != nil || !s.autoGrabRoom() {
				return
			}
			budget--
			if _, err := s.requestPlex(ctx, o.Plex, req, true, origin.Origin{Kind: origin.Auto, Name: origin.JobSearch}); err == nil {
				return
			}
		}
	}
	if moviesOn && s.moviesEnabled() {
		if idx, _ := s.friendIndex("movie"); idx != nil {
			for _, m := range movies {
				if ctx.Err() != nil || budget <= 0 {
					break
				}
				if m.Status != library.StatusMissing || !m.Monitored || waitingForRelease(m.ReleaseDate) {
					continue
				}
				matches := idx.MovieLocations(m.TMDBID, m.Title, m.Year)
				if len(matches) == 0 {
					continue
				}
				if _, hold := s.homeReleaseHold(ctx, m, s.profileForMovie(profiles, m)); hold {
					continue
				}
				try("movie", plexRequest{Movie: m.ID}, matches)
			}
		}
	}
	if tvOn && s.tvEnabled() && budget > 0 && ctx.Err() == nil {
		idx, _ := s.friendIndex("episode")
		if idx == nil {
			return
		}
		wants, _, e := s.tvWants(profiles, tvScope{})
		if e != nil {
			return
		}
		for _, w := range wants {
			for _, ep := range w.episodes {
				if budget <= 0 || ctx.Err() != nil {
					return
				}
				try("episode", plexRequest{Episode: ep.ID}, idx.EpisodeLocations(w.series.Title, ep.Season, ep.Episode))
			}
		}
	}
}
