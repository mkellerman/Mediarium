package plex

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rdborg/mediarium/internal/catalog"
)

type transportFunc func(*http.Request) *http.Response

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const address = "https://example.plex.direct:32400"

func TestMetadataOnly(t *testing.T) {
	ctx := context.Background()
	calls := 0
	rt := transportFunc(func(r *http.Request) *http.Response {
		calls++
		if r.Method != "GET" || r.URL.Host != "example.plex.direct:32400" || strings.Contains(r.URL.String(), "secret") {
			t.Fatal("unexpected request")
		}
		token := r.Header.Get("X-Plex-Token")
		if r.URL.Path == "/identity" {
			if token != "" {
				t.Fatal("token before verification")
			}
			return reply(200, `{"MediaContainer":{"machineIdentifier":"friend"}}`)
		}
		if token != "secret" {
			t.Fatal("wrong server token")
		}
		switch r.URL.Path {
		case "/library/sections":
			return reply(200, `{"MediaContainer":{"size":3,"Directory":[{"key":"2","type":"show","title":"TV"},{"key":"3","type":"movie","title":"Films"},{"key":"4","type":"artist"}]}}`)
		case "/library/sections/2/all":
			if r.URL.Query().Get("type") != "4" {
				t.Fatal("expected episodes")
			}
			return reply(200, `{"MediaContainer":{"offset":0,"size":1,"totalSize":2,"Metadata":[{"type":"episode","ratingKey":"44","title":"Pilot","grandparentTitle":"Example","parentIndex":0,"index":1,"Guid":[{"id":"tvdb://45"}],"Media":[{"videoResolution":"1080","Part":[{"file":"secret path"}]}]}]}}`)
		case "/library/sections/3/all":
			if r.URL.Query().Get("type") != "1" {
				t.Fatal("expected movies")
			}
			return reply(200, `{"MediaContainer":{"size":1,"Metadata":[{"type":"movie","ratingKey":"6","Guid":[{"id":"tmdb://7"}],"Media":[{"videoResolution":"4k"},{"videoResolution":"720"}]}]}}`)
		default:
			t.Fatal("unexpected endpoint")
		}
		return nil
	})
	p, err := connect(ctx, "friend", "secret", []string{address}, rt)
	if err != nil {
		t.Fatal(err)
	}
	libs, err := p.Libraries(ctx)
	if err != nil || len(libs) != 2 {
		t.Fatal(libs, err)
	}
	tv, err := p.Browse(ctx, libs[0], 0)
	if err != nil || len(tv.Items) != 1 || tv.Next == nil || *tv.Next != 1 {
		t.Fatal(tv, err)
	}
	ep := tv.Items[0]
	if *ep.Season != 0 || *ep.Episode != 1 || ep.Series != "Example" || ep.IDs[0] != "tvdb://45" {
		t.Fatal(ep)
	}
	b, _ := json.Marshal(tv)
	if strings.Contains(string(b), "secret") {
		t.Fatal("private data exposed")
	}
	movies, err := p.Browse(ctx, libs[1], 0)
	if err != nil || len(movies.Items) != 1 || len(movies.Items[0].Versions) != 2 || movies.Items[0].IDs[0] != "tmdb://7" || calls != 4 {
		t.Fatal(movies, err)
	}
}

func TestNoCredentialsToWrongServerOrRedirect(t *testing.T) {
	calls := 0
	rt := transportFunc(func(r *http.Request) *http.Response {
		calls++
		if r.Header.Get("X-Plex-Token") != "" || r.URL.Path != "/identity" {
			t.Fatal("unexpected credential or endpoint")
		}
		if calls == 1 {
			return reply(200, `{"MediaContainer":{"machineIdentifier":"other"}}`)
		}
		res := reply(302, "")
		res.Header.Set("Location", "https://elsewhere.invalid/")
		return res
	})
	_, err := connect(context.Background(), "friend", "secret", []string{"http://host.plex.direct", "https://wrong.invalid", address, address}, rt)
	if err == nil || calls != 2 {
		t.Fatal(err, calls)
	}
}

func TestUnknownIsNotEmpty(t *testing.T) {
	for _, body := range []string{"broken", "{}", `{"MediaContainer":{"size":0,"totalSize":5}}`, `{"MediaContainer":{"size":1}}`} {
		p := provider{base: address, client: &http.Client{Transport: transportFunc(func(*http.Request) *http.Response { return reply(200, body) })}}
		if _, err := p.Browse(context.Background(), catalog.Library{ID: "1", Kind: "movie"}, 0); err == nil {
			t.Fatal(body)
		}
	}
}

func TestDownloadPermissionHint(t *testing.T) {
	for _, v := range []string{"true", "false", "null"} {
		rt := transportFunc(func(r *http.Request) *http.Response {
			if r.Method != "GET" || r.URL.Path != "/" || r.Header.Get("X-Plex-Token") != "server-only" {
				t.Fatal("unexpected permission request")
			}
			return reply(200, `{"MediaContainer":{"allowSync":`+v+`}}`)
		})
		hint := DownloadPermission(t.Context(), &provider{client: &http.Client{Transport: rt}, base: address, token: "server-only"})
		if v == "null" && hint != nil || v != "null" && (hint == nil || *hint != (v == "true")) {
			t.Fatal(v, hint)
		}
	}
}
