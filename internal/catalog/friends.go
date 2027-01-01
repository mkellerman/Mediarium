package catalog

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Origin contains public navigation metadata only. Never retain a provider
// (or its token) in the cache.
type Origin struct {
	Name, ServerID, WebBase, Section string
	Importable                       bool
	Priority, LanguageRank           int
	Language                         string
}
type Source struct {
	Provider
	Origin Origin
}
type Location struct {
	Origin *Origin
	ItemID string
}

// Independent shards keep complete libraries usable when a peer is down.
type Index struct {
	shards   []*Index
	movies   map[int][]Location
	films    map[film][]Location
	shows    map[episode][]Location
	editions map[string][]Location
	books    map[book][]Location
	count    int
}
type film struct {
	title string
	year  int
}
type episode struct {
	series         string
	season, number int
}
type book struct{ title, author string }

func clean(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func (x *Index) MovieLocations(id int, title string, year int) []Location {
	result := slices.Concat(x.movies[id], x.films[film{clean(title), year}])
	for _, part := range x.shards {
		result = append(result, part.MovieLocations(id, title, year)...)
	}
	return result
}
func (x *Index) EpisodeLocations(title string, season, number int) []Location {
	result := x.shows[episode{clean(title), season, number}]
	for _, part := range x.shards {
		result = append(result, part.EpisodeLocations(title, season, number)...)
	}
	return result
}
func (x *Index) AudiobookLocations(asin, title, author string) []Location {
	result := slices.Concat(x.editions[clean(asin)], x.books[book{clean(title), clean(author)}])
	for _, part := range x.shards {
		result = append(result, part.AudiobookLocations(asin, title, author)...)
	}
	return result
}
func (x *Index) Movie(id int, title string, year int) bool {
	return len(x.MovieLocations(id, title, year)) > 0
}
func (x *Index) Episode(title string, season, number int) bool {
	return len(x.EpisodeLocations(title, season, number)) > 0
}
func (x *Index) Audiobook(asin, title, author string) bool {
	return len(x.AudiobookLocations(asin, title, author)) > 0
}
func (x *Index) Count() int { return x.count }

func (x *Index) add(kind string, it Item, loc Location) {
	switch kind {
	case "movie":
		for _, id := range it.IDs {
			if v, ok := strings.CutPrefix(id, "tmdb://"); ok {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					x.movies[n] = append(x.movies[n], loc)
					return
				}
			}
		}
		if clean(it.Title) != "" && it.Year > 0 {
			x.films[film{clean(it.Title), it.Year}] = append(x.films[film{clean(it.Title), it.Year}], loc)
		}
	case "episode":
		if clean(it.Series) != "" && it.Season != nil && it.Episode != nil && *it.Episode > 0 {
			x.shows[episode{clean(it.Series), *it.Season, *it.Episode}] = append(x.shows[episode{clean(it.Series), *it.Season, *it.Episode}], loc)
		}
	case "audiobook":
		for _, id := range it.IDs {
			if v, ok := strings.CutPrefix(id, "asin://"); ok && clean(v) != "" {
				x.editions[clean(v)] = append(x.editions[clean(v)], loc)
			}
		}
		if clean(it.Title) != "" && clean(it.Author) != "" {
			x.books[book{clean(it.Title), clean(it.Author)}] = append(x.books[book{clean(it.Title), clean(it.Author)}], loc)
		}
	}
}

// Scan never publishes a partial inventory as a miss. The page budget also
// bounds work when a remote server continually returns another empty page.
func Scan(ctx context.Context, sources []Source, kind string) (*Index, error) {
	x := &Index{movies: map[int][]Location{}, films: map[film][]Location{}, shows: map[episode][]Location{}, editions: map[string][]Location{}, books: map[book][]Location{}}
	incomplete := errors.New("incomplete shared inventory")
	pages := 0
	found := false
	for _, src := range sources {
		p := src.Provider
		origin := src.Origin
		browse := p.Browse
		if bulk, ok := p.(interface {
			BrowseInventory(context.Context, Library, int) (Page, error)
		}); ok {
			browse = bulk.BrowseInventory
		}
		libs, err := p.Libraries(ctx)
		if err != nil {
			return nil, incomplete
		}
		for _, l := range libs {
			if l.Kind != kind {
				continue
			}
			found = true
			for offset := 0; ; {
				pages++
				if pages > 10000 || ctx.Err() != nil {
					return nil, incomplete
				}
				page, err := browse(ctx, l, offset)
				if err != nil {
					return nil, incomplete
				}
				x.count += len(page.Items)
				if x.count > 500000 {
					return nil, incomplete
				}
				for _, it := range page.Items {
					x.add(kind, it, Location{&origin, it.ID})
				}
				if page.Next == nil {
					break
				}
				if *page.Next <= offset {
					return nil, incomplete
				}
				offset = *page.Next
			}
		}
	}
	if !found || ctx.Err() != nil {
		return nil, incomplete
	}
	return x, nil
}

func Combine(parts ...*Index) *Index {
	out := &Index{shards: parts}
	for _, p := range parts {
		out.count += p.Count()
	}
	return out
}
