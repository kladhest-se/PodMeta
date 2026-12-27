package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMusicPreview(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "audio-feeds.json"), []byte(`{"Pivot":"https://feeds.example.org/pivot"}`), 0600); err != nil {
		t.Fatal(err)
	}
	open := func() *service {
		s, err := openService(dir, "key")
		if err != nil {
			t.Fatal(err)
		}
		s.youtube.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Host != "feeds.example.org" || req.Header.Get("X-Goog-Api-Key") != "" {
				t.Fatal("unexpected request")
			}
			return response(`<rss><channel><title>Pivot</title>
 <item><title>Recap</title><guid>two</guid><pubDate>Sat, 03 Jan 2026 10:00:00 GMT</pubDate></item>
 <item><title>Recap</title><guid>one</guid><pubDate>Fri, 03 Jan 2025 10:00:00 GMT</pubDate></item>
 </channel></rss>`), nil
		})
		return s
	}
	call := func(s *service, path, body string, code int) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	t.Setenv("PODMETA_MUSIC_PREVIEW", "0")
	call(open(), "/music", "", 404)
	t.Setenv("PODMETA_MUSIC_PREVIEW", "1")
	s := open()
	if strings.Contains(call(s, "/tv", "", 200), musicAgent) || !strings.Contains(call(s, "/music", "", 200), musicAgent) {
		t.Fatal("provider isolation")
	}
	matchPath := "/music/library/metadata/matches"
	query := func(body string) []obj {
		var result struct{ MediaContainer struct{ Metadata []obj } }
		if err := json.Unmarshal([]byte(call(s, matchPath, body, 200)), &result); err != nil {
			t.Fatal(err)
		}
		return result.MediaContainer.Metadata
	}
	artist := query(`{"type":8,"title":"Pivot","includeChildren":1}`)[0]
	if artist["type"] != "artist" || artist["Children"] == nil {
		t.Fatal(artist)
	}
	album := query(`{"type":9,"title":"Pivot - 2025","parentTitle":"Pivot"}`)[0]
	if album["parentGuid"] != artist["guid"] {
		t.Fatal(album)
	}
	if len(query(`{"type":10,"title":"Recap","grandparentTitle":"Pivot"}`)) != 0 {
		t.Fatal("ambiguous match")
	}
	track := query(`{"type":10,"title":"Recap","parentTitle":"Pivot - 2025","grandparentTitle":"Pivot"}`)[0]
	if track["parentGuid"] != album["guid"] || track["subtype"] != "podcast" {
		t.Fatal(track)
	}
	s = open()
	if !strings.Contains(call(s, "/music"+album["key"].(string), "", 200), track["guid"].(string)) {
		t.Fatal("missing cached children")
	}
	call(s, "/tv"+album["key"].(string), "", 404)
}
