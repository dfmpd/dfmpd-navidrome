// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package checkrpc is a bounded diagnostic client, not a production supervisor.
package checkrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dfmpd/dfmpd-navidrome/internal/navidrome"
	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

type Result struct {
	Metadata     bool  `json:"metadata"`
	ArtworkItems int   `json:"artwork_items"`
	ArtworkBytes int64 `json:"artwork_bytes"`
}

// Check starts a real plugin executable, exercises the v2 contract, shuts down
// and waits for it. A global deadline bounds all diagnostic pipe I/O.
func Check(parent context.Context, executable string, settings navidrome.Settings, ref media.Reference) (result Result, err error) {
	if !strings.ContainsRune(executable, os.PathSeparator) {
		return result, errors.New("plugin executable must be an explicit path")
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.WaitDelay = time.Second
	in, e := cmd.StdinPipe()
	if e != nil {
		return result, errors.New("create plugin input failed")
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		return result, errors.New("create plugin output failed")
	}
	if e := cmd.Start(); e != nil {
		in.Close()
		out.Close()
		return result, errors.New("start plugin failed")
	}
	waited := false
	defer func() {
		in.Close()
		cancel()
		if !waited {
			waitErr := cmd.Wait()
			if err == nil && waitErr != nil {
				err = errors.New("plugin did not exit successfully")
			}
		}
	}()
	stop := context.AfterFunc(ctx, func() { in.Close(); out.Close() })
	defer stop()
	reader := bufio.NewReaderSize(out, protocol.MaxFrame)
	var sequence int
	call := func(method string, params, target any) error {
		sequence++
		id := strconv.Itoa(sequence)
		raw, e := json.Marshal(params)
		if e != nil {
			return errors.New("encode diagnostic request failed")
		}
		deadline := time.Now().Add(protocol.RequestTimeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		frame, e := protocol.Frame(protocol.Request{JSONRPC: "2.0", ID: id, Method: method, Params: raw, Deadline: deadline.UnixMilli()})
		if e != nil {
			return e
		}
		if _, e := in.Write(frame); e != nil {
			return errors.New("plugin request write failed")
		}
		line, e := reader.ReadSlice('\n')
		if e != nil {
			return errors.New("plugin response read failed")
		}
		var response protocol.Response
		if protocol.Decode(line, &response) != nil || response.ID != id {
			return errors.New("invalid plugin response")
		}
		if response.Error != nil {
			return response.Error.Data
		}
		if protocol.Decode(response.Result, target) != nil {
			return errors.New("invalid plugin result")
		}
		return nil
	}
	raw, _ := json.Marshal(settings)
	var caps protocol.Capabilities
	if e := call("plugin.initialize", protocol.Initialization{Version: protocol.Version, Settings: raw}, &caps); e != nil {
		return result, e
	}
	listMethod, readMethod := "metadata.artwork_list", "metadata.artwork_read"
	if !caps.Supports(listMethod) || !caps.Supports(readMethod) {
		listMethod, readMethod = "artwork.list", "artwork.read"
	}
	if caps.Name != navidrome.PluginID || caps.Categories["metadata"].Version != 1 || !caps.Supports("metadata.get") || !caps.Supports(listMethod) || !caps.Supports(readMethod) || listMethod == "artwork.list" && caps.Categories["artwork"].Version != 1 {
		return result, errors.New("unexpected plugin capabilities")
	}
	var doc metadata.Document
	if e := call("metadata.get", metadata.Query{Subject: ref}, &doc); e != nil {
		return result, e
	}
	if doc.Subject != ref {
		return result, errors.New("metadata reference mismatch")
	}
	result.Metadata = true
	var images artwork.Listing
	if e := call(listMethod, artwork.Query{Subject: ref}, &images); e != nil {
		return result, e
	}
	if images.Subject != ref {
		return result, errors.New("artwork reference mismatch")
	}
	result.ArtworkItems = len(images.Items)
	if len(images.Items) > 0 {
		var offset, total int64
		var mime string
		for {
			var chunk artwork.Chunk
			if e := call(readMethod, artwork.Read{ID: images.Items[0].ID, Offset: offset, Limit: artwork.MaxChunk}, &chunk); e != nil {
				return result, e
			}
			if chunk.ID != images.Items[0].ID || chunk.Offset != offset || total != 0 && (total != chunk.Total || mime != chunk.MIME) {
				return result, errors.New("inconsistent artwork chunks")
			}
			total = chunk.Total
			mime = chunk.MIME
			offset += int64(len(chunk.Data))
			if offset == total {
				break
			}
		}
		result.ArtworkBytes = total
	}
	var ack protocol.Accepted
	if e := call("plugin.shutdown", struct{}{}, &ack); e != nil {
		return result, e
	}
	// Wait normally after successful acknowledgement; cancel is only a deadline
	// fallback, not a signal sent to a healthy process before it can finish.
	in.Close()
	waitErr := cmd.Wait()
	waited = true
	if waitErr != nil {
		return result, errors.New("plugin cleanup failed")
	}
	return result, nil
}
