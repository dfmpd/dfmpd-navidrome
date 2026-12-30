// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

func imageBytes(t *testing.T, c color.Color) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			m.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, m); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func ok(w http.ResponseWriter, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["status"] = "ok"
	fields["version"] = "1.16.1"
	json.NewEncoder(w).Encode(map[string]any{"subsonic-response": fields})
}
func fail(w http.ResponseWriter, code int) {
	json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "failed", "error": map[string]any{"code": code, "message": "private server diagnostics SECRET"}}})
}
func reference(kind, id string) media.Reference {
	return media.Reference{InstanceID: "home", Kind: kind, ID: id}
}
func newClient(t *testing.T, server string) *Client {
	t.Helper()
	c, e := New(Settings{Server: server, Username: "test-user", Password: "test-secret"})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close(context.Background()) })
	return c
}

func TestMetadataArtworkAndAuthentication(t *testing.T) {
	picture := imageBytes(t, color.RGBA{R: 255, A: 255})
	var salts sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		salt := q.Get("s")
		expected := md5.Sum([]byte("test-secret" + salt))
		if r.Method != "GET" || q.Get("u") != "test-user" || q.Get("p") != "" || len(salt) < 12 || q.Get("t") != hex.EncodeToString(expected[:]) || q.Get("c") != "dfmpd-navidrome" || q.Get("f") != "json" {
			t.Error("invalid auth/request")
			fail(w, 40)
			return
		}
		if _, loaded := salts.LoadOrStore(salt, true); loaded {
			t.Error("salt reused")
		}
		switch r.URL.Path {
		case "/music/rest/ping.view":
			ok(w, map[string]any{"serverVersion": "fixture"})
		case "/music/rest/getRandomSongs.view":
			if q.Get("size") != "1" {
				t.Error("unbounded sample request")
			}
			ok(w, map[string]any{"randomSongs": map[string]any{"song": []any{map[string]any{"id": "song"}}}})
		case "/music/rest/getSong.view":
			if q.Get("id") != "song" {
				t.Error("wrong track")
			}
			ok(w, map[string]any{"song": map[string]any{"id": "song", "title": "曲名", "album": "アルバム", "artist": "fallback", "artists": []any{map[string]any{"name": "歌手A"}, map[string]any{"name": "歌手B"}}, "duration": 0, "musicBrainzId": "recording-id", "coverArt": "cover"}})
		case "/music/rest/getAlbum.view":
			ok(w, map[string]any{"album": map[string]any{"id": "album", "name": "アルバム", "artist": "歌手A", "musicBrainzId": "release-id"}})
		case "/music/rest/getCoverArt.view":
			if q.Get("id") != "cover" || q.Get("size") != "1024" {
				t.Error("wrong cover request")
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write(picture)
		default:
			t.Error("unexpected API operation")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := newClient(t, server.URL+"/music")
	if v, e := c.Ping(t.Context()); e != nil || v.ServerVersion != "fixture" {
		t.Fatal(v, e)
	}
	if id, e := c.SampleTrack(t.Context()); e != nil || id != "song" {
		t.Fatal("sample failed", e)
	}
	d, e := c.Get(t.Context(), reference("track", "song"))
	if e != nil || d.Title != "曲名" || len(d.Artists) != 2 || d.DurationSeconds == nil || *d.DurationSeconds != 0 || d.ExternalIDs[0].Kind != "recording" {
		t.Fatal("track metadata mismatch", e)
	}
	d, e = c.Get(t.Context(), reference("album", "album"))
	if e != nil || d.Title != "アルバム" || d.ExternalIDs[0].Kind != "release" {
		t.Fatal("album metadata mismatch", e)
	}
	listing, e := c.List(t.Context(), reference("track", "song"))
	if e != nil || len(listing.Items) != 1 {
		t.Fatal(listing, e)
	}
	var all []byte
	for offset := int64(0); offset < int64(len(picture)); {
		chunk, e := c.Read(t.Context(), artwork.Read{ID: listing.Items[0].ID, Offset: offset, Limit: 13})
		if e != nil {
			t.Fatal(e)
		}
		all = append(all, chunk.Data...)
		offset += int64(len(chunk.Data))
	}
	if !bytes.Equal(picture, all) {
		t.Fatal("image chunks changed")
	}
	chunk, e := c.Read(t.Context(), artwork.Read{ID: listing.Items[0].ID, Offset: int64(len(picture)), Limit: 1})
	if e != nil || chunk.Data == nil || len(chunk.Data) != 0 {
		t.Fatal("invalid EOF chunk", e)
	}
	if _, e := c.Get(t.Context(), reference("artist", "artist")); !hasCode(e, protocol.Unsupported) {
		t.Fatal(e)
	}
}
func hasCode(e error, code protocol.Code) bool {
	var p *protocol.Error
	return errors.As(e, &p) && p.Code == code
}

func TestErrorsAreSanitizedAndNoRetries(t *testing.T) {
	for _, mode := range []string{"auth", "missing", "invalid-json", "server", "oversize", "bad-image", "cover-auth", "cover-xml-auth", "wrong-id"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if strings.Contains(r.URL.Path, "getCoverArt") {
					if mode == "cover-xml-auth" {
						io.WriteString(w, `<subsonic-response status="failed"><error code="40" message="SECRET"/></subsonic-response>`)
					} else if mode == "cover-auth" {
						fail(w, 40)
					} else {
						io.WriteString(w, "not an image SECRET")
					}
					return
				}
				switch mode {
				case "auth":
					fail(w, 40)
				case "missing":
					fail(w, 70)
				case "invalid-json":
					io.WriteString(w, "SECRET")
				case "server":
					http.Error(w, "SECRET", 503)
				case "oversize":
					io.WriteString(w, strings.Repeat("x", maxJSON+1))
				case "wrong-id":
					ok(w, map[string]any{"song": map[string]any{"id": "other"}})
				default:
					ok(w, map[string]any{"song": map[string]any{"id": "song", "coverArt": "cover"}})
				}
			}))
			defer server.Close()
			c := newClient(t, server.URL)
			var e error
			if mode == "bad-image" || mode == "cover-auth" || mode == "cover-xml-auth" {
				_, e = c.List(t.Context(), reference("track", "song"))
			} else {
				_, e = c.Get(t.Context(), reference("track", "song"))
			}
			if e == nil || strings.Contains(e.Error(), "SECRET") || strings.Contains(e.Error(), server.URL) || strings.Contains(e.Error(), "test-secret") {
				t.Fatal("unsanitized/missing failure")
			}
			if mode == "auth" || mode == "cover-auth" || mode == "cover-xml-auth" {
				if !hasCode(e, protocol.Unauthorized) {
					t.Fatal(e)
				}
			}
			if mode == "missing" && !hasCode(e, protocol.NotFound) {
				t.Fatal(e)
			}
			want := int32(1)
			if mode == "bad-image" || mode == "cover-auth" || mode == "cover-xml-auth" {
				want = 2
			}
			if requests.Load() != want {
				t.Fatal("unexpected retry")
			}
		})
	}
}

