package server

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"filmkvall/internal/mdblist"
	"filmkvall/internal/movies"
	"filmkvall/internal/tmdb"
)

// movieCard is the compact film shape used in lists and search.
type movieCard struct {
	TMDBID        int64  `json:"tmdb_id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title,omitempty"`
	Year          int    `json:"year,omitempty"`
	Poster        string `json:"poster,omitempty"`
}

func card(m movies.Movie) movieCard {
	c := movieCard{TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, Poster: movies.PosterURL("w342", m.PosterPath)}
	if m.OriginalTitle != m.Title {
		c.OriginalTitle = m.OriginalTitle
	}
	return c
}

type providerJSON struct {
	Name string `json:"name"`
	Logo string `json:"logo,omitempty"`
}

// movieDetail is the full shape for the detail sheet.
type movieDetail struct {
	movieCard
	PosterLarge string           `json:"poster_large,omitempty"`
	Runtime     int              `json:"runtime,omitempty"`
	Overview    string           `json:"overview,omitempty"`
	Genres      []string         `json:"genres"`
	Icon        string           `json:"icon"`
	Ratings     []mdblist.Rating `json:"ratings"`
	TrailerURL  string           `json:"trailer_url,omitempty"`
	TMDBURL     string           `json:"tmdb_url"`
	IMDbURL     string           `json:"imdb_url,omitempty"`
	Providers   struct {
		Link     string         `json:"link,omitempty"`
		Flatrate []providerJSON `json:"flatrate"`
		Rent     []providerJSON `json:"rent"`
		Buy      []providerJSON `json:"buy"`
	} `json:"providers"`
}

func detail(m movies.Movie) movieDetail {
	d := movieDetail{movieCard: card(m), PosterLarge: movies.PosterURL("w780", m.PosterPath), Runtime: m.Runtime,
		Overview: m.Overview, Genres: m.Genres, Icon: m.Icon(), Ratings: m.Ratings,
		TMDBURL: "https://www.themoviedb.org/movie/" + itoa(m.TMDBID)}
	if d.Genres == nil {
		d.Genres = []string{}
	}
	if d.Ratings == nil {
		d.Ratings = []mdblist.Rating{}
	}
	if m.TrailerKey != "" {
		d.TrailerURL = "https://www.youtube.com/watch?v=" + m.TrailerKey
	}
	if m.ImdbID != "" {
		d.IMDbURL = "https://www.imdb.com/title/" + m.ImdbID + "/"
	}
	conv := func(in []movies.Provider) []providerJSON {
		out := []providerJSON{}
		for _, p := range in {
			out = append(out, providerJSON{Name: p.Name, Logo: movies.PosterURL("w92", p.LogoPath)})
		}
		return out
	}
	d.Providers.Link = m.Providers.Link
	d.Providers.Flatrate = conv(m.Providers.Flatrate)
	d.Providers.Rent = conv(m.Providers.Rent)
	d.Providers.Buy = conv(m.Providers.Buy)
	return d
}

type searchHit struct {
	movieCard
	InList bool `json:"in_list"`
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) < 2 {
		writeJSON(w, http.StatusOK, map[string]any{"results": []searchHit{}})
		return
	}
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	res, err := s.Movies.Search(r.Context(), q)
	if err != nil {
		if errors.Is(err, tmdb.ErrNoKey) {
			apiError(w, http.StatusServiceUnavailable, "TMDB-nyckel saknas på servern (TMDB_API_KEY).")
			return
		}
		log.Printf("search: %v", err)
		apiError(w, http.StatusBadGateway, "Sökningen misslyckades. Försök igen.")
		return
	}
	// Only the caller's own list is consulted.
	mine := map[int64]bool{}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT tmdb_id FROM list_items WHERE user_id = ?`, u.ID)
	if err == nil {
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			mine[id] = true
		}
		rows.Close()
	}
	out := make([]searchHit, 0, len(res))
	for _, m := range res {
		out = append(out, searchHit{movieCard: card(m), InList: mine[m.TMDBID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	size, name := r.PathValue("size"), r.PathValue("name")
	if !movies.ValidImage(size, name) {
		http.NotFound(w, r)
		return
	}
	p, err := s.Movies.ImagePath(r.Context(), size, name)
	if err != nil {
		log.Printf("image %s/%s: %v", size, name, err)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
	if strings.HasSuffix(name, ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	http.ServeFile(w, r, p)
}

func apiError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
