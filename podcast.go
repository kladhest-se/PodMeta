package main

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Feed URLs come only from the administrator's local file, never Plex requests.
func loadFeeds(file string) (map[string]string, error) {
	var config map[string]string
	if err := read(file, &config); err != nil {
		return nil, err
	}
	feeds := map[string]string{}
	for title, raw := range config {
		u, err := url.Parse(raw)
		k := norm(title)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || k == "" || feeds[k] != "" {
			return nil, fmt.Errorf("invalid feed URL or duplicate title for %q", title)
		}
		feeds[k] = raw
	}
	return feeds, nil
}

type feedImage struct {
	Href string `xml:"href,attr"`
	URL  string `xml:"url"`
}
type episodeFeed struct {
	Title       string      `xml:"title"`
	Description string      `xml:"description"`
	Author      string      `xml:"author"`
	Images      []feedImage `xml:"image"`
	Items       []struct {
		Title       string    `xml:"title"`
		GUID        string    `xml:"guid"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Pub         string    `xml:"pubDate"`
		Number      int       `xml:"episode"`
		Season      int       `xml:"season"`
		Duration    string    `xml:"duration"`
		Image       feedImage `xml:"image"`
		Media       struct {
			URL string `xml:"url,attr"`
		} `xml:"enclosure"`
	} `xml:"item"`
}

var tags = regexp.MustCompile("<[^>]+>")

func summary(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, " "))), " ")
}
func podcastDuration(raw string) int {
	var total int
	for _, part := range strings.Split(raw, ":") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 || n > 864000 || total > 14400 {
			return 0
		}
		total = 60*total + n
	}
	return total
}
func (s *service) podcast(ctx context.Context, title, source, raw string) Show {
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return Show{}
	}
	req.Header.Set("User-Agent", "PodMeta/1.0")
	res, err := s.youtube.client.Do(req)
	if err != nil {
		return Show{}
	}
	defer res.Body.Close()
	var doc struct {
		Channel episodeFeed `xml:"channel"`
	}
	if res.StatusCode != 200 || xml.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&doc) != nil || doc.Channel.Title == "" {
		return Show{}
	}
	ch := doc.Channel
	show := Show{ID: source, Title: title, Studio: ch.Author, Summary: summary(ch.Description)}
	for _, img := range ch.Images {
		show.Poster = first(img.Href, img.URL, show.Poster)
	}
	for _, it := range ch.Items {
		id := first(it.GUID, it.Link, it.Media.URL)
		if it.Title == "" || id == "" {
			continue
		}
		ep := Episode{ID: fmt.Sprintf("rss_%x", sha256.Sum256([]byte(id))), Title: it.Title, Summary: summary(it.Description), Thumb: first(it.Image.Href, show.Poster), Seconds: podcastDuration(it.Duration)}
		if d, e := mail.ParseDate(it.Pub); e == nil {
			ep.Date = d.Format(time.DateOnly)
		}
		if it.Number > 0 {
			ep.Index = it.Number
			ep.Season = max(1, it.Season)
		}
		show.Episodes = append(show.Episodes, ep)
	}
	sort.SliceStable(show.Episodes, func(i, j int) bool { return show.Episodes[i].Date < show.Episodes[j].Date })
	return show
}
