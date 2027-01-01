package plex

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthorizedImport(t *testing.T) {
	ctx := t.Context()
	grant := "true"
	code := 200
	data := "\x1a\x45\xdf\xa3" + strings.Repeat("x", 28)
	body := data
	rt := transportFunc(func(r *http.Request) *http.Response {
		if r.Method != "GET" || r.Header.Get("X-Plex-Token") != "scoped" || strings.Contains(r.URL.String(), "scoped") {
			t.Fatal("credentials or method")
		}
		switch r.URL.Path {
		case "/":
			return reply(200, `{"MediaContainer":{"allowSync":`+grant+`}}`)
		case "/library/metadata/3":
			return reply(200, `{"MediaContainer":{"Metadata":[{"ratingKey":"3","type":"show","librarySectionID":"2","Guid":[{"id":"tmdb://9"}]}]}}`)
		case "/library/metadata/4", "/library/metadata/5":
			item := `"ratingKey":"4","type":"episode","parentIndex":1,"index":2,"grandparentRatingKey":"3"`
			if r.URL.Path == "/library/metadata/5" {
				item = `"ratingKey":"5","type":"movie","Guid":[{"id":"tmdb://9"}]`
			}
			return reply(200, `{"MediaContainer":{"Metadata":[{`+item+`,"librarySectionID":2,"Media":[{"videoResolution":"1080","Part":[{"key":"/library/parts/10/20/file.mkv","size":32}]}]}]}}`)
		case "/library/parts/10/20/file.mkv":
			if r.URL.RawQuery != "download=1" {
				t.Fatal("wrong request")
			}
			response := reply(code, body)
			response.ContentLength = -1
			return response
		}
		t.Fatal("unexpected endpoint")
		return nil
	})
	p := &provider{base: address, token: "scoped", client: &http.Client{Transport: rt}}
	var f File
	for _, target := range []Target{{Kind: "movie", Item: "5", TMDB: 9, Section: "2"}, {Kind: "episode", Item: "4", TMDB: 9, Section: "2", Season: 1, Episode: 2}} {
		var err error
		f, err = Resolve(ctx, p, target)
		if err != nil || f.Size != 32 || f.Resolution != "1080p" {
			t.Fatal(err, f)
		}
		dir := t.TempDir()
		if e := Transfer(ctx, p, f, dir, nil); e != nil {
			t.Fatal(e)
		}
		if b, e := os.ReadFile(filepath.Join(dir, "video.mkv")); e != nil || string(b) != data {
			t.Fatal(e)
		}
		target.TMDB++
		if _, err = Resolve(ctx, p, target); err == nil {
			t.Fatal("wrong ID accepted")
		}
	}
	for _, grant = range []string{"false", "null"} {
		if _, err := Resolve(ctx, p, Target{}); err != ErrPermission {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		status int
		data   string
	}{{403, data}, {200, data[:17]}, {200, data + "!"}, {200, strings.Repeat("x", 32)}, {302, data}} {
		code, body = tc.status, tc.data
		if Transfer(ctx, p, f, dir, nil) == nil {
			t.Fatal(tc)
		}
		if files, _ := os.ReadDir(dir); len(files) > 0 {
			t.Fatal("leftover files")
		}
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if Transfer(c, p, f, dir, nil) == nil {
		t.Fatal("cancellation ignored")
	}
}
