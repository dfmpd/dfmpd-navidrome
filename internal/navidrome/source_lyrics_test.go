// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/lyrics"
	"github.com/dfmpd/dfmpd-sdk/source"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSourceAndParallelLyrics(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/search3.view":
			if r.URL.Query().Get("songOffset") != "2" || r.URL.Query().Get("songCount") != "1" {
				t.Error("paging not forwarded")
			}
			ok(w, map[string]any{"searchResult3": map[string]any{"song": []any{map[string]any{"id": "track", "title": "ああ", "duration": 60}}}})
		case "/rest/getSong.view":
			ok(w, map[string]any{"song": map[string]any{"id": "track", "title": "ああ"}})
		case "/rest/getOpenSubsonicExtensions.view":
			ok(w, map[string]any{"openSubsonicExtensions": []any{map[string]any{"name": "songLyrics", "versions": []int{1, 2}}}})
		case "/rest/getLyricsBySongId.view":
			if r.URL.Query().Get("enhanced") != "true" {
				t.Error("enhanced lyrics not requested")
			}
			ok(w, map[string]any{"lyricsList": map[string]any{"structuredLyrics": []any{
				map[string]any{"kind": "main", "lang": "jpn", "synced": true, "offset": 100, "line": []any{map[string]any{"start": 0, "value": "ああ"}}, "agents": []any{map[string]any{"id": "lead", "role": "main"}}, "cueLine": []any{map[string]any{"index": 0, "agentId": "lead", "value": "ああ", "start": 0, "end": 2000, "cue": []any{map[string]any{"start": 0, "end": 1000, "byteStart": 0, "byteEnd": 2}, map[string]any{"start": 1000, "end": 2000, "byteStart": 3, "byteEnd": 5}}}}},
				map[string]any{"kind": "pronunciation", "lang": "jpn", "line": []any{map[string]any{"value": "あーあー"}}},
				map[string]any{"kind": "translation", "lang": "eng", "line": []any{map[string]any{"value": "Ah"}, map[string]any{"value": "Ah"}}},
			}}})
		default:
			t.Error("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := newClient(t, server.URL)
	page, e := c.Search(t.Context(), source.Query{InstanceID: "home", Query: "query", Offset: 2, Limit: 1})
	if e != nil || len(page.Items) != 1 || page.NextOffset == nil || *page.NextOffset != 3 || page.Items[0].Reference.InstanceID != "home" {
		t.Fatal("source paging or namespace failed", e)
	}
	d, e := c.Resolve(t.Context(), reference("track", "track"))
	if e != nil || d.Kind != "http" || d.Metadata.Subject != d.Subject {
		t.Fatal("private descriptor failed", e)
	}
	q := lyrics.Query{Subject: reference("track", "track"), Limit: 17}
	var data []byte
	for {
		chunk, e := c.Lyrics(t.Context(), q)
		if e != nil {
			t.Fatal(e)
		}
		data = append(data, chunk.Data...)
		if len(data) == chunk.Total {
			break
		}
		q.DocumentID = chunk.DocumentID
		q.Offset = len(data)
	}
	var doc lyrics.Document
	if json.Unmarshal(data, &doc) != nil || !doc.Enhanced || len(doc.Layers) != 3 {
		t.Fatal("parallel layers lost")
	}
	if doc.Layers[0].Offset != 100 || doc.Layers[0].CueLines[0].Agent != "lead" || doc.Layers[0].CueLines[0].Cues[1].ByteStart != 3 || len(doc.Layers[2].Lines) != 2 {
		t.Fatal("timing/UTF-8/independent lines lost")
	}
	c.Close(context.Background())
	if _, e := c.Lyrics(t.Context(), q); e == nil {
		t.Fatal("closed lyrics cache reused")
	}
}

func TestTwoAccountsSameServerAndOpaqueItem(t *testing.T) {
	passwords := map[string]string{"one": "password-one", "two": "password-two"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		password, okAccount := passwords[q.Get("u")]
		hash := md5.Sum([]byte(password + q.Get("s")))
		if !okAccount || hex.EncodeToString(hash[:]) != q.Get("t") {
			fail(w, 40)
			return
		}
		ok(w, map[string]any{"song": map[string]any{"id": "shared-item", "title": q.Get("u")}})
	}))
	defer server.Close()
	for user, password := range passwords {
		c, e := New(Settings{Server: server.URL, Username: user, Password: password})
		if e != nil {
			t.Fatal(e)
		}
		d, e := c.Get(t.Context(), reference("track", "shared-item"))
		c.Close(context.Background())
		if e != nil || d.Title != user {
			t.Fatal("account identity was mixed", e)
		}
	}
}
