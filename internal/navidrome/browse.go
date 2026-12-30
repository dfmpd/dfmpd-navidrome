// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/source"
)

func (c *Client) Browse(ctx context.Context, q source.BrowseQuery) (source.Page, error) {
	if q.Validate() != nil {
		return source.Page{}, invalid("invalid browse query")
	}
	var entries []entity
	kind := "track"
	paged := false
	if q.Parent != nil {
		params := url.Values{"id": {q.Parent.ID}}
		switch q.Parent.Kind {
		case "artist":
			r, e := c.call(ctx, "getArtist", params)
			if e != nil {
				return source.Page{}, e
			}
			if r.Response.Artist == nil {
				return source.Page{}, unavailable()
			}
			entries, kind = r.Response.Artist.Albums, "album"
		case "album":
			r, e := c.call(ctx, "getAlbum", params)
			if e != nil {
				return source.Page{}, e
			}
			if r.Response.Album == nil {
				return source.Page{}, unavailable()
			}
			entries = r.Response.Album.Songs
		case "playlist":
			r, e := c.call(ctx, "getPlaylist", params)
			if e != nil {
				return source.Page{}, e
			}
			if r.Response.Playlist == nil {
				return source.Page{}, unavailable()
			}
			entries = r.Response.Playlist.Entries
		}
	} else {
		switch q.Collection {
		case "artists":
			r, e := c.call(ctx, "getArtists", nil)
			if e != nil {
				return source.Page{}, e
			}
			kind = "artist"
			if r.Response.Artists != nil {
				for _, index := range r.Response.Artists.Index {
					entries = append(entries, index.Artist...)
				}
			}
		case "albums":
			r, e := c.call(ctx, "getAlbumList2", url.Values{"type": {"alphabeticalByName"}, "size": {strconv.Itoa(q.Limit)}, "offset": {strconv.Itoa(q.Offset)}})
			if e != nil {
				return source.Page{}, e
			}
			kind, paged = "album", true
			if r.Response.AlbumList2 != nil {
				entries = r.Response.AlbumList2.Album
			}
		case "playlists":
			r, e := c.call(ctx, "getPlaylists", nil)
			if e != nil {
				return source.Page{}, e
			}
			kind = "playlist"
			if r.Response.Playlists != nil {
				entries = r.Response.Playlists.Playlist
			}
		}
	}
	page := source.Page{Items: []source.Item{}, Offset: q.Offset}
	start := q.Offset
	if paged {
		start = 0
	}
	end := min(start+q.Limit, len(entries))
	if start < len(entries) {
		for _, v := range entries[start:end] {
			if v.ID == "" {
				return source.Page{}, unavailable()
			}
			ref := media.Reference{InstanceID: q.InstanceID, Kind: kind, ID: v.ID}
			title := v.Title
			if title == "" {
				title = v.Name
			}
			doc := metadata.Document{Subject: ref, Title: title, Album: v.Album, DurationSeconds: v.Duration}
			for _, a := range v.Artists {
				if a.Name != "" {
					doc.Artists = append(doc.Artists, a.Name)
				}
			}
			if len(doc.Artists) == 0 && v.Artist != "" {
				doc.Artists = []string{v.Artist}
			}
			page.Items = append(page.Items, source.Item{Reference: ref, Metadata: doc})
		}
	}
	if end < len(entries) || paged && len(page.Items) == q.Limit {
		next := q.Offset + len(page.Items)
		page.NextOffset = &next
	}
	for {
		b, e := json.Marshal(page)
		if e != nil {
			return source.Page{}, unavailable()
		}
		if len(b) < 60*1024 {
			break
		}
		if len(page.Items) <= 1 {
			return source.Page{}, unavailable()
		}
		page.Items = page.Items[:len(page.Items)-1]
		next := q.Offset + len(page.Items)
		page.NextOffset = &next
	}
	return page, nil
}
