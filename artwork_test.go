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
	if !strings.Contains(result, `"type":"coverPoster"`) || !strings.Contains(result, `"thumb":"https://`) {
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

func TestInlinePlexArtwork(t *testing.T) {
	const poster = "https://yt3.googleusercontent.com/avatar"
	const shot = "https://i.ytimg.com/vi/AbCdEf12345/hqdefault.jpg"
	c := build(map[string]Show{"pivot": {ID: "pivot", Title: "Pivot", Poster: poster, Episodes: []Episode{{ID: "AbCdEf12345", Season: 1, Index: 298, Thumb: shot}}}})
	for _, key := range []string{"show_pivot", "season_pivot_1", "episode_pivot_AbCdEf12345"} {
		n := c.nodes[key]
		kind, link := "coverPoster", poster
		if n["type"] == "episode" {
			kind, link = "snapshot", shot
			if n["grandparentThumb"] != poster || n["parentThumb"] != poster {
				t.Fatal(n)
			}
		}
		images, _ := n["Image"].([]obj)
		if len(images) != 1 || images[0]["type"] != kind || images[0]["url"] != link || n["thumb"] != link {
			t.Fatal(n)
		}
	}
}