func TestTLSVerificationAndRedirectRejection(t *testing.T) {
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ok(w, nil) }))
	defer tls.Close()
	c := newClient(t, tls.URL)
	if _, e := c.Ping(t.Context()); e == nil {
		t.Fatal("untrusted certificate accepted")
	}
	var destination atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { destination.Add(1) }))
	defer other.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 302) }))
	defer redirect.Close()
	c = newClient(t, redirect.URL)
	if _, e := c.Ping(t.Context()); e == nil || destination.Load() != 0 {
		t.Fatal("redirect followed")
	}
}

func TestCancellationAndClose(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer server.Close()
	c := newClient(t, server.URL)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := c.Ping(ctx); done <- e }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request not started")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation blocked")
	}
	c.Close(context.Background())
	c.Close(context.Background())
	if _, e := c.Ping(t.Context()); e == nil {
		t.Fatal("closed client reused")
	}
}

func TestAPIKeyAndInstanceCacheIsolation(t *testing.T) {
	picture := imageBytes(t, color.Black)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("apiKey") != "key" || q.Get("u") != "" || q.Get("t") != "" {
			t.Error("mixed auth methods")
		}
		if strings.Contains(r.URL.Path, "getCoverArt") {
			w.Write(picture)
			return
		}
		ok(w, map[string]any{"song": map[string]any{"id": "song", "coverArt": "cover"}})
	}))
	defer server.Close()
	a, e := New(Settings{Server: server.URL, APIKey: "key"})
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close(context.Background())
	b, e := New(Settings{Server: server.URL, APIKey: "key"})
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close(context.Background())
	l, e := a.List(t.Context(), reference("track", "song"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := b.Read(t.Context(), artwork.Read{ID: l.Items[0].ID, Limit: 1}); !hasCode(e, protocol.NotFound) {
		t.Fatal("cross-instance image accepted", e)
	}
	a.Close(context.Background())
	if _, e := a.Read(t.Context(), artwork.Read{ID: l.Items[0].ID, Limit: 1}); e == nil {
		t.Fatal("closed cache reused")
	}
}

func TestSettingsValidation(t *testing.T) {
	for _, s := range []Settings{{}, {Server: "file:///tmp", Username: "u", Password: "p"}, {Server: "https://u:p@example.invalid", Username: "u", Password: "p"}, {Server: "https://example.invalid?token=secret", Username: "u", Password: "p"}, {Server: "https://example.invalid", Username: "u", APIKey: "key"}} {
		if _, e := New(s); e == nil {
			t.Fatal("invalid settings accepted")
		}
	}
}

func TestNoArtworkAndImmutableSnapshots(t *testing.T) {
	red := imageBytes(t, color.RGBA{R: 255, A: 255})
	blue := imageBytes(t, color.RGBA{B: 255, A: 255})
	var version atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getCoverArt") {
			if version.Load() == 0 {
				w.Write(red)
			} else {
				w.Write(blue)
			}
			return
		}
		cover := "cover"
		if r.URL.Query().Get("id") == "no-art" {
			cover = ""
		}
		ok(w, map[string]any{"song": map[string]any{"id": r.URL.Query().Get("id"), "coverArt": cover}})
	}))
	defer server.Close()
	c := newClient(t, server.URL)
	empty, e := c.List(t.Context(), reference("track", "no-art"))
	if e != nil || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatal("missing artwork is not an empty listing")
	}
	first, e := c.List(t.Context(), reference("track", "song"))
	if e != nil {
		t.Fatal(e)
	}
	version.Store(1)
	second, e := c.List(t.Context(), reference("track", "song"))
	if e != nil {
		t.Fatal(e)
	}
	if first.Items[0].ID == second.Items[0].ID {
		t.Fatal("changed image reused immutable ID")
	}
	chunk, e := c.Read(t.Context(), artwork.Read{ID: first.Items[0].ID, Limit: artwork.MaxChunk})
	if e != nil || !bytes.Equal(chunk.Data, red) {
		t.Fatal("old image representation changed", e)
	}
}
