// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package navidrome implements read-only information access to OpenSubsonic.
package navidrome

import (
	"context"
	"crypto/md5" // OpenSubsonic's established password+salt authentication, not password storage.
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

const maxJSON = 2 * 1024 * 1024

type Settings struct {
	Server   string `json:"server"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	APIKey   string `json:"api_key,omitempty"`
}

func (s Settings) Validate() error {
	u, e := url.Parse(s.Server)
	if e != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return invalid("invalid server URL")
	}
	if s.APIKey != "" {
		if s.Username != "" || s.Password != "" {
			return invalid("choose one authentication method")
		}
	} else if s.Username == "" || s.Password == "" {
		return invalid("username and password are required")
	}
	return nil
}

type asset struct {
	data []byte
	mime string
}
type Client struct {
	settings   Settings
	base       *url.URL
	http       *http.Client
	transport  *http.Transport
	lifetime   context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	assets     map[string]asset
	order      []string
	cacheBytes int
	closed     bool
	lyricDocs  map[string]lyricDocument
	lyricOrder []string
}

func New(s Settings) (*Client, error) {
	if e := s.Validate(); e != nil {
		return nil, e
	}
	base, _ := url.Parse(s.Server)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// The default TLS configuration uses system roots and verifies hostnames.
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{settings: s, base: base, transport: transport, lifetime: ctx, cancel: cancel, assets: map[string]asset{}, lyricDocs: map[string]lyricDocument{}, http: &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) Close(context.Context) error {
	c.cancel()
	c.transport.CloseIdleConnections()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.assets = map[string]asset{}
	c.order = nil
	c.cacheBytes = 0
	c.lyricDocs = map[string]lyricDocument{}
	c.lyricOrder = nil
	return nil
}
func invalid(message string) error {
	return &protocol.Error{Code: protocol.InvalidInput, Message: message}
}
func unavailable() error {
	return &protocol.Error{Code: protocol.Unavailable, Message: "Navidrome request failed"}
}

// request performs one GET, without retries or redirects. Auth query values
// are never returned in errors. GET supports original Subsonic and OpenSubsonic
// servers without assuming support for the form POST extension.
func (c *Client) endpoint(method string, params url.Values) (string, error) {
	q := url.Values{"v": {"1.16.1"}, "c": {"dfmpd-navidrome"}, "f": {"json"}}
	for k, v := range params {
		q[k] = append([]string(nil), v...)
	}
	if c.settings.APIKey != "" {
		q.Set("apiKey", c.settings.APIKey)
	} else {
		var salt [16]byte
		if _, e := rand.Read(salt[:]); e != nil {
			return "", unavailable()
		}
		s := hex.EncodeToString(salt[:])
		token := md5.Sum([]byte(c.settings.Password + s))
		q.Set("u", c.settings.Username)
		q.Set("s", s)
		q.Set("t", hex.EncodeToString(token[:]))
	}
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + "/rest/" + method + ".view"
	u.RawPath = ""
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func (c *Client) request(ctx context.Context, method string, params url.Values, limit int) ([]byte, error) {
	ctx, done := context.WithTimeout(ctx, 8*time.Second)
	defer done()
	stop := context.AfterFunc(c.lifetime, done)
	defer stop()
	if c.lifetime.Err() != nil {
		return nil, unavailable()
	}
	location, e := c.endpoint(method, params)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if e != nil {
		return nil, unavailable()
	}
	req.Header.Set("User-Agent", "dfmpd-navidrome/experimental")
	response, e := c.http.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, unavailable()
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, &protocol.Error{Code: protocol.Unauthorized, Message: "Navidrome authentication or permission denied"}
	}
	if response.StatusCode != http.StatusOK {
		return nil, unavailable()
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, unavailable()
	}
	if len(data) > limit {
		return nil, &protocol.Error{Code: protocol.Unavailable, Message: "Navidrome response exceeds size limit"}
	}
	return data, nil
}

type apiResponse struct {
	Response struct {
		Status        string `json:"status"`
		Version       string `json:"version"`
		ServerVersion string `json:"serverVersion"`
		Error         *struct {
			Code int `json:"code"`
		} `json:"error"`
		Song   *entity `json:"song"`
		Album  *entity `json:"album"`
		Artist *struct {
			Albums []entity `json:"album"`
		} `json:"artist"`
		Playlist *entity `json:"playlist"`
		Artists  *struct {
			Index []struct {
				Artist []entity `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
		AlbumList2 *struct {
			Album []entity `json:"album"`
		} `json:"albumList2"`
		Playlists *struct {
			Playlist []entity `json:"playlist"`
		} `json:"playlists"`
		RandomSongs *struct {
			Song []entity `json:"song"`
		} `json:"randomSongs"`
		SearchResult3 *struct {
			Song []entity `json:"song"`
		} `json:"searchResult3"`
		LyricsList json.RawMessage `json:"lyricsList"`
		Extensions []struct {
			Name     string `json:"name"`
			Versions []int  `json:"versions"`
		} `json:"openSubsonicExtensions"`
	} `json:"subsonic-response"`
}
type entity struct {
	Songs   []entity `json:"song"`
	Entries []entity `json:"entry"`
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Name    string   `json:"name"`
	Artist  string   `json:"artist"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album         string   `json:"album"`
	CoverArt      string   `json:"coverArt"`
	Duration      *float64 `json:"duration"`
	MusicBrainzID string   `json:"musicBrainzId"`
}

func decode(data []byte) (apiResponse, error) {
	var r apiResponse
	if json.Unmarshal(data, &r) != nil {
		return r, unavailable()
	}
	switch r.Response.Status {
	case "ok":
		if r.Response.Error != nil {
			return r, unavailable()
		}
		return r, nil
	case "failed":
		if r.Response.Error == nil {
			return r, unavailable()
		}
		return r, apiFailure(r.Response.Error.Code)
	}
	return r, unavailable()
}

func apiFailure(code int) error {
	switch code {
	case 40, 41, 42, 43, 44, 50:
		return &protocol.Error{Code: protocol.Unauthorized, Message: "Navidrome authentication or permission denied"}
	case 70:
		return &protocol.Error{Code: protocol.NotFound, Message: "Navidrome item not found"}
	case 20, 30, 60:
		return &protocol.Error{Code: protocol.Unsupported, Message: "server API version or operation incompatible"}
	}
	return unavailable()
}
func (c *Client) call(ctx context.Context, method string, q url.Values) (apiResponse, error) {
	data, e := c.request(ctx, method, q, maxJSON)
	if e != nil {
		return apiResponse{}, e
	}
	return decode(data)
}

type Info struct {
	APIVersion    string `json:"api_version"`
	ServerVersion string `json:"server_version"`
}

func (c *Client) Ping(ctx context.Context) (Info, error) {
	r, e := c.call(ctx, "ping", nil)
	if e != nil {
		return Info{}, e
	}
	if r.Response.Version == "" {
		return Info{}, unavailable()
	}
	return Info{r.Response.Version, r.Response.ServerVersion}, nil
}

// SampleTrack is diagnostic discovery only, not an advertised Source API.
func (c *Client) SampleTrack(ctx context.Context) (string, error) {
	r, e := c.call(ctx, "getRandomSongs", url.Values{"size": {"1"}})
	if e != nil {
		return "", e
	}
	if r.Response.RandomSongs == nil || len(r.Response.RandomSongs.Song) == 0 || r.Response.RandomSongs.Song[0].ID == "" {
		return "", &protocol.Error{Code: protocol.NotFound, Message: "no accessible test track"}
	}
	return r.Response.RandomSongs.Song[0].ID, nil
}
func (c *Client) lookup(ctx context.Context, ref media.Reference) (entity, error) {
	if ref.Validate() != nil {
		return entity{}, invalid("invalid information reference")
	}
	var method string
	switch ref.Kind {
	case "track":
		method = "getSong"
	case "album":
		method = "getAlbum"
	default:
		return entity{}, &protocol.Error{Code: protocol.Unsupported, Message: "only track and album references are supported"}
	}
	r, e := c.call(ctx, method, url.Values{"id": {ref.ID}})
	if e != nil {
		return entity{}, e
	}
	v := r.Response.Song
	if ref.Kind == "album" {
		v = r.Response.Album
	}
	if v == nil || v.ID != ref.ID {
		return entity{}, unavailable()
	}
	return *v, nil
}
func (c *Client) Get(ctx context.Context, ref media.Reference) (metadata.Document, error) {
	v, e := c.lookup(ctx, ref)
	if e != nil {
		return metadata.Document{}, e
	}
	d := metadata.Document{Subject: ref, Title: v.Title, Album: v.Album, DurationSeconds: v.Duration}
	if ref.Kind == "album" {
		d.Title = v.Name
		if d.Title == "" {
			d.Title = v.Title
		}
	}
	for _, a := range v.Artists {
		if a.Name != "" {
			d.Artists = append(d.Artists, a.Name)
		}
	}
	if len(d.Artists) == 0 && v.Artist != "" {
		d.Artists = []string{v.Artist}
	}
	if d.DurationSeconds != nil && (*d.DurationSeconds < 0 || math.IsNaN(*d.DurationSeconds) || math.IsInf(*d.DurationSeconds, 0)) {
		return metadata.Document{}, unavailable()
	}
	if v.MusicBrainzID != "" {
		kind := "recording"
		if ref.Kind == "album" {
			kind = "release"
		}
		d.ExternalIDs = []media.ExternalID{{Namespace: "musicbrainz", Kind: kind, ID: v.MusicBrainzID}}
	}
	return d, nil
}
