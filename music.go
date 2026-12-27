package main

// Experimental adapter. Keep the assumed Music wire contract isolated from TV.
// Until Plex publishes its Music provider schema, this is strictly opt-in.
import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const musicAgent = "tv.plex.agents.custom.kladhest.podmeta.music"
const (
	artistType = 8
	albumType  = 9
	trackType  = 10
)

type musicPreview struct {
	mu      sync.Mutex
	feeds   map[string]string
	file    string
	state   stored
	catalog *catalog
}

func openMusic(dir string) (*musicPreview, error) {
	feeds, err := loadFeeds(filepath.Join(dir, "audio-feeds.json"))
	if err != nil {
		return nil, err
	}
	m := &musicPreview{feeds: feeds, file: filepath.Join(dir, "music-cache.json"), state: stored{Shows: map[string]Show{}, Updated: map[string]time.Time{}}}
	if err = read(m.file, &m.state); err != nil {
		return nil, err
	}
	if m.state.Shows == nil || m.state.Updated == nil {
		return nil, fmt.Errorf("invalid music cache")
	}
	for key, s := range m.state.Shows {
		if feeds[norm(s.Title)] == "" {
			delete(m.state.Shows, key)
		}
	}
	m.catalog = musicCatalog(m.state.Shows)
	return m, nil
}

func musicNode(kind, id, title string) obj {
	n := node(kind, id, title)
	n["guid"] = musicAgent + "://" + kind + "/" + id
	if kind == "track" {
		n["key"] = prefix + id
		n["subtype"] = "podcast"
	}
	return n
}

func musicCatalog(shows map[string]Show) *catalog {
	c := &catalog{nodes: map[string]obj{}, children: map[string][]obj{}, identifier: musicAgent}
	for _, show := range shows {
		aid := "artist_" + show.ID
		artist := musicNode("artist", aid, show.Title)
		artist["summary"] = show.Summary
		picture(artist, "thumb", show.Poster)
		c.nodes[aid] = artist
		c.children[""] = append(c.children[""], artist)
		for _, ep := range show.Episodes {
			albumID := fmt.Sprintf("album_%s_%d", show.ID, ep.Season)
			album := c.nodes[albumID]
			if album == nil {
				title := fmt.Sprintf("%s - %d", show.Title, ep.Season)
				album = musicNode("album", albumID, title)
				album["year"] = ep.Season
				album["studio"] = show.Studio
				album["summary"] = show.Summary
				parent(album, artist, "parent")
				picture(album, "thumb", show.Poster)
				c.nodes[albumID] = album
				c.children[aid] = append(c.children[aid], album)
			}
			tid := "track_" + show.ID + "_" + ep.ID
			track := musicNode("track", tid, ep.Title)
			track["index"] = ep.Index
			track["summary"] = ep.Summary
			if ep.Date != "" {
				track["originallyAvailableAt"] = ep.Date
			}
			if ep.Seconds > 0 {
				track["duration"] = ep.Seconds * 1000
			}
			picture(track, "thumb", first(ep.Thumb, show.Poster))
			parent(track, album, "parent")
			parent(track, artist, "grandparent")
			c.nodes[tid] = track
			c.children[albumID] = append(c.children[albumID], track)
		}
	}
	return c
}

func (m *musicPreview) refresh(ctx context.Context, s *service, title string) {
	key := norm(title)
	feed := m.feeds[key]
	if feed == "" {
		return
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	if time.Since(m.state.Updated[id]) < 4*time.Hour {
		return
	}
	show := s.podcast(ctx, title, id, feed)
	if show.Title == "" {
		return
	}
	// Audio albums follow publication years, with stable track numbers across refreshes.
	for i := range show.Episodes {
		ep := &show.Episodes[i]
		ep.Index = 0
		ep.Season = 1
		if date, err := time.Parse(time.DateOnly, ep.Date); err == nil {
			ep.Season = date.Year()
		}
	}
	merged, err := merge(m.state.Shows[id], show)
	if err != nil {
		return
	}
	m.state.Shows[id] = merged
	m.state.Updated[id] = time.Now()
	m.catalog = musicCatalog(m.state.Shows)
	data, err := json.Marshal(m.state)
	if err != nil || atomicFile(m.file, data) != nil {
		log.Print("Could not save preview music cache")
	}
}

func (m *musicPreview) serve(s *service, w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.URL.Path == "/music" || r.URL.Path == "/music/" {
		desc := provider()
		item := desc["MediaProvider"].(obj)
		item["identifier"] = musicAgent
		item["title"] = "PodMeta Music (preview)"
		types := []obj{}
		for _, v := range []int{artistType, albumType, trackType} {
			types = append(types, obj{"type": v, "Scheme": []obj{{"scheme": musicAgent}}})
		}
		item["Types"] = types
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(desc)
		return
	}
	if r.URL.Path != "/music"+prefix+"matches" {
		if !strings.HasPrefix(r.URL.Path, "/music"+prefix) {
			http.NotFound(w, r)
			return
		}
		http.StripPrefix("/music", m.catalog).ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var q match
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&q) != nil {
		http.Error(w, "invalid match", 400)
		return
	}
	artist := q.Title
	if q.Type == albumType {
		artist = q.ParentTitle
	}
	if q.Type == trackType {
		artist = q.GrandparentTitle
	}
	if q.Guid == "" && len(artist) <= 240 && q.Type >= artistType && q.Type <= trackType {
		m.refresh(r.Context(), s, artist)
	}
	rows := []obj{}
	kind := map[int]string{artistType: "artist", albumType: "album", trackType: "track"}[q.Type]
	for _, n := range m.catalog.nodes {
		if n["type"] != kind {
			continue
		}
		if q.Guid != "" {
			if n["guid"] == q.Guid {
				rows = append(rows, n)
			}
			continue
		}
		if norm(artist) == "" || norm(n["title"].(string)) != norm(q.Title) {
			continue
		}
		if q.Type == albumType && (norm(n["parentTitle"].(string)) != norm(artist) || q.Year != 0 && n["year"] != q.Year) {
			continue
		}
		if q.Type == trackType && (norm(n["grandparentTitle"].(string)) != norm(artist) || q.ParentTitle != "" && norm(n["parentTitle"].(string)) != norm(q.ParentTitle) || q.Date != "" && n["originallyAvailableAt"] != q.Date) {
			continue
		}
		rows = append(rows, n)
	}
	if len(rows) > 1 && q.Manual != 1 {
		rows = nil
	}
	m.catalog.respond(w, rows, "Metadata", q.IncludeChildren == 1 || r.URL.Query().Get("includeChildren") == "1")
}
