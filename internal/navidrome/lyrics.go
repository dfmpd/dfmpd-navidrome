// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/lyrics"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"net/url"
	"unicode/utf8"
)

type lyricDocument struct {
	subject media.Reference
	data    []byte
}
type structured struct {
	Kind    string        `json:"kind"`
	Lang    string        `json:"lang"`
	Offset  int64         `json:"offset"`
	Synced  bool          `json:"synced"`
	Line    []lyrics.Line `json:"line"`
	CueLine []struct {
		Start *int64 `json:"start"`
		End   *int64 `json:"end"`
		Index int    `json:"index"`
		Value string `json:"value"`
		Agent string `json:"agentId"`
		Role  string `json:"role"`
		Cue   []struct {
			Start     int64 `json:"start"`
			End       int64 `json:"end"`
			ByteStart int   `json:"byteStart"`
			ByteEnd   int   `json:"byteEnd"`
		} `json:"cue"`
	} `json:"cueLine"`
	Agents []lyrics.Agent `json:"agents"`
}

func (c *Client) Lyrics(ctx context.Context, q lyrics.Query) (lyrics.Chunk, error) {
	if q.Subject.Kind != "track" {
		return lyrics.Chunk{}, &protocol.Error{Code: protocol.Unsupported, Message: "lyrics require a track"}
	}
	id := q.DocumentID
	if id == "" {
		ext, e := c.call(ctx, "getOpenSubsonicExtensions", nil)
		if e != nil {
			return lyrics.Chunk{}, e
		}
		version := 0
		if ext.Response.Extensions != nil {
			for _, extension := range ext.Response.Extensions {
				if extension.Name == "songLyrics" {
					for _, v := range extension.Versions {
						if v > version {
							version = v
						}
					}
				}
			}
		}
		if version < 1 {
			return lyrics.Chunk{}, &protocol.Error{Code: protocol.Unsupported, Message: "server does not support structured lyrics"}
		}
		params := url.Values{"id": {q.Subject.ID}}
		if version >= 2 {
			params.Set("enhanced", "true")
		}
		r, e := c.call(ctx, "getLyricsBySongId", params)
		if e != nil {
			return lyrics.Chunk{}, e
		}
		var list struct {
			StructuredLyrics []structured `json:"structuredLyrics"`
		}
		if json.Unmarshal(r.Response.LyricsList, &list) != nil {
			return lyrics.Chunk{}, unavailable()
		}
		doc := lyrics.Document{Subject: q.Subject, Enhanced: version >= 2, Layers: []lyrics.Layer{}}
		for _, s := range list.StructuredLyrics {
			kind := s.Kind
			if kind == "" {
				kind = "main"
			}
			if kind != "main" && kind != "translation" && kind != "pronunciation" {
				continue
			}
			lang := s.Lang
			if lang == "" || lang == "xxx" {
				lang = "und"
			}
			lines := s.Line
			if lines == nil {
				lines = []lyrics.Line{}
			}
			layer := lyrics.Layer{Kind: kind, Language: lang, Synced: s.Synced, Offset: s.Offset, Lines: lines, Agents: s.Agents}
			for _, line := range s.CueLine {
				if line.Index < 0 || line.Index >= len(lines) {
					return lyrics.Chunk{}, unavailable()
				}
				cl := lyrics.CueLine{Start: line.Start, End: line.End, Index: line.Index, Value: line.Value, Agent: line.Agent, Role: line.Role}
				for _, cue := range line.Cue {
					if cue.ByteStart < 0 || cue.ByteEnd < cue.ByteStart || cue.ByteEnd >= len(line.Value) || cue.Start < 0 || cue.End != 0 && cue.End < cue.Start {
						return lyrics.Chunk{}, unavailable()
					}
					if !utf8.ValidString(line.Value[cue.ByteStart : cue.ByteEnd+1]) {
						return lyrics.Chunk{}, unavailable()
					}
					cl.Cues = append(cl.Cues, lyrics.Cue{Start: cue.Start, End: cue.End, ByteStart: cue.ByteStart, ByteEnd: cue.ByteEnd})
				}
				layer.CueLines = append(layer.CueLines, cl)
			}
			doc.Layers = append(doc.Layers, layer)
		}
		data, e := json.Marshal(doc)
		if e != nil || len(data) > lyrics.MaxDocument {
			return lyrics.Chunk{}, unavailable()
		}
		var checked lyrics.Document
		if protocol.Decode(data, &checked) != nil {
			return lyrics.Chunk{}, unavailable()
		}
		hash := sha256.Sum256(data)
		id = hex.EncodeToString(hash[:])
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return lyrics.Chunk{}, unavailable()
		}
		if _, ok := c.lyricDocs[id]; !ok {
			if len(c.lyricOrder) >= 8 {
				delete(c.lyricDocs, c.lyricOrder[0])
				c.lyricOrder = c.lyricOrder[1:]
			}
			c.lyricDocs[id] = lyricDocument{q.Subject, data}
			c.lyricOrder = append(c.lyricOrder, id)
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.lyricDocs[id]
	if !ok || d.subject != q.Subject {
		return lyrics.Chunk{}, &protocol.Error{Code: protocol.NotFound, Message: "lyrics document expired"}
	}
	if q.Offset < 0 || q.Offset > len(d.data) || q.Limit < 1 || q.Limit > lyrics.MaxChunk {
		return lyrics.Chunk{}, invalid("invalid lyrics range")
	}
	end := q.Offset + q.Limit
	if end > len(d.data) {
		end = len(d.data)
	}
	return lyrics.Chunk{Subject: q.Subject, DocumentID: id, Offset: q.Offset, Total: len(d.data), Data: append([]byte{}, d.data[q.Offset:end]...)}, nil
}
