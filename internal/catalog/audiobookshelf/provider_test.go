package audiobookshelf

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rdborg/mediarium/internal/catalog"
)

type inMemory http.HandlerFunc

func (h inMemory) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h(w, r)
	return w.Result(), nil
}
func fixture(t *testing.T, h http.HandlerFunc) *provider {
	t.Helper()
	p, err := New("https://example.invalid/shelf/", "fixture-token")
	if err != nil {
		t.Fatal(err)
	}
	a := p.(*provider)
	a.client.Transport = inMemory(h)
	return a
}

func TestReadOnlyMixedShelf(t *testing.T) {
	p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer fixture-token" || strings.Contains(r.RequestURI, "fixture-token") {
			t.Error("unexpected request")
		}
		switch r.URL.Path {
		case "/shelf/api/libraries":
			fmt.Fprint(w, `{"libraries":[{"id":"book-1","name":"Books","mediaType":"book"},{"id":"p","mediaType":"podcast"}]}`)
		case "/shelf/api/libraries/book-1/items":
			q := r.URL.Query()
			if q.Get("minified") != "1" || q.Get("limit") != "25" {
				t.Error("not bounded")
			}
			if q.Get("page") == "0" {
				ebook := `{"id":"ebook","libraryId":"book-1","mediaType":"book","media":{"numAudioFiles":0}}`
				fmt.Fprintf(w, `{"offset":0,"total":28,"results":[%s]}`, strings.Repeat(ebook+",", 24)+ebook)
				return
			}
			if q.Get("page") != "1" {
				t.Error("unexpected page")
			}
			fmt.Fprint(w, `{"offset":25,"total":28,"results":[
 {"id":"gone","libraryId":"book-1","mediaType":"book","isMissing":true},
 {"id":"bad","libraryId":"book-1","mediaType":"book","isInvalid":true},
 {"id":"b","libraryId":"book-1","mediaType":"book","path":"private path","media":{"numAudioFiles":3,"metadata":{"title":"Example","seriesName":"Examples","authorName":"A","narratorName":"N","language":"fr","publishedYear":"2021","asin":"ASIN1","isbn":"ISBN1","abridged":false}}}]}`)
		default:
			t.Error("unexpected endpoint")
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	libs, err := p.Libraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].Kind != "audiobook" {
		t.Fatal(libs, err)
	}
	first, err := p.Browse(ctx, libs[0], 0)
	if err != nil || len(first.Items) != 0 || first.Next == nil || *first.Next != 25 {
		t.Fatal(first, err)
	}
	second, err := p.Browse(ctx, libs[0], *first.Next)
	if err != nil || len(second.Items) != 1 || second.Next != nil {
		t.Fatal(second, err)
	}
	i := second.Items[0]
	if i.Author != "A" || i.Narrator != "N" || i.Series != "Examples" || i.Year != 2021 || i.Language != "fr" || i.Abridged == nil || *i.Abridged || strings.Join(i.IDs, ",") != "asin://ASIN1,isbn://ISBN1" {
		t.Fatal(i)
	}
	data, _ := json.Marshal(second)
	if strings.Contains(string(data), "private") {
		t.Fatal("leaked a file path")
	}
}

func TestRefuseUnsafeSources(t *testing.T) {
	for _, s := range []string{"http://example.org", "https://user@example.org", "https://example.org/?token=x", "https://example.org/#fragment"} {
		if _, err := New(s, "x"); err == nil {
			t.Fatal(s)
		}
	}
	p := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected network call") })
	for _, id := range []string{"../me", "a/b", "%2f", "."} {
		if _, err := p.Browse(context.Background(), catalog.Library{ID: id, Kind: "audiobook"}, 0); err == nil {
			t.Fatal(id)
		}
	}
}

func TestFailuresAreNotEmptyShelves(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{
		{401, "secret"}, {403, "secret"}, {302, ""}, {200, "{}"}, {200, `{"offset":0,"total":7,"results":[]}`},
		{200, `{"offset":0,"total":1,"results":[{"libraryId":"x","id":"b","mediaType":"book","media":{}}]}`},
		{200, `{"offset":0,"total":1,"results":[{"libraryId":"other","id":"b","mediaType":"book","media":{"numAudioFiles":1}}]}`},
	} {
		p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/redirect" {
				t.Error("followed redirect")
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(tc.code)
			fmt.Fprint(w, tc.body)
		})
		_, err := p.Browse(context.Background(), catalog.Library{ID: "x", Kind: "audiobook"}, 0)
		if err != unavailable {
			t.Fatal(tc, err)
		}
	}
}
