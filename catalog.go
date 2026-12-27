package main

import (
	"fmt"

	"path/filepath"
	"regexp"

	"strings"
	"time"
)

type Show struct {
	ID, Title, Summary, Poster, Art, Studio string
	Year                                    int
	Episodes                                []Episode
}
type Episode struct {
	ID, Title, Summary, Date, Thumb string
	Season, Index, Seconds          int
}

var video = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")
var identity = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var numbered = regexp.MustCompile("(?i)S([0-9]{1,4})E([0-9]{1,6})")

func first(args ...string) string {
	for _, v := range args {
		if v != "" {
			return v
		}
	}
	return ""
}
func merge(old, s Show) (Show, error) {
	if !identity.MatchString(s.ID) || s.Title == "" {
		return s, fmt.Errorf("invalid series ID or title")
	}
	used := map[[2]int]string{}
	maxIndex := map[int]int{}
	byID := map[string]int{}
	s.Summary = first(s.Summary, old.Summary)
	s.Poster = first(s.Poster, old.Poster)
	s.Art = first(s.Art, old.Art)
	s.Studio = first(s.Studio, old.Studio)
	if s.Year == 0 {
		s.Year = old.Year
	}
	all := append([]Episode{}, old.Episodes...)
	for i, v := range all {
		byID[v.ID] = i
	}
	for _, v := range s.Episodes {
		if !video.MatchString(v.ID) && !(strings.HasPrefix(v.ID, "rss_") && identity.MatchString(v.ID)) {
			return s, fmt.Errorf("invalid video ID for %s", s.ID)
		}
		if i, ok := byID[v.ID]; ok {
			prev := all[i]
			v.Index = prev.Index
			v.Season = prev.Season
			v.Title = first(v.Title, prev.Title)
			v.Summary = first(v.Summary, prev.Summary)
			v.Date = first(v.Date, prev.Date)
			v.Thumb = first(v.Thumb, prev.Thumb)
			if v.Seconds == 0 {
				v.Seconds = prev.Seconds
			}
			all[i] = v
		} else {
			byID[v.ID] = len(all)
			all = append(all, v)
		}
	}
	for i := range all {
		v := &all[i]
		if v.Title == "" || v.Index < 0 || v.Season < 0 {
			return s, fmt.Errorf("invalid episode %s", v.ID)
		}
		date, err := time.Parse(time.DateOnly, v.Date)
		if v.Date != "" && err != nil {
			return s, fmt.Errorf("invalid date for %s", v.ID)
		}
		if v.Season == 0 {
			v.Season = date.Year()
		}
		if v.Index > 0 {
			pos := [2]int{v.Season, v.Index}
			if used[pos] != "" {
				return s, fmt.Errorf("conflicting episode positions in %s", s.ID)
			}
			used[pos] = v.ID
			maxIndex[v.Season] = max(maxIndex[v.Season], v.Index)
		}
	}
	for i := range all {
		v := &all[i]
		if v.Index == 0 {
			maxIndex[v.Season]++
			v.Index = maxIndex[v.Season]
		}
	}
	s.Episodes = all
	return s, nil
}

// Read only exported public metadata. Never pass downloader URLs or headers to Plex.
func enrich(dir string, shows map[string]Show) error {
	for _, s := range shows {
		for i := range s.Episodes {
			ep := &s.Episodes[i]
			var info struct {
				ID, Title, Description, Thumbnail string
				UploadDate                        string `json:"upload_date"`
				Duration                          float64
			}
			if e := read(filepath.Join(dir, "info", ep.ID+".info.json"), &info); e != nil {
				return fmt.Errorf("info for %s: %w", ep.ID, e)
			}
			if info.ID == "" {
				continue
			}
			if info.ID != ep.ID {
				return fmt.Errorf("sidecar ID mismatch for %s", ep.ID)
			}
			ep.Summary = first(ep.Summary, info.Description)
			ep.Thumb = first(ep.Thumb, info.Thumbnail)
			if ep.Seconds == 0 {
				ep.Seconds = int(info.Duration)
			}
			if ep.Date == "" {
				if t, e := time.Parse("20060102", info.UploadDate); e == nil {
					ep.Date = t.Format(time.DateOnly)
				}
			}
		}
	}
	return nil
}
