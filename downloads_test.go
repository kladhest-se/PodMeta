package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDownloadCatalog(t *testing.T) {
	s, err := openService(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	const id = "yt_8846a352ddd1df0ce3360fcd7f08b559d9b1f8f815a2f6796c1b10040b20402a"
	const channel = "UCBHGZpDF2fsqPIPi0pNyuTg"
	const vid = "qCLEHeEVpFY"
	const poster = "https://yt3.ggpht.com/avatar"
	old := Show{ID: id, Title: "Prof G Markets", Episodes: []Episode{{ID: vid, Title: "Episode", Season: 1, Index: 570}}}
	s.state.Shows[id] = old
	show := Show{ID: channel, Title: old.Title, Poster: poster, Summary: "Markets", Art: "http://localhost/private", Episodes: []Episode{{ID: vid, Title: "Episode", Season: 1, Index: 1}}}
	data, _ := json.Marshal([]Show{show})
	for i := 0; i < 2; i++ {
		if err = s.importDownloads(data); err != nil {
			t.Fatal(err)
		}
	}
	got := s.state.Shows[id]
	if len(s.state.Shows) != 1 || got.Poster != poster || got.Summary != "Markets" || got.Art != "" || len(got.Episodes) != 1 || got.Episodes[0].Index != 570 {
		t.Fatal(got)
	}
	for _, q := range []match{{Type: 2, Guid: "youtube://" + channel}, {Type: 4, Filename: "S01E570 [qCLEHeEVpFY].mp4"}} {
		rows := s.resolve(context.Background(), q)
		if len(rows) != 1 {
			t.Fatal(q, rows)
		}
	}
	if s.importDownloads([]byte("[")) == nil || s.current.Load().nodes["show_"+id]["thumb"] != poster {
		t.Fatal("invalid reload discarded last good catalog")
	}
}
