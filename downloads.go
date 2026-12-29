package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Read only the administrator-configured file, never a path supplied by Plex.
func (s *service) watchDownloads() {
	dir := os.Getenv("ARR_METADATA_DIR")
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "podarr.json")
	var last os.FileInfo
	reload := func() {
		info, err := os.Stat(path)
		if err != nil {
			log.Print("Metadata catalog: ", err)
			return
		}
		if last != nil && os.SameFile(last, info) && last.ModTime() == info.ModTime() && last.Size() == info.Size() {
			return
		}
		if !info.Mode().IsRegular() {
			log.Print("Expected a regular metadata catalog")
			return
		}
		f, err := os.Open(path)
		if err != nil {
			log.Print(err)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 64<<20+1))
		if err != nil || len(data) > 64<<20 {
			log.Print("Cannot read metadata catalog (64 MiB limit)")
			return
		}
		if err = s.importDownloads(data); err != nil {
			log.Print("Metadata catalog: ", err)
			return
		}
		last = info
	}
	reload()
	go func() {
		for {
			time.Sleep(30 * time.Second)
			reload()
		}
	}()
}

func catalogImage(raw string) string {
	n := obj{}
	picture(n, "thumb", raw)
	link, _ := n["thumb"].(string)
	return link
}

func (s *service) importDownloads(data []byte) error {
	var shows []Show
	if err := json.Unmarshal(data, &shows); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	local := map[string]bool{}
	aliases := map[string]string{}
	videos := map[string]string{}
	nextShows := map[string]Show{}
	for k, v := range s.state.Shows {
		nextShows[k] = v
	}
	for _, show := range shows {
		if !(channelID.MatchString(show.ID) || playlistID.MatchString(show.ID) || strings.HasPrefix(show.ID, "yt_")) || len(show.Episodes) == 0 {
			continue
		}
		show.Poster = catalogImage(show.Poster)
		show.Art = catalogImage(show.Art)
		ids := map[string]bool{}
		for i, ep := range show.Episodes {
			if !video.MatchString(ep.ID) {
				return fmt.Errorf("invalid exported video ID")
			}
			ids[ep.ID] = true
			show.Episodes[i].Thumb = catalogImage(ep.Thumb)
		}
		// An earlier oEmbed match may already own the Plex GUID. Require both
		// the same show name and a common video before reusing a fallback key.
		if _, ok := nextShows[show.ID]; !ok {
			for key, prev := range s.state.Shows {
				if !strings.HasPrefix(key, "yt_") || norm(prev.Title) != norm(show.Title) {
					continue
				}
				for _, ep := range prev.Episodes {
					if ids[ep.ID] {
						aliases[show.ID] = key
						show.ID = key
						break
					}
				}
				if show.ID == key {
					break
				}
			}
		}
		old := nextShows[show.ID]
		show.Title = first(old.Title, show.Title)
		show.Poster = first(old.Poster, show.Poster)
		show.Summary = first(old.Summary, show.Summary)
		show.Art = first(old.Art, show.Art)
		next, err := merge(old, show)
		if err != nil {
			log.Printf("Skipping local show %q: %v", show.ID, err)
			continue
		}
		nextShows[next.ID] = next
		local["show_"+next.ID] = true
		for id := range ids {
			if prev, seen := videos[id]; seen && prev != next.ID {
				videos[id] = ""
			} else {
				videos[id] = next.ID
			}
			local["episode_"+next.ID+"_"+id] = true
		}
	}
	s.state.Shows = nextShows
	s.downloadVideos = videos
	s.downloadKeys = local
	s.downloadAliases = aliases
	s.current.Store(build(s.state.Shows))
	log.Printf("Loaded podarr catalog (%d series supplied)", len(shows))
	return nil
}
