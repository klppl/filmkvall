// Package movies caches TMDB metadata, MDBList ratings and poster images.
package movies

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"filmkvall/internal/mdblist"
	"filmkvall/internal/tmdb"
)

const (
	timeFmt    = "2006-01-02 15:04:05"
	DetailsTTL = 7 * 24 * time.Hour
	RatingsTTL = 3 * 24 * time.Hour
	searchTTL  = 15 * time.Minute
)

var ErrNotFound = errors.New("movies: not found")

// Movie is the cached record.
type Movie struct {
	TMDBID        int64
	Title         string
	OriginalTitle string
	Year          int
	PosterPath    string
	GenreIDs      []int
	Overview      string
	Runtime       int
	Genres        []string
	ImdbID        string
	TrailerKey    string
	Providers     Providers
	Ratings       []mdblist.Rating
	DetailsAt     *time.Time
	RatingsAt     *time.Time
}

// Icon returns the genre icon id.
func (m Movie) Icon() string { return IconFor(m.GenreIDs) }

// Providers is the Swedish watch/providers summary.
type Providers struct {
	Link     string     `json:"link,omitempty"`
	Flatrate []Provider `json:"flatrate,omitempty"`
	Rent     []Provider `json:"rent,omitempty"`
	Buy      []Provider `json:"buy,omitempty"`
}

// Provider is one service.
type Provider struct {
	Name     string `json:"name"`
	LogoPath string `json:"logo_path"`
}

// Service is the caching layer.
type Service struct {
	DB      *sql.DB
	TMDB    *tmdb.Client
	MDB     *mdblist.Client
	DataDir string
	Now     func() time.Time

	mu     sync.Mutex
	search map[string]searchEntry
}

type searchEntry struct {
	at  time.Time
	ids []int64
}

// New builds a service.
func New(db *sql.DB, t *tmdb.Client, m *mdblist.Client, dataDir string) *Service {
	return &Service{DB: db, TMDB: t, MDB: m, DataDir: dataDir, Now: time.Now, search: map[string]searchEntry{}}
}

const cols = `tmdb_id, title, original_title, year, poster_path, genre_ids, overview, runtime, genres,
	imdb_id, trailer_key, providers, details_at, ratings, ratings_at`

