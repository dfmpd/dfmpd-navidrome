// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package checkrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/dfmpd/dfmpd-navidrome/internal/navidrome"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

func TestMain(m *testing.M) {
	if os.Getenv("NAVIDROME_RPC_HELPER") == "1" {
		if e := protocol.Serve(context.Background(), os.Stdin, os.Stdout, navidrome.PluginID, navidrome.Open); e != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestActualSubprocessProtocol(t *testing.T) {
	var pngData bytes.Buffer
	if e := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 8, 8))); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getCoverArt") {
			w.Write(pngData.Bytes())
			return
		}
		v := map[string]any{"status": "ok", "version": "1.16.1"}
		if strings.Contains(r.URL.Path, "getSong") {
			v["song"] = map[string]any{"id": "test-track", "title": "Track", "coverArt": "cover"}
		}
		json.NewEncoder(w).Encode(map[string]any{"subsonic-response": v})
	}))
	defer server.Close()
	t.Setenv("NAVIDROME_RPC_HELPER", "1")
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	result, e := Check(t.Context(), exe, navidrome.Settings{Server: server.URL, Username: "u", Password: "p"}, media.Reference{InstanceID: "home", Kind: "track", ID: "test-track"})
	if e != nil || !result.Metadata || result.ArtworkItems != 1 || result.ArtworkBytes != int64(pngData.Len()) {
		t.Fatal(result, e)
	}
}
