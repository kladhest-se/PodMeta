package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type artEntry struct {
	ID, Title, Description, Thumbnail string
	Thumbnails                        []struct {
		ID, URL       string
		Width, Height int
	}
	Entries []struct{ ID, Title string }
}

func (s *service) flatInfo(ctx context.Context, target, limit string) artEntry {
	if !s.hasExtractor() {
		return artEntry{}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.extractor, "--ignore-config", "--no-plugin-dirs", "--no-cache-dir", "--flat-playlist", "--playlist-end", limit, "--socket-timeout", "3", "--retries", "0", "--extractor-retries", "0", "--dump-single-json", "--", target)
	cmd.Env = toolEnv(filepath.Dir(s.extractor))
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	var doc artEntry
	if err != nil || json.Unmarshal(data, &doc) != nil {
		return artEntry{}
	}
	return doc
}

func (s *service) exactChannel(ctx context.Context, title string) string {
	doc := s.flatInfo(ctx, "https://www.youtube.com/results?search_query="+url.QueryEscape(title)+"&sp=EgIQAg%253D%253D", "10")
	id := ""
	for _, v := range doc.Entries {
		if channelID.MatchString(v.ID) && norm(v.Title) == norm(title) {
			if id != "" && id != v.ID {
				return ""
			}
			id = v.ID
		}
	}
	return id
}

func safeArtwork(raw string) string {
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	n := obj{}
	picture(n, "thumb", raw)
	link, _ := n["thumb"].(string)
	return link
}

func (s *service) seriesArt(ctx context.Context, id string) Show {
	target := "https://www.youtube.com/channel/" + id + "/videos"
	if playlistID.MatchString(id) {
		target = "https://www.youtube.com/playlist?list=" + id
	} else if !channelID.MatchString(id) {
		return Show{}
	}
	d := s.flatInfo(ctx, target, "1")
	if d.ID != id {
		return Show{}
	}
	show := Show{ID: id, Title: d.Title, Summary: d.Description, Poster: safeArtwork(d.Thumbnail)}
	best := -1
	for _, t := range d.Thumbnails {
		link := safeArtwork(t.URL)
		if link == "" {
			continue
		}
		if strings.Contains(t.ID, "banner") {
			show.Art = link
			continue
		}
		score := t.Width
		if t.Width > 0 && t.Width == t.Height {
			score += 10000
		} else if t.ID == "avatar_uncropped" {
			score += 9000
		}
		if score > best {
			best = score
			show.Poster = link
		}
	}
	return show
}

// Repair cached shows on a metadata refresh, even during the normal match TTL.
func (s *service) repairArt(ctx context.Context, key string) {
	if !strings.HasPrefix(key, "show_") || !s.hasExtractor() {
		return
	}
	id := strings.TrimPrefix(key, "show_")
	if !channelID.MatchString(id) && !playlistID.MatchString(id) {
		return
	}
	s.mu.Lock()
	show, ok := s.state.Shows[id]
	stamp := "poster/" + id
	if !ok || safeArtwork(show.Poster) != "" || time.Now().Before(s.misses[stamp]) {
		s.mu.Unlock()
		return
	}
	s.misses[stamp] = time.Now().Add(5 * time.Minute)
	s.mu.Unlock()
	art := s.seriesArt(ctx, id)
	if art.Poster == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	show, ok = s.state.Shows[id]
	if !ok || safeArtwork(show.Poster) != "" {
		return
	}
	show.Poster = art.Poster
	show.Art = first(show.Art, art.Art)
	show.Summary = first(show.Summary, art.Summary)
	s.state.Shows[id] = show
	delete(s.misses, stamp)
	s.publish()
}
