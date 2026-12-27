package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPodcastFeed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "feeds.json"), []byte(`{"My Podcast":"https://feeds.example.org/rss"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openService(dir, "key")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.youtube.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Host != "feeds.example.org" || req.Header.Get("X-Goog-Api-Key") != "" {
			t.Fatal("unexpected request")
		}
		return response(`<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Podcast</title><item><title>Example</title><guid>ep1</guid><itunes:season>2</itunes:season><itunes:episode>4</itunes:episode><itunes:duration>1:03</itunes:duration><description>&lt;b&gt;Notes&lt;/b&gt;</description></item></channel></rss>`), nil
	})
	for i := 0; i < 2; i++ {
		got := ask(t, s, `{"type":4,"grandparentTitle":"My Podcast","parentIndex":2,"index":4}`)
		if !strings.Contains(got, "Notes") || !strings.Contains(got, "63000") {
			t.Fatal(got)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
