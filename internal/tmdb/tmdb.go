// Package tmdb is a small client for The Movie Database API v3.
//
// Docs: https://developer.themoviedb.org/reference. Authentication accepts
// either a v4 "API Read Access Token" (sent as a Bearer header) or a v3 API
// key (sent as the api_key query parameter); both are read from TMDB_API_KEY.
package tmdb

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

const (
	DefaultBaseURL  = "https://api.themoviedb.org/3"
	DefaultImageURL = "https://image.tmdb.org/t/p"
	// PrimaryLang is the UI language; FallbackLang fills gaps.
	PrimaryLang  = "sv-SE"
	FallbackLang = "en-US"
	Region       = "SE"
)

// ErrNoKey is returned when no credentials are configured.
var ErrNoKey = errors.New("tmdb: TMDB_API_KEY saknas")

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("tmdb: not found")

// Client talks to TMDB.
type Client struct {
	BaseURL  string
	ImageURL string
	Key      string
	HTTP     *http.Client
}

// New returns a client with defaults.
func New(key string) *Client {
	return &Client{BaseURL: DefaultBaseURL, ImageURL: DefaultImageURL, Key: key,
		HTTP: &http.Client{Timeout: 10 * time.Second}}
}

// Enabled reports whether credentials are configured.
func (c *Client) Enabled() bool { return c != nil && c.Key != "" }

// isBearer: v4 read access tokens are JWTs (three dot-separated parts).
func (c *Client) isBearer() bool { return strings.Count(c.Key, ".") == 2 && len(c.Key) > 60 }

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if !c.Enabled() {
		return ErrNoKey
	}
	if q == nil {
		q = url.Values{}
	}
	if !c.isBearer() {
		q.Set("api_key", c.Key)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if c.isBearer() {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("tmdb: %s: %w", path, redact(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb: %s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// redact strips the URL (which may contain api_key) from transport errors.
func redact(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// SearchResult is one hit from /search/movie.
type SearchResult struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	PosterPath    string  `json:"poster_path"`
	GenreIDs      []int   `json:"genre_ids"`
	Popularity    float64 `json:"popularity"`
}

// SearchMovies searches by title in Swedish (TMDB falls back to the original
// title when there is no Swedish translation).
func (c *Client) SearchMovies(ctx context.Context, query string) ([]SearchResult, error) {
	var out struct {
		Results []SearchResult `json:"results"`
	}
	q := url.Values{"query": {query}, "language": {PrimaryLang}, "include_adult": {"false"}, "page": {"1"}}
	if err := c.get(ctx, "/search/movie", q, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

// Genre is a TMDB genre.
type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Video is an entry from the videos append.
type Video struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Official bool   `json:"official"`
	Lang     string `json:"iso_639_1"`
}

// Provider is a streaming/rent/buy provider.
type Provider struct {
	ID       int    `json:"provider_id"`
	Name     string `json:"provider_name"`
	LogoPath string `json:"logo_path"`
	Priority int    `json:"display_priority"`
}

// CountryProviders is watch/providers for one region.
type CountryProviders struct {
	Link     string     `json:"link"`
	Flatrate []Provider `json:"flatrate"`
	Free     []Provider `json:"free"`
	Ads      []Provider `json:"ads"`
	Rent     []Provider `json:"rent"`
	Buy      []Provider `json:"buy"`
}

// Details is /movie/{id} with videos and watch/providers appended.
type Details struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	Overview      string  `json:"overview"`
	ReleaseDate   string  `json:"release_date"`
	Runtime       int     `json:"runtime"`
	PosterPath    string  `json:"poster_path"`
	ImdbID        string  `json:"imdb_id"`
	Genres        []Genre `json:"genres"`
	Videos        struct {
		Results []Video `json:"results"`
	} `json:"videos"`
	WatchProviders struct {
		Results map[string]CountryProviders `json:"results"`
	} `json:"watch/providers"`
}

// MovieDetails fetches details in Swedish and fills empty fields (overview,
// title, genres) from English.
func (c *Client) MovieDetails(ctx context.Context, id int64) (*Details, error) {
	var d Details
	q := url.Values{
		"language":               {PrimaryLang},
		"append_to_response":     {"videos,watch/providers"},
		"include_video_language": {"sv,en,null"},
	}
	if err := c.get(ctx, "/movie/"+strconv.FormatInt(id, 10), q, &d); err != nil {
		return nil, err
	}
	if d.Overview == "" || d.Title == "" {
		var en Details
		if err := c.get(ctx, "/movie/"+strconv.FormatInt(id, 10), url.Values{"language": {FallbackLang}}, &en); err == nil {
			if d.Overview == "" {
				d.Overview = en.Overview
			}
			if d.Title == "" {
				d.Title = en.Title
			}
			if d.PosterPath == "" {
				d.PosterPath = en.PosterPath
			}
		}
	}
	return &d, nil
}

// Trailer picks the best YouTube trailer key (Swedish, then official, then any).
func (d *Details) Trailer() string {
	best, bestScore := "", -1
	for _, v := range d.Videos.Results {
		if v.Site != "YouTube" || v.Key == "" {
			continue
		}
		s := 0
		switch v.Type {
		case "Trailer":
			s += 4
		case "Teaser":
			s += 2
		default:
			continue
		}
		if v.Official {
			s++
		}
		if v.Lang == "sv" {
			s += 2
		}
		if s > bestScore {
			best, bestScore = v.Key, s
		}
	}
	return best
}

// Year parses the year from a YYYY-MM-DD date.
func Year(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(date[:4])
	return y
}
