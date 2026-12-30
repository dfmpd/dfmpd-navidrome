// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"context"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/source"
	"net/url"
	"strconv"
)

func (c *Client) Search(ctx context.Context, q source.Query) (source.Page, error) {
	r, e := c.call(ctx, "search3", url.Values{"query": {q.Query}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {strconv.Itoa(q.Limit)}, "songOffset": {strconv.Itoa(q.Offset)}})
	if e != nil {
		return source.Page{}, e
	}
	p := source.Page{Items: []source.Item{}, Offset: q.Offset}
	if r.Response.SearchResult3 == nil {
		return p, nil
	}
	for _, v := range r.Response.SearchResult3.Song {
		if len(p.Items) >= q.Limit {
			break
		}
		if v.ID == "" {
			return source.Page{}, unavailable()
		}
		ref := media.Reference{InstanceID: q.InstanceID, Kind: "track", ID: v.ID}
		d := metadata.Document{Subject: ref, Title: v.Title, Album: v.Album, DurationSeconds: v.Duration}
		for _, a := range v.Artists {
			if a.Name != "" {
				d.Artists = append(d.Artists, a.Name)
			}
		}
		if len(d.Artists) == 0 && v.Artist != "" {
			d.Artists = []string{v.Artist}
		}
		p.Items = append(p.Items, source.Item{Reference: ref, Metadata: d})
	}
	if len(p.Items) == q.Limit {
		next := q.Offset + len(p.Items)
		p.NextOffset = &next
	}
	for {
		data, e := json.Marshal(p)
		if e != nil {
			return source.Page{}, unavailable()
		}
		if len(data) < 60*1024 {
			break
		}
		if len(p.Items) <= 1 {
			return source.Page{}, unavailable()
		}
		p.Items = p.Items[:len(p.Items)-1]
		next := q.Offset + len(p.Items)
		p.NextOffset = &next
	}
	return p, nil
}
func (c *Client) Resolve(ctx context.Context, ref media.Reference) (source.Descriptor, error) {
	if ref.Kind != "track" {
		return source.Descriptor{}, invalid("only tracks can be played")
	}
	d, e := c.Get(ctx, ref)
	if e != nil {
		return source.Descriptor{}, e
	}
	location, e := c.endpoint("stream", url.Values{"id": {ref.ID}, "format": {"raw"}, "maxBitRate": {"0"}})
	if e != nil {
		return source.Descriptor{}, e
	}
	return source.Descriptor{Subject: ref, Kind: "http", Location: location, Metadata: d}, nil
}

// Inspect uses the original-file endpoint, never a transcoded playback stream.
func (c *Client) Inspect(ctx context.Context, ref media.Reference) (source.Descriptor, error) {
	if ref.Validate() != nil || ref.Kind != "track" {
		return source.Descriptor{}, invalid("invalid inspection subject")
	}
	if e := ctx.Err(); e != nil {
		return source.Descriptor{}, e
	}
	location, e := c.endpoint("download", url.Values{"id": {ref.ID}})
	if e != nil {
		return source.Descriptor{}, e
	}
	return source.Descriptor{Subject: ref, Kind: "http", Location: location, Metadata: metadata.Document{Subject: ref}}, nil
}
