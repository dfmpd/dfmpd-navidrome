// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"

	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

const (
	maxCacheBytes = 32 * 1024 * 1024
	maxAssets     = 64
	maxDimension  = 8192
	maxPixels     = 32 * 1024 * 1024
)

// List captures an immutable image representation. Reads never refetch mutable
// coverArt IDs, and expired/evicted representations return not_found.
func (c *Client) List(ctx context.Context, ref media.Reference) (artwork.Listing, error) {
	v, e := c.lookup(ctx, ref)
	if e != nil {
		return artwork.Listing{}, e
	}
	result := artwork.Listing{Subject: ref, Items: []artwork.Item{}}
	if v.CoverArt == "" {
		return result, nil
	}
	data, e := c.request(ctx, "getCoverArt", url.Values{"id": {v.CoverArt}, "size": {"1024"}}, artwork.MaxImage)
	if e != nil {
		return artwork.Listing{}, e
	}
	// An API error may be JSON or XML rather than an image. Decode errors
	// separately to preserve portable authorization/not-found diagnostics.
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		_, e := decode(data)
		if e == nil {
			e = unavailable()
		}
		return artwork.Listing{}, e
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		var envelope struct {
			Status  string `xml:"status,attr"`
			Failure *struct {
				Code int `xml:"code,attr"`
			} `xml:"error"`
		}
		if xml.Unmarshal(data, &envelope) == nil && envelope.Status == "failed" && envelope.Failure != nil {
			return artwork.Listing{}, apiFailure(envelope.Failure.Code)
		}
		return artwork.Listing{}, unavailable()
	}
	config, format, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || config.Width < 1 || config.Height < 1 || config.Width > maxDimension || config.Height > maxDimension || int64(config.Width)*int64(config.Height) > maxPixels {
		return artwork.Listing{}, &protocol.Error{Code: protocol.Unavailable, Message: "invalid or oversized cover image"}
	}
	mime := "image/png"
	if format == "jpeg" {
		mime = "image/jpeg"
	} else if format != "png" {
		return artwork.Listing{}, &protocol.Error{Code: protocol.Unsupported, Message: "unsupported cover image format"}
	}
	hash := sha256.Sum256(data)
	id := hex.EncodeToString(hash[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return artwork.Listing{}, unavailable()
	}
	if _, ok := c.assets[id]; !ok {
		for c.cacheBytes+len(data) > maxCacheBytes || len(c.assets) >= maxAssets {
			old := c.order[0]
			c.order = c.order[1:]
			c.cacheBytes -= len(c.assets[old].data)
			delete(c.assets, old)
		}
		c.assets[id] = asset{data: data, mime: mime}
		c.order = append(c.order, id)
		c.cacheBytes += len(data)
	}
	result.Items = append(result.Items, artwork.Item{ID: id, Role: "front"})
	return result, nil
}
func (c *Client) Read(ctx context.Context, q artwork.Read) (artwork.Chunk, error) {
	if e := ctx.Err(); e != nil {
		return artwork.Chunk{}, e
	}
	if q.ID == "" || q.Offset < 0 || q.Limit < 1 || q.Limit > artwork.MaxChunk {
		return artwork.Chunk{}, invalid("invalid artwork range")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return artwork.Chunk{}, unavailable()
	}
	a, ok := c.assets[q.ID]
	if !ok {
		return artwork.Chunk{}, &protocol.Error{Code: protocol.NotFound, Message: "artwork reference expired or missing"}
	}
	if q.Offset > int64(len(a.data)) {
		return artwork.Chunk{}, invalid("artwork offset exceeds image size")
	}
	end := q.Offset + int64(q.Limit)
	if end > int64(len(a.data)) {
		end = int64(len(a.data))
	}
	return artwork.Chunk{ID: q.ID, Offset: q.Offset, Total: int64(len(a.data)), MIME: a.mime, Data: append([]byte{}, a.data[q.Offset:end]...)}, nil
}
