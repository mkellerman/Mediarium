package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rdborg/mediarium/internal/catalog"
	"github.com/rdborg/mediarium/internal/mediaservers"
)

func TestPreviewDiscovery(t *testing.T) {
	no := false
	servers := []mediaservers.PlexResource{
		{ClientIdentifier: "mine", Owned: true},
		{ClientIdentifier: "friend", Name: "Example", AccessToken: "secret", AllowSync: &no, Connections: []mediaservers.PlexConnection{{URI: "secret"}}},
		{ClientIdentifier: "other"},
	}
	for query, status := range map[string]int{"": 200, "?server=mine": 404, "?server=missing": 404, "?library=1": 400, "?server=friend&library=1&offset=-1": 400} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/plex-preview"+query, nil)
		servePlexPreview(r.Context(), w, r, servers)
		body := w.Body.String()
		if w.Code != status || strings.Contains(body, "secret") || strings.Contains(body, "mine") {
			t.Fatal(w.Code, body)
		}
		if query == "" && (!strings.Contains(body, `"allowSync":false`) || !strings.Contains(body, `"allowSync":null`)) {
			t.Fatal(body)
		}
	}
}

type sampleBooks struct{ reads int }

func (*sampleBooks) Libraries(context.Context) ([]catalog.Library, error) {
	return []catalog.Library{{ID: "books", Kind: "audiobook", Name: "Audio"}}, nil
}
func (b *sampleBooks) Browse(_ context.Context, _ catalog.Library, _ int) (catalog.Page, error) {
	b.reads++
	return catalog.Page{Items: []catalog.Item{{ID: "a", Title: "Example", IDs: []string{"asin://sample"}}}}, nil
}

func TestPreviewChecksAccessBeforeBrowse(t *testing.T) {
	books := &sampleBooks{}
	w := httptest.NewRecorder()
	serveCatalog(context.Background(), w, books, "revoked", 0)
	if w.Code != 404 || books.reads != 0 {
		t.Fatal("read a revoked library")
	}
	w = httptest.NewRecorder()
	serveCatalog(context.Background(), w, books, "books", 0)
	if w.Code != 200 || books.reads != 1 || !strings.Contains(w.Body.String(), "asin://sample") {
		t.Fatal(w.Body.String())
	}
}
