// Package audiobookshelf provides metadata-only access to a user's book libraries.
package audiobookshelf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
)

const PageSize = 25

var unavailable = errors.New("Audiobookshelf metadata unavailable")
var libraryID = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

type provider struct {
	base, token string
	client      *http.Client
}

// New takes a deployment-configured origin, never a URL supplied by a request.
func New(base, token string) (catalog.Provider, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.Contains(u.Path, "..") || strings.TrimSpace(token) == "" {
		return nil, unavailable
	}
	return &provider{base: strings.TrimRight(u.String(), "/"), token: token, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (p *provider) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return unavailable
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return unavailable
	}
	const limit = 4 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit || json.Unmarshal(b, out) != nil {
		return unavailable
	}
	return nil
}

func (p *provider) Libraries(ctx context.Context) ([]catalog.Library, error) {
	var doc struct {
		Libraries []struct{ ID, Name, MediaType string }
	}
	if p.get(ctx, "/api/libraries", &doc) != nil || doc.Libraries == nil {
		return nil, unavailable
	}
	libs := []catalog.Library{}
	for _, l := range doc.Libraries {
		if l.MediaType == "" {
			return nil, unavailable
		}
		if l.MediaType != "book" {
			continue
		}
		if !libraryID.MatchString(l.ID) {
			return nil, unavailable
		}
		libs = append(libs, catalog.Library{ID: l.ID, Name: l.Name, Kind: "audiobook"})
	}
	return libs, nil
}

type book struct {
	ID, LibraryID, MediaType string
	IsMissing, IsInvalid     bool
	Media                    struct {
		NumAudioFiles *int
		Metadata      struct {
			Title, AuthorName, NarratorName, SeriesName, PublishedYear, Language, ISBN, ASIN string
			Abridged                                                                         *bool
		}
	}
}

func (p *provider) Browse(ctx context.Context, l catalog.Library, offset int) (catalog.Page, error) {
	return p.browse(ctx, l, offset, PageSize)
}

func (p *provider) BrowseInventory(ctx context.Context, l catalog.Library, offset int) (catalog.Page, error) {
	return p.browse(ctx, l, offset, 100)
}

func (p *provider) browse(ctx context.Context, l catalog.Library, offset, limit int) (catalog.Page, error) {
	var empty catalog.Page
	if l.Kind != "audiobook" || !libraryID.MatchString(l.ID) || offset < 0 || offset > 1_000_000 || offset%limit != 0 {
		return empty, unavailable
	}
	var doc struct {
		Results       []book
		Total, Offset *int
	}
	path := fmt.Sprintf("/api/libraries/%s/items?minified=1&limit=%d&page=%d&sort=media.metadata.title", l.ID, limit, offset/limit)
	if p.get(ctx, path, &doc) != nil || doc.Results == nil || doc.Total == nil || doc.Offset == nil || *doc.Offset != offset {
		return empty, unavailable
	}
	n := len(doc.Results)
	if n > limit || *doc.Total < offset+n || (n < limit && offset+n < *doc.Total) {
		return empty, unavailable
	}
	page := catalog.Page{Items: []catalog.Item{}}
	for _, b := range doc.Results {
		if b.LibraryID != l.ID || b.MediaType != "book" || b.ID == "" {
			return empty, unavailable
		}
		if b.IsMissing || b.IsInvalid {
			continue
		}
		if b.Media.NumAudioFiles == nil || *b.Media.NumAudioFiles < 0 {
			return empty, unavailable
		}
		if *b.Media.NumAudioFiles == 0 {
			continue
		}
		m := b.Media.Metadata
		if strings.TrimSpace(m.Title) == "" {
			return empty, unavailable
		}
		year, _ := strconv.Atoi(m.PublishedYear)
		item := catalog.Item{ID: b.ID, Title: m.Title, Year: year, Author: m.AuthorName, Narrator: m.NarratorName, Series: m.SeriesName, Language: m.Language, Abridged: m.Abridged}
		if asin := strings.TrimSpace(m.ASIN); asin != "" {
			item.IDs = append(item.IDs, "asin://"+asin)
		}
		if isbn := strings.TrimSpace(m.ISBN); isbn != "" {
			item.IDs = append(item.IDs, "isbn://"+isbn)
		}
		page.Items = append(page.Items, item)
	}
	// Book libraries can contain ebook-only pages. Advance by raw rows.
	if next := offset + n; next < *doc.Total {
		page.Next = &next
	}
	return page, nil
}
