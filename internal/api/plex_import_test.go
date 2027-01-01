package api

import (
	"github.com/rdborg/mediarium/internal/catalog/plex"
	"github.com/rdborg/mediarium/internal/library"
	"github.com/rdborg/mediarium/internal/origin"
	"github.com/rdborg/mediarium/internal/queue"
	"strings"
	"testing"
)

func TestPreviewPlexQueue(t *testing.T) {
	s := newAuditServer(t)
	s.dispatch.Hold()
	movie, e := s.MovieRepo.Add(library.Movie{TMDBID: 42, Title: "Sample", Year: 2000, Monitored: true})
	if e != nil {
		t.Fatal(e)
	}
	show, e := s.MovieRepo.AddSeries(library.Series{TMDBID: 99, Title: "Show", Monitored: true}, []library.Episode{{Season: 1, Episode: 2, Title: "Sample"}})
	if e != nil {
		t.Fatal(e)
	}
	episode, e := s.MovieRepo.GetEpisode(show.ID, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	for _, req := range []plexRequest{{Movie: movie.ID}, {Episode: episode.ID}} {
		req.Server = "friend"
		req.Item = "123"
		target, series, e := s.plexTarget(req)
		if e != nil {
			t.Fatal(e)
		}
		target.Section = "1"
		j := plexJob{Owner: 7, Request: req, Series: series, Target: target, File: plex.File{Key: "/library/parts/1/2/file.mkv", Resolution: "1080p", Size: 12345}}
		id, e := s.enqueuePlex(j, origin.Origin{Kind: origin.Manual})
		if e != nil {
			t.Fatal(e)
		}
		item, e := s.QueueRepo.Get(id)
		if e != nil || item.Status != queue.StatusQueued || item.Protocol != "plex" || strings.Contains(item.NZBURL, "friend") {
			t.Fatal("invalid queue entry", e)
		}
		if got, e := s.plexQueueJob(item); e != nil || got != j {
			t.Fatal("job round trip", e)
		}
		if _, e := s.enqueuePlex(j, origin.Origin{}); e == nil {
			t.Fatal("duplicate")
		}
		if _, e := s.prepareDownload(t.Context(), id, item.NZBURL, "plex"); e != errPlexSource {
			t.Fatal("disabled source", e)
		}
		item.MovieID++
		if _, e := s.plexQueueJob(item); e == nil {
			t.Fatal("unbound job")
		}
	}
}
