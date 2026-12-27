package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachedShowPoster(t *testing.T) {
	dir := t.TempDir()
	s, e := openService(dir, "")
	if e != nil {
		t.Fatal(e)
	}
	id := "UCBHGZpDF2fsqPIPi0pNyuTg"
	s.state.Shows[id] = Show{ID: id, Title: "Pivot", Episodes: []Episode{{ID: "AbCdEf12345", Title: "Test", Season: 1, Index: 298}}}
	s.publish()
	s.extractor = filepath.Join(dir, "yt-dlp")
	if e = os.WriteFile(s.extractor, []byte(`#!/bin/sh
echo '{"id":"UCBHGZpDF2fsqPIPi0pNyuTg","thumbnails":[{"url":"//yt3.ggpht.com/avatar","width":900,"height":900},{"url":"https://example.org/no","width":1200,"height":1200}]}'
`), 0700); e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/tv/library/metadata/show_"+id+"/images", nil))
	if !strings.Contains(w.Body.String(), "coverPoster") || !strings.Contains(w.Body.String(), "https://yt3.ggpht.com/avatar") {
		t.Fatal(w.Body.String())
	}
	next, e := openService(dir, "")
	if e != nil {
		t.Fatal(e)
	}
	show := next.state.Shows[id]
	if show.Poster == "" || len(show.Episodes) != 1 || show.Episodes[0].Index != 298 {
		t.Fatal(show)
	}
}
func TestLiveArtwork(t *testing.T) {
	path := os.Getenv("PODMETA_TEST_EXTRACTOR")
	if path == "" {
		t.Skip()
	}
	s, e := openService(t.TempDir(), "")
	if e != nil {
		t.Fatal(e)
	}
	s.extractor = path
	id := s.exactChannel(context.Background(), "Pivot With Kara Swisher And Scott Galloway")
	if id != "UCBHGZpDF2fsqPIPi0pNyuTg" {
		t.Fatal("channel", id)
	}
	result := ask(t, s, `{"type":2,"title":"Pivot With Kara Swisher And Scott Galloway","guid":"youtube://UCBHGZpDF2fsqPIPi0pNyuTg"}`)
	if !strings.Contains(result, `"thumb":"https://`) {
		t.Fatal("missing thumb")
	}
	resp, e := http.Get(s.state.Shows[id].Poster)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		t.Fatal(resp.Status)
	}
}
