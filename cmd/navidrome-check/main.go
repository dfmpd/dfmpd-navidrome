// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// navidrome-check verifies credentials without printing URLs or media metadata.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dfmpd/dfmpd-navidrome/internal/checkrpc"
	"github.com/dfmpd/dfmpd-navidrome/internal/envfile"
	"github.com/dfmpd/dfmpd-navidrome/internal/navidrome"
	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

func run(ctx context.Context, path, track, plugin string) error {
	values := map[string]string{}
	if path != "" {
		var e error
		values, e = envfile.Read(path)
		if e != nil {
			return e
		}
	}
	get := func(key string) string {
		if path != "" {
			return values[key]
		}
		return os.Getenv(key)
	}
	s := navidrome.Settings{Server: get("NAVIDROME_URL"), Username: get("NAVIDROME_USERNAME"), Password: get("NAVIDROME_PASSWORD"), APIKey: get("NAVIDROME_API_KEY")}
	c, e := navidrome.New(s)
	if e != nil {
		return e
	}
	defer c.Close(context.Background())
	if _, e := c.Ping(ctx); e != nil {
		return e
	}
	if track == "" {
		track, e = c.SampleTrack(ctx)
		if e != nil {
			return e
		}
	}
	ref := media.Reference{InstanceID: "connection-check", Kind: "track", ID: track}
	result := checkrpc.Result{}
	if plugin != "" {
		result, e = checkrpc.Check(ctx, plugin, s, ref)
		if e != nil {
			return e
		}
	} else {
		if _, e := c.Get(ctx, ref); e != nil {
			return e
		}
		result.Metadata = true
		images, e := c.List(ctx, ref)
		if e != nil {
			return e
		}
		result.ArtworkItems = len(images.Items)
		if len(images.Items) > 0 {
			chunk, e := c.Read(ctx, artwork.Read{ID: images.Items[0].ID, Limit: artwork.MaxChunk})
			if e != nil {
				return e
			}
			result.ArtworkBytes = chunk.Total
		}
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Connected bool            `json:"connected"`
		Plugin    bool            `json:"plugin_rpc"`
		Result    checkrpc.Result `json:"result"`
	}{true, plugin != "", result})
}
func main() {
	path := flag.String("env", "", "optional 0600 credentials file (no shell expansion)")
	track := flag.String("track", "", "optional known track ID; otherwise request one accessible sample")
	plugin := flag.String("plugin", "", "optional explicitly built plugin executable to exercise stdio RPC")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments")
		os.Exit(2)
	}
	ctx, done := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer done()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if e := run(ctx, *path, *track, *plugin); e != nil {
		var portable *protocol.Error
		if errors.As(e, &portable) {
			fmt.Fprintln(os.Stderr, "connection check failed:", portable.Code)
		} else if errors.Is(e, context.DeadlineExceeded) {
			fmt.Fprintln(os.Stderr, "connection check failed: timed_out")
		} else {
			fmt.Fprintln(os.Stderr, "connection check failed")
		}
		os.Exit(1)
	}
}
