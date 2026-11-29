// Package mdblist fetches aggregated ratings from MDBList by TMDB id.
//
// Endpoint (https://api.mdblist.com/docs): GET /tmdb/movie/{id}?apikey=KEY.
// The response carries a "ratings" array of {source, value, score, votes, url}.
// Parsing is lenient because values may be null, numbers or strings.
package mdblist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.mdblist.com"

var (
	ErrNoKey    = errors.New("mdblist: MDBLIST_API_KEY saknas")
	ErrNotFound = errors.New("mdblist: not found")
)

// Rating is a normalised rating for display.
type Rating struct {
	Source string  `json:"source"` // imdb, tomatoes, popcorn, metacritic, letterboxd
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Max    float64 `json:"max"`
	Votes  int     `json:"votes,omitempty"`
	URL    string  `json:"url,omitempty"`
}

// sources maps MDBList source names to display labels and scale, in display order.
var sources = []struct {
	key, label string
	max        float64
}{
	{"imdb", "IMDb", 10},
	{"tomatoes", "Rotten Tomatoes", 100},
	{"popcorn", "RT publik", 100},
	{"metacritic", "Metacritic", 100},
	{"letterboxd", "Letterboxd", 5},
}

// Client talks to MDBList.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

// New returns a client with defaults.
func New(key string) *Client {
	return &Client{BaseURL: DefaultBaseURL, Key: key, HTTP: &http.Client{Timeout: 8 * time.Second}}
}

// Enabled reports whether a key is configured.
func (c *Client) Enabled() bool { return c != nil && c.Key != "" }

type flexNum float64

func (f *flexNum) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		*f = flexNum(x)
	case string:
		n, _ := strconv.ParseFloat(x, 64)
		*f = flexNum(n)
	}
	return nil
}

// flexURL keeps a rating link only when it is an absolute http(s) URL.
// MDBList sometimes sends a bare id (a number) here instead of a link.
type flexURL string

func (f *flexURL) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil && (strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")) {
		*f = flexURL(s)
	}
	return nil
}

// Ratings returns ratings for a TMDB movie id.
func (c *Client) Ratings(ctx context.Context, tmdbID int64) ([]Rating, error) {
	if !c.Enabled() {
		return nil, ErrNoKey
	}
	u := c.BaseURL + "/tmdb/movie/" + strconv.FormatInt(tmdbID, 10) + "?" + url.Values{"apikey": {c.Key}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // never log the URL: it holds the key
		}
		return nil, fmt.Errorf("mdblist: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mdblist: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Ratings []struct {
			Source string   `json:"source"`
			Value  *flexNum `json:"value"`
			Votes  *flexNum `json:"votes"`
			URL    flexURL  `json:"url"`
		} `json:"ratings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("mdblist: decode: %w", err)
	}
	var out []Rating
	for _, s := range sources {
		for _, r := range body.Ratings {
			if r.Source != s.key || r.Value == nil || *r.Value <= 0 {
				continue
			}
			rt := Rating{Source: s.key, Label: s.label, Value: float64(*r.Value), Max: s.max, URL: string(r.URL)}
			if r.Votes != nil {
				rt.Votes = int(*r.Votes)
			}
			out = append(out, rt)
			break
		}
	}
	return out, nil
}
