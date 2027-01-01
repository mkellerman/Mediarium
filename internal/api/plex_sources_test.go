package api

import (
	"context"
	"errors"
	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/mediaservers"
	"testing"
)

type policyFixture struct {
	offline bool
	fail    string
	calls   []string
}

func (p *policyFixture) Libraries(context.Context) ([]catalog.Library, error) {
	if p.offline {
		return nil, errors.New("offline")
	}
	return []catalog.Library{{ID: "1", Name: "Films EN", Kind: "movie"}, {ID: "2", Name: "Films FR", Kind: "movie"}, {ID: "3", Name: "TV Series FR", Kind: "episode"}}, nil
}
func (p *policyFixture) Browse(_ context.Context, l catalog.Library, _ int) (catalog.Page, error) {
	p.calls = append(p.calls, l.ID)
	if p.fail == l.ID {
		return catalog.Page{}, errors.New("partial")
	}
	return catalog.Page{Items: []catalog.Item{{ID: l.ID, Title: "Example", Year: 2021}}}, nil
}
func TestPreviewPlexSources(t *testing.T) {
	ctx := t.Context()
	p := plexPolicy{Language: "fr", Servers: map[string]plexRule{"a": {Priority: 50}, "b": {Priority: 1}}}
	if !p.valid() {
		t.Fatal("valid policy")
	}
	scan := func(id string, f *policyFixture) plexResult {
		return scanSections(ctx, f, plexHealth{ID: id, Name: id}, "movie", p)
	}
	a := scan("a", &policyFixture{})
	b := scan("b", &policyFixture{})
	offline := scan("c", &policyFixture{offline: true})
	idx, health, hold := combinePlex([]plexResult{a, b, offline})
	links := friendLinks("movie", idx.MovieLocations(0, "Example", 2021))
	if !hold || len(health) != 3 || health[2].State != "unavailable" || len(links) != 2 || links[0].Name != "b" || links[0].Language != "fr" {
		t.Fatal(hold, health, links)
	}
	p.Servers["c"] = plexRule{SkipOffline: true}
	_, _, hold = combinePlex([]plexResult{a, scan("c", &policyFixture{offline: true})})
	if hold {
		t.Fatal("opted-in fallback held")
	}
	partial := scan("a", &policyFixture{fail: "1"})
	if !partial.hold || len(partial.parts) != 1 || partial.health.State != "incomplete" {
		t.Fatal(partial)
	}
	p.Servers["a"] = plexRule{Disabled: true}
	r := probeShared(ctx, mediaservers.PlexResource{ClientIdentifier: "a"}, "movie", p)
	if r.hold || r.health.State != "disabled" {
		t.Fatal(r)
	}
	p.Language = "en-only"
	f := &policyFixture{}
	scan("b", f)
	if len(f.calls) != 1 || f.calls[0] != "1" {
		t.Fatal("wrong language fetched", f.calls)
	}
	p.Servers["b"] = plexRule{Libraries: map[string]plexLibraryRule{"1": {Disabled: true}, "2": {Language: "en"}}}
	f = &policyFixture{}
	scan("b", f)
	if len(f.calls) != 1 || f.calls[0] != "2" {
		t.Fatal("library overrides ignored", f.calls)
	}
	if sectionLanguage("English / French", "") != "" || sectionLanguage("Films FR", "unknown") != "" {
		t.Fatal("ambiguous label")
	}
	p.Language = "invalid"
	if p.valid() {
		t.Fatal("bad language accepted")
	}
}