// Queryer is satisfied by *sql.DB and *sql.Tx.
type Queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func scan(row interface{ Scan(...any) error }) (Movie, error) {
	var m Movie
	var gids, genres, prov, ratings string
	var dAt, rAt sql.NullString
	err := row.Scan(&m.TMDBID, &m.Title, &m.OriginalTitle, &m.Year, &m.PosterPath, &gids, &m.Overview,
		&m.Runtime, &genres, &m.ImdbID, &m.TrailerKey, &prov, &dAt, &ratings, &rAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	_ = json.Unmarshal([]byte(gids), &m.GenreIDs)
	_ = json.Unmarshal([]byte(genres), &m.Genres)
	_ = json.Unmarshal([]byte(prov), &m.Providers)
	_ = json.Unmarshal([]byte(ratings), &m.Ratings)
	m.DetailsAt = parseTime(dAt)
	m.RatingsAt = parseTime(rAt)
	return m, nil
}

func parseTime(s sql.NullString) *time.Time {
	if !s.Valid {
		return nil
	}
	t, err := time.Parse(timeFmt, s.String)
	if err != nil {
		return nil
	}
	return &t
}

// Get reads a cached movie.
func Get(ctx context.Context, q Queryer, id int64) (Movie, error) {
	return scan(q.QueryRowContext(ctx, `SELECT `+cols+` FROM movies WHERE tmdb_id = ?`, id))
}

// GetMany reads several cached movies keyed by id.
func GetMany(ctx context.Context, q Queryer, ids []int64) (map[int64]Movie, error) {
	out := map[int64]Movie{}
	if len(ids) == 0 {
		return out, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, `SELECT `+cols+` FROM movies WHERE tmdb_id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out[m.TMDBID] = m
	}
	return out, rows.Err()
}

// UpsertBasic stores search-level data without touching detail fields.
func UpsertBasic(ctx context.Context, q Queryer, m Movie) error {
	gids, _ := json.Marshal(nonNilInts(m.GenreIDs))
	_, err := q.ExecContext(ctx, `INSERT INTO movies(tmdb_id, title, original_title, year, poster_path, genre_ids)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(tmdb_id) DO UPDATE SET title = excluded.title, original_title = excluded.original_title,
			year = excluded.year,
			poster_path = CASE WHEN excluded.poster_path <> '' THEN excluded.poster_path ELSE movies.poster_path END,
			genre_ids = CASE WHEN movies.details_at IS NULL THEN excluded.genre_ids ELSE movies.genre_ids END,
			updated_at = datetime('now')`,
		m.TMDBID, m.Title, m.OriginalTitle, m.Year, m.PosterPath, string(gids))
	return err
}

func nonNilInts(v []int) []int {
	if v == nil {
		return []int{}
	}
	return v
}

// Search queries TMDB (with a short in-memory cache) and caches results.
func (s *Service) Search(ctx context.Context, query string) ([]Movie, error) {
	key := strings.ToLower(strings.TrimSpace(query))
	if key == "" {
		return nil, nil
	}
	s.mu.Lock()
	e, ok := s.search[key]
	s.mu.Unlock()
	if ok && s.Now().Sub(e.at) < searchTTL {
		return s.ordered(ctx, e.ids)
	}
	res, err := s.TMDB.SearchMovies(ctx, key)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(res))
	for _, r := range res {
		m := Movie{TMDBID: r.ID, Title: r.Title, OriginalTitle: r.OriginalTitle, Year: tmdb.Year(r.ReleaseDate),
			PosterPath: r.PosterPath, GenreIDs: r.GenreIDs}
		if m.Title == "" {
			m.Title = m.OriginalTitle
		}
		if err := UpsertBasic(ctx, s.DB, m); err != nil {
			return nil, err
		}
		ids = append(ids, r.ID)
	}
	s.mu.Lock()
	if len(s.search) > 500 {
		s.search = map[string]searchEntry{}
	}
	s.search[key] = searchEntry{at: s.Now(), ids: ids}
	s.mu.Unlock()
	return s.ordered(ctx, ids)
}

func (s *Service) ordered(ctx context.Context, ids []int64) ([]Movie, error) {
	m, err := GetMany(ctx, s.DB, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Movie, 0, len(ids))
	for _, id := range ids {
		if mv, ok := m[id]; ok {
			out = append(out, mv)
		}
	}
	return out, nil
}

// Ensure makes sure a movie exists in the cache (fetching details if needed).
func (s *Service) Ensure(ctx context.Context, id int64) (Movie, error) {
	m, err := Get(ctx, s.DB, id)
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return m, err
	}
	if err := s.refreshDetails(ctx, id); err != nil {
		if errors.Is(err, tmdb.ErrNotFound) {
			return m, ErrNotFound
		}
		return m, err
	}
	return Get(ctx, s.DB, id)
}

// EnsureGenres returns the movie with genre data, fetching details from TMDB
// when the cached record has no genres and no details yet. A film that still
// has no genres after that genuinely has none.
func (s *Service) EnsureGenres(ctx context.Context, id int64) (Movie, error) {
	m, err := s.Ensure(ctx, id)
	if err != nil || len(m.GenreIDs) > 0 || m.DetailsAt != nil {
		return m, err
	}
	if err := s.refreshDetails(ctx, id); err != nil {
		if errors.Is(err, tmdb.ErrNotFound) {
			return m, ErrNotFound
		}
		return m, err
	}
	return Get(ctx, s.DB, id)
}

// Full returns a movie with details and ratings, refreshing stale data.
// Upstream failures are logged and the cached data is returned.
func (s *Service) Full(ctx context.Context, id int64) (Movie, error) {
	m, err := s.Ensure(ctx, id)
	if err != nil {
		return m, err
	}
	now := s.Now().UTC()
	if s.TMDB.Enabled() && (m.DetailsAt == nil || now.Sub(*m.DetailsAt) > DetailsTTL) {
		if err := s.refreshDetails(ctx, id); err != nil {
			log.Printf("tmdb details %d: %v", id, err)
		}
	}
	if s.MDB.Enabled() && (m.RatingsAt == nil || now.Sub(*m.RatingsAt) > RatingsTTL) {
		s.refreshRatings(ctx, id)
	}
	return Get(ctx, s.DB, id)
}

func (s *Service) refreshDetails(ctx context.Context, id int64) error {
	d, err := s.TMDB.MovieDetails(ctx, id)
	if err != nil {
		return err
	}
	gids := make([]int, 0, len(d.Genres))
	names := make([]string, 0, len(d.Genres))
	for _, g := range d.Genres {
		gids = append(gids, g.ID)
		names = append(names, g.Name)
	}
	var prov Providers
	if p, ok := d.WatchProviders.Results[tmdb.Region]; ok {
		prov.Link = p.Link
		conv := func(in []tmdb.Provider) []Provider {
			var out []Provider
			for _, x := range in {
				out = append(out, Provider{Name: x.Name, LogoPath: x.LogoPath})
			}
			return out
		}
		prov.Flatrate = conv(append(append(p.Flatrate, p.Free...), p.Ads...))
		prov.Rent = conv(p.Rent)
		prov.Buy = conv(p.Buy)
	}
	title := d.Title
	if title == "" {
		title = d.OriginalTitle
	}
	gj, _ := json.Marshal(gids)
	nj, _ := json.Marshal(names)
	pj, _ := json.Marshal(prov)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO movies(tmdb_id, title, original_title, year, poster_path, genre_ids,
			overview, runtime, genres, imdb_id, trailer_key, providers, details_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(tmdb_id) DO UPDATE SET title = excluded.title, original_title = excluded.original_title,
			year = excluded.year, poster_path = excluded.poster_path, genre_ids = excluded.genre_ids,
			overview = excluded.overview, runtime = excluded.runtime, genres = excluded.genres,
			imdb_id = excluded.imdb_id, trailer_key = excluded.trailer_key, providers = excluded.providers,
			details_at = excluded.details_at, updated_at = datetime('now')`,
		id, title, d.OriginalTitle, tmdb.Year(d.ReleaseDate), d.PosterPath, string(gj),
		d.Overview, d.Runtime, string(nj), d.ImdbID, d.Trailer(), string(pj), s.Now().UTC().Format(timeFmt))
	return err
}

// refreshRatings never fails the caller: MDBList is optional. A failed
// attempt still records a timestamp (with a shorter retry) to avoid hammering.
func (s *Service) refreshRatings(ctx context.Context, id int64) {
	r, err := s.MDB.Ratings(ctx, id)
	at := s.Now().UTC()
	if err != nil {
		log.Printf("mdblist %d: %v", id, err)
		// Retry after ~6 hours instead of the full TTL.
		at = at.Add(-RatingsTTL + 6*time.Hour)
		_, _ = s.DB.ExecContext(ctx, `UPDATE movies SET ratings_at = ? WHERE tmdb_id = ?`, at.Format(timeFmt), id)
		return
	}
	if r == nil {
		r = []mdblist.Rating{}
	}
	j, _ := json.Marshal(r)
	_, _ = s.DB.ExecContext(ctx, `UPDATE movies SET ratings = ?, ratings_at = ? WHERE tmdb_id = ?`, string(j), at.Format(timeFmt), id)
}

// Image sizes the proxy accepts.
var imageSizes = map[string]bool{"w92": true, "w185": true, "w342": true, "w500": true, "w780": true}

var imageName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|jpeg|png|svg)$`)

// ValidImage reports whether size/name are acceptable proxy parameters.
func ValidImage(size, name string) bool { return imageSizes[size] && imageName.MatchString(name) }

var imgLocks sync.Map

// ImagePath returns a local file for a TMDB image, downloading it once.
func (s *Service) ImagePath(ctx context.Context, size, name string) (string, error) {
	if !ValidImage(size, name) {
		return "", ErrNotFound
	}
	dir := filepath.Join(s.DataDir, "images", size)
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	mu, _ := imgLocks.LoadOrStore(p, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.TMDB.ImageURL+"/"+size+"/"+name, nil)
	if err != nil {
		return "", err
	}
	resp, err := s.TMDB.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("image HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp(dir, ".dl-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(tmp, io.LimitReader(resp.Body, 8<<20)); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return p, nil
}

// PosterURL returns the app-local URL for a TMDB image path ("/abc.jpg").
func PosterURL(size, path string) string {
	if path == "" {
		return ""
	}
	return "/img/" + size + path
}
