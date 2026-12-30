// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import (
	"context"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/lyrics"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"github.com/dfmpd/dfmpd-sdk/source"
)

const PluginID = "dfmpd-navidrome"

// Open is an SDK factory. It validates and authenticates the instance before
// advertising capabilities, without retaining the initialization context.
func Open(ctx context.Context, raw json.RawMessage) (*protocol.Backend, error) {
	var s Settings
	if protocol.Decode(raw, &s, "server") != nil {
		return nil, invalid("invalid Navidrome settings")
	}
	c, e := New(s)
	if e != nil {
		return nil, e
	}
	if _, e := c.Ping(ctx); e != nil {
		_ = c.Close(context.Background())
		return nil, e
	}
	b := &protocol.Backend{Close: c.Close}
	metadata.Register(b, c)
	artwork.Register(b, c)
	source.Register(b, c)
	lyrics.Register(b, c)
	metadata.Unify(b)
	return b, nil
}
