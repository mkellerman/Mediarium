// Package plex reads bounded metadata pages from one selected shared server.
package plex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
)

const pageSize = 25

var unavailable = errors.New("Plex metadata unavailable")

type provider struct {
	base, token string
	client      *http.Client
}

func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return unavailable
	}
	return nil
}

var transport = &http.Transport{DialContext: (&net.Dialer{Control: publicOnly, Timeout: 5 * time.Second}).DialContext, IdleConnTimeout: 30 * time.Second}

// Connect accepts only remote, direct Plex TLS endpoints from plex.tv.
// Confirm identity without credentials before using the per-server token.
func Connect(ctx context.Context, id, token string, addresses []string) (catalog.Provider, error) {
	return connect(ctx, id, token, addresses, transport)
}

func connect(ctx context.Context, id, token string, addresses []string, rt http.RoundTripper) (catalog.Provider, error) {
	if id == "" || token == "" {
		return nil, unavailable
	}
	client := &http.Client{Transport: rt, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, addr := range addresses {
		u, err := url.Parse(addr)
		if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".plex.direct") || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			continue
		}
		p := &provider{base: "https://" + u.Host, client: client}
		c, err := p.get(ctx, "/identity")
		if err == nil && c.Machine == id {
			p.token = token
			return p, nil
		}
	}
	return nil, unavailable
}

// DownloadPermission is only a server hint. Missing flags remain unknown.
func DownloadPermission(ctx context.Context, source catalog.Provider) *bool {
	p, ok := source.(*provider)
	if !ok {
		return nil
	}
	c, err := p.get(ctx, "/")
	if err != nil {
		return nil
	}
	return c.AllowSync
}

type container struct {
	AllowSync *bool  `json:"allowSync"`
	Machine   string `json:"machineIdentifier"`
	Size      *int
	Offset    *int
	TotalSize *int
	Directory []struct{ Key, Title, Type string }
	Metadata  []struct {
		RatingKey, Title, Type, GrandparentTitle, GrandparentRatingKey string
		LibrarySectionID                                               json.Number
		Year                                                           int
		ParentIndex, Index                                             *int
		Guid                                                           []struct{ ID string }
		Media                                                          []struct {
			VideoResolution, VideoCodec, Container string
			Part                                   []struct {
				Key, Container string
				Size           int64
			}
		}
	}
}

func (p *provider) get(ctx context.Context, path string) (container, error) {
	var zero container
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return zero, unavailable
	}
	req.Header.Set("Accept", "application/json")
	if p.token != "" {
		req.Header.Set("X-Plex-Token", p.token)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return zero, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return zero, unavailable
	}
	const limit = 4 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var doc struct{ MediaContainer *container }
	if err != nil || len(b) > limit || json.Unmarshal(b, &doc) != nil || doc.MediaContainer == nil {
		return zero, unavailable
	}
	return *doc.MediaContainer, nil
}

func (p *provider) Libraries(ctx context.Context) ([]catalog.Library, error) {
	c, err := p.get(ctx, "/library/sections")
	if err != nil || c.Size == nil || *c.Size != len(c.Directory) {
		return nil, unavailable
	}
	libs := []catalog.Library{}
	for _, d := range c.Directory {
		kind := map[string]string{"movie": "movie", "show": "episode"}[d.Type]
		if kind != "" {
			libs = append(libs, catalog.Library{ID: d.Key, Name: d.Title, Kind: kind})
		}
	}
	return libs, nil
}

func (p *provider) Browse(ctx context.Context, l catalog.Library, offset int) (catalog.Page, error) {
	return p.browse(ctx, l, offset, pageSize)
}

func (p *provider) BrowseInventory(ctx context.Context, l catalog.Library, offset int) (catalog.Page, error) {
	return p.browse(ctx, l, offset, 100)
}

func (p *provider) browse(ctx context.Context, l catalog.Library, offset, limit int) (catalog.Page, error) {
	var empty catalog.Page
	code := map[string]int{"movie": 1, "episode": 4}[l.Kind]
	key, err := strconv.ParseUint(l.ID, 10, 32)
	if err != nil || key == 0 || code == 0 || offset < 0 || offset > 1_000_000 {
		return empty, unavailable
	}
	path := fmt.Sprintf("/library/sections/%d/all?type=%d&includeGuids=1&X-Plex-Container-Start=%d&X-Plex-Container-Size=%d", key, code, offset, limit)
	c, err := p.get(ctx, path)
	n := len(c.Metadata)
	if err != nil || c.Size == nil || *c.Size != n || n > limit || (offset > 0 && c.Offset == nil) || (c.Offset != nil && *c.Offset != offset) {
		return empty, unavailable
	}
	page := catalog.Page{Items: []catalog.Item{}}
	for _, m := range c.Metadata {
		if m.Type != l.Kind || m.RatingKey == "" {
			return empty, unavailable
		}
		item := catalog.Item{ID: m.RatingKey, Title: m.Title, Year: m.Year, Series: m.GrandparentTitle, Season: m.ParentIndex, Episode: m.Index}
		for _, g := range m.Guid {
			if strings.HasPrefix(g.ID, "tmdb://") || strings.HasPrefix(g.ID, "tvdb://") || strings.HasPrefix(g.ID, "imdb://") {
				item.IDs = append(item.IDs, g.ID)
			}
		}
		for _, v := range m.Media {
			item.Versions = append(item.Versions, catalog.Version{Resolution: v.VideoResolution, Codec: v.VideoCodec, Container: v.Container})
		}
		page.Items = append(page.Items, item)
	}
	next := offset + n
	if c.TotalSize != nil && (*c.TotalSize < next || n == 0 && next < *c.TotalSize) {
		return empty, unavailable
	}
	if (c.TotalSize != nil && next < *c.TotalSize) || (c.TotalSize == nil && n == limit) {
		page.Next = &next
	}
	return page, nil
}
