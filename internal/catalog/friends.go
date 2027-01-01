package catalog

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// A snapshot stores matching keys only. No credentials, URLs or playback state.
type Index struct {
	movies   map[int]bool
	films    map[film]bool
	shows    map[episode]bool
	editions map[string]bool
	books    map[book]bool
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

func (x *Index) Movie(id int, title string, year int) bool {
	return x.movies[id] || x.films[film{clean(title), year}]
}
func (x *Index) Episode(title string, season, number int) bool {
	return x.shows[episode{clean(title), season, number}]
}
func (x *Index) Audiobook(asin, title, author string) bool {
	return x.editions[clean(asin)] || x.books[book{clean(title), clean(author)}]
}
func (x *Index) Count() int { return x.count }

func (x *Index) add(kind string, it Item) {
	switch kind {
	case "movie":
		for _, id := range it.IDs {
			if v, ok := strings.CutPrefix(id, "tmdb://"); ok {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					x.movies[n] = true
					return
				}
			}
		}
		if clean(it.Title) != "" && it.Year > 0 {
			x.films[film{clean(it.Title), it.Year}] = true
		}
	case "episode":
		if clean(it.Series) != "" && it.Season != nil && it.Episode != nil && *it.Episode > 0 {
			x.shows[episode{clean(it.Series), *it.Season, *it.Episode}] = true
		}
	case "audiobook":
		for _, id := range it.IDs {
			if v, ok := strings.CutPrefix(id, "asin://"); ok && clean(v) != "" {
				x.editions[clean(v)] = true
			}
		}
		if clean(it.Title) != "" && clean(it.Author) != "" {
			x.books[book{clean(it.Title), clean(it.Author)}] = true
		}
	}
}

// Scan never publishes a partial inventory as a miss. The page budget also
// bounds work when a remote server continually returns another empty page.
func Scan(ctx context.Context, sources []Provider, kind string) (*Index, error) {
	x := &Index{movies: map[int]bool{}, films: map[film]bool{}, shows: map[episode]bool{}, editions: map[string]bool{}, books: map[book]bool{}}
	incomplete := errors.New("incomplete shared inventory")
	pages := 0
	found := false
	for _, p := range sources {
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
					x.add(kind, it)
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
