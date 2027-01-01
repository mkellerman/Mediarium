package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewAudiobookshelfScopesAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shelves.json")
	if err := os.WriteFile(path, []byte(`[
 {"ownerId":7,"id":"a","name":"Example","url":"https://secret.invalid","token":"secret"},
 {"ownerId":8,"id":"b","name":"private","url":"https://secret.invalid","token":"secret"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		uid   int64
		query string
		code  int
	}{
		{0, "", 401}, {7, "", 200}, {7, "?server=b", 404}, {7, "?server=a&library=1&offset=1", 400}, {7, "?library=1", 400},
	} {
		w := httptest.NewRecorder()
		shelfPreview(w, httptest.NewRequest("GET", "/api/audiobookshelf-preview"+tc.query, nil), tc.uid, path)
		body := w.Body.String()
		if w.Code != tc.code || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || strings.Contains(body, "secret") || strings.Contains(body, "private") || tc.code == 200 && !strings.Contains(body, "Example") {
			t.Fatal(w.Code, body)
		}
	}
}
