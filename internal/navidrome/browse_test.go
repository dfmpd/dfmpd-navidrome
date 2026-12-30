// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/source"
)

func TestBrowseHierarchyAndPlaylistDuplicates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/getArtists.view":
			ok(w, map[string]any{"artists": map[string]any{"index": []any{map[string]any{"artist": []any{map[string]any{"id": "artist", "name": "Artist"}}}}}})
		case "/rest/getArtist.view":
			ok(w, map[string]any{"artist": map[string]any{"album": []any{map[string]any{"id": "album", "name": "Album"}}}})
		case "/rest/getAlbumList2.view":
			if r.URL.Query().Get("offset") != "0" || r.URL.Query().Get("size") != "1" {
				t.Error("album paging lost")
			}
			ok(w, map[string]any{"albumList2": map[string]any{"album": []any{map[string]any{"id": "album", "name": "Album"}}}})
		case "/rest/getPlaylists.view":
			ok(w, map[string]any{"playlists": map[string]any{"playlist": []any{map[string]any{"id": "playlist", "name": "Playlist"}}}})
		case "/rest/getPlaylist.view":
			ok(w, map[string]any{"playlist": map[string]any{"entry": []any{map[string]any{"id": "track", "title": "Track", "album": "Album"}, map[string]any{"id": "track", "title": "Track", "album": "Album"}}}})
		case "/rest/getAlbum.view":
			ok(w, map[string]any{"album": map[string]any{"id": "album", "name": "Album", "song": []any{map[string]any{"id": "track", "title": "Track", "album": "Album"}}}})
		default:
			t.Error("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := newClient(t, server.URL)
	defer c.Close(t.Context())
	for _, kind := range []string{"artists", "albums", "playlists"} {
		page, e := c.Browse(t.Context(), source.BrowseQuery{InstanceID: "home", Collection: kind, Limit: 1})
		if e != nil || len(page.Items) != 1 || page.Items[0].Reference.Kind != kind[:len(kind)-1] {
			t.Fatal(kind, page, e)
		}
	}
	for _, kind := range []string{"artist", "album", "playlist"} {
		parent := media.Reference{InstanceID: "home", Kind: kind, ID: kind}
		page, e := c.Browse(t.Context(), source.BrowseQuery{InstanceID: "home", Parent: &parent, Limit: 1})
		if e != nil || len(page.Items) != 1 {
			t.Fatal(kind, page, e)
		}
		if kind == "playlist" {
			if page.NextOffset == nil || *page.NextOffset != 1 {
				t.Fatal("playlist pagination")
			}
			second, e := c.Browse(t.Context(), source.BrowseQuery{InstanceID: "home", Parent: &parent, Offset: 1, Limit: 1})
			if e != nil || len(second.Items) != 1 || second.Items[0].Reference != page.Items[0].Reference || second.Items[0].Metadata.Album != "Album" || second.NextOffset != nil {
				t.Fatal("duplicate or album lost", second, e)
			}
		}
	}
}
