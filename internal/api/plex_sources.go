package api

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/catalog/plex"
	"github.com/rdborg/mediarium/internal/mediaservers"
)

type plexPolicy struct {
	Language string              `json:"language"`
	Servers  map[string]plexRule `json:"servers"`
}
type plexRule struct {
	AutoMovies   bool                       `json:"autoMovies"`
	AutoEpisodes bool                       `json:"autoEpisodes"`
	Imports      bool                       `json:"imports"`
	Disabled     bool                       `json:"disabled"`
	Priority     int                        `json:"priority"`
	SkipOffline  bool                       `json:"skipOffline"`
	Libraries    map[string]plexLibraryRule `json:"libraries"`
}
type plexLibraryRule struct {
	Disabled bool   `json:"disabled"`
	Language string `json:"language"`
}

func (p plexPolicy) valid() bool {
	if len(p.Servers) > 100 {
		return false
	}
	switch p.Language {
	case "", "en", "fr", "en-only", "fr-only":
	default:
		return false
	}
	for id, r := range p.Servers {
		if (r.AutoMovies || r.AutoEpisodes) && (!r.Imports || r.Disabled) || !friendSegment.MatchString(id) || r.Priority < 0 || r.Priority > 999 || len(r.Libraries) > 500 {
			return false
		}
		for k, v := range r.Libraries {
			if !friendSegment.MatchString(k) {
				return false
			}
			switch v.Language {
			case "", "en", "fr", "unknown":
			default:
				return false
			}
		}
	}
	return true
}

// Plex section labels are user-editable hints, not verified audio tracks.
func sectionLanguage(name, override string) string {
	if override == "unknown" {
		return ""
	}
	if override != "" {
		return override
	}
	var lang string
	for _, word := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return strings.ContainsRune(" ._-()[]/", r) }) {
		var next string
		switch word {
		case "en", "eng", "english", "anglais":
			next = "en"
		case "fr", "fra", "french", "français", "francais":
			next = "fr"
		default:
			continue
		}
		if lang != "" && lang != next {
			return ""
		}
		lang = next
	}
	return lang
}
func (p plexPolicy) rank(lang string) (int, bool) {
	if p.Language == "" || p.Language == lang {
		return 0, true
	}
	if strings.HasSuffix(p.Language, "-only") {
		return 0, p.Language == lang+"-only"
	}
	if lang == "" {
		return 1, true
	}
	return 2, true
}

type plexHealth struct {
	Verified  bool              `json:"verified"`
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	State     string            `json:"state"`
	Download  *bool             `json:"download"`
	Libraries []catalog.Library `json:"libraries"`
	Count     int               `json:"count"`
}
type plexResult struct {
	health plexHealth
	parts  []*catalog.Index
	hold   bool
}
type oneSection struct {
	catalog.Provider
	section catalog.Library
}

func (o oneSection) Libraries(context.Context) ([]catalog.Library, error) {
	return []catalog.Library{o.section}, nil
}
func (o oneSection) Browse(ctx context.Context, l catalog.Library, offset int) (catalog.Page, error) {
	if p, ok := o.Provider.(interface {
		BrowseInventory(context.Context, catalog.Library, int) (catalog.Page, error)
	}); ok {
		return p.BrowseInventory(ctx, l, offset)
	}
	return o.Provider.Browse(ctx, l, offset)
}

func scanSections(ctx context.Context, p catalog.Provider, h plexHealth, kind string, policy plexPolicy) plexResult {
	rule := policy.Servers[h.ID]
	result := plexResult{health: h}
	libs, err := p.Libraries(ctx)
	if err != nil {
		result.health.State = "unavailable"
		result.hold = !rule.SkipOffline
		return result
	}
	result.health.State = "excluded"
	var failed bool
	for _, l := range libs {
		if l.Kind != kind {
			continue
		}
		lr := rule.Libraries[l.ID]
		lang := sectionLanguage(l.Name, lr.Language)
		rank, ok := policy.rank(lang)
		result.health.Libraries = append(result.health.Libraries, l)
		if lr.Disabled || !ok {
			continue
		}
		priority := rule.Priority
		if priority == 0 {
			priority = 100
		}
		src := catalog.Source{Provider: oneSection{p, l}, Origin: catalog.Origin{Name: h.Name, ServerID: h.ID, Section: l.ID, Importable: rule.Imports && h.Download != nil && *h.Download, Priority: priority, Language: lang, LanguageRank: rank}}
		part, err := catalog.Scan(ctx, []catalog.Source{src}, kind)
		if err != nil {
			failed = true
			continue
		}
		result.parts = append(result.parts, part)
		result.health.Count += part.Count()
		result.health.State = "online"
	}
	if failed {
		result.health.State = "incomplete"
		result.hold = !rule.SkipOffline
	}
	return result
}

func probeShared(ctx context.Context, r mediaservers.PlexResource, kind string, policy plexPolicy) (result plexResult) {
	id := r.ClientIdentifier
	rule := policy.Servers[id]
	h := plexHealth{ID: id, Name: r.Name, State: "unavailable"}
	if h.Name == "" {
		h.Name = id
	}
	if rule.Disabled {
		h.State = "disabled"
		return plexResult{health: h}
	}
	result = plexResult{health: h, hold: !rule.SkipOffline}
	var urls []string
	for _, c := range r.Connections {
		if !c.Local && !c.Relay {
			urls = append(urls, c.URI)
		}
	}
	dial, cancel := context.WithTimeout(ctx, 12*time.Second)
	p, err := plex.Connect(dial, id, r.AccessToken, urls)
	cancel()
	if err != nil {
		return result
	}
	h.Download = plex.DownloadPermission(ctx, p)
	return scanSections(ctx, p, h, kind, policy)
}

func combinePlex(results []plexResult) (*catalog.Index, []plexHealth, bool) {
	var parts []*catalog.Index
	var health []plexHealth
	hold := false
	for _, r := range results {
		health = append(health, r.health)
		parts = append(parts, r.parts...)
		hold = hold || r.hold
	}
	sort.SliceStable(health, func(i, j int) bool { return health[i].Name < health[j].Name })
	return catalog.Combine(parts...), health, hold
}

func (s *Server) scanPlex(ctx context.Context, kind string, owner int64, policy plexPolicy) (*catalog.Index, []plexHealth, bool) {
	row, found, err := s.watchlistRow(owner)
	if err != nil || !found || row.Token == "" {
		return nil, nil, true
	}
	tv, err := s.watchlistPlexTV()
	if err != nil {
		return nil, nil, true
	}
	resources, err := tv.Servers(ctx, row.Token)
	if err != nil {
		return nil, nil, true
	}
	var peers []mediaservers.PlexResource
	seen := map[string]bool{}
	for _, r := range resources {
		if r.Owned || !friendSegment.MatchString(r.ClientIdentifier) || seen[r.ClientIdentifier] {
			continue
		}
		seen[r.ClientIdentifier] = true
		peers = append(peers, r)
	}
	// Keep saved sources visible if a registration disappears from discovery.
	for id := range policy.Servers {
		if !seen[id] {
			peers = append(peers, mediaservers.PlexResource{ClientIdentifier: id})
		}
	}
	if len(peers) == 0 {
		return nil, nil, true
	}
	results := make([]plexResult, len(peers))
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, r := range peers {
		wg.Go(func() {
			results[i] = plexResult{health: plexHealth{ID: r.ClientIdentifier, Name: r.Name, State: "unavailable"}, hold: true}
			defer logTaskPanic("shared library check")
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			results[i] = probeShared(ctx, r, kind, policy)
		})
	}
	wg.Wait()
	return combinePlex(results)
}
