// Package fakeapi serves a tiny fake TMDB + MDBList for tests and local
// development without API keys. It mimics only the endpoints the app uses.
package fakeapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
)

// Movie is a fake catalog entry.
type Movie struct {
	ID       int64
	Title    string // Swedish title ("" = no Swedish translation)
	Original string
	Year     int
	Genres   []int
	Overview string // Swedish overview ("" = only English)
}

var genreNames = map[int]string{878: "Science fiction", 27: "Skräck", 35: "Komedi", 18: "Drama", 53: "Thriller",
	80: "Kriminal", 28: "Action", 12: "Äventyr", 14: "Fantasy", 16: "Animerat", 10749: "Romantik", 10752: "Krig",
	37: "Western", 9648: "Mysterium", 99: "Dokumentär"}

var genreCycle = []int{878, 27, 35, 18, 53, 80, 28, 14, 16, 10749, 10752, 37, 9648, 99, 12}

var words1 = []string{"Den sista", "Natten i", "Ljuset över", "Skuggor av", "Vägen till", "Hemligheten i", "Stormen över", "Drömmar om", "Resan till", "Tystnaden i"}
var words2 = []string{"Stockholm", "Norrland", "havet", "staden", "månen", "skogen", "öknen", "Paris", "vintern", "stjärnorna", "dalen", "fyren"}

// Catalog returns n deterministic fake movies with ids 1001..1000+n.
func Catalog(n int) []Movie {
	out := make([]Movie, n)
	for i := range out {
		g := genreCycle[i%len(genreCycle)]
		g2 := genreCycle[(i*7+3)%len(genreCycle)]
		title := fmt.Sprintf("%s %s", words1[i%len(words1)], words2[(i/len(words1))%len(words2)])
		if i >= len(words1)*len(words2) {
			title += fmt.Sprintf(" %d", i/(len(words1)*len(words2))+1)
		}
		m := Movie{ID: int64(1001 + i), Title: title, Original: "The " + title, Year: 1960 + (i*7)%65,
			Genres: []int{g, g2}, Overview: "En fiktiv film om " + strings.ToLower(title) + "."}
		if i%9 == 4 {
			m.Overview = "" // English only, tests the fallback
		}
		out[i] = m
	}
	return out
}

// Server is the fake API.
type Server struct {
	Movies       map[int64]Movie
	MDBListDown  atomic.Bool
	TMDBCalls    atomic.Int64
	MDBListCalls atomic.Int64
}

// New builds a fake with n catalog movies.
func New(n int) *Server {
	s := &Server{Movies: map[int64]Movie{}}
	for _, m := range Catalog(n) {
		s.Movies[m.ID] = m
	}
	return s
}

// Handler serves TMDB under /3, images under /t/p and MDBList under /mdb.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /3/search/movie", s.search)
	mux.HandleFunc("GET /3/movie/{id}", s.details)
	mux.HandleFunc("GET /t/p/{size}/{name}", s.image)
	mux.HandleFunc("GET /mdb/tmdb/movie/{id}", s.mdb)
	return mux
}

func (s *Server) authed(r *http.Request) bool {
	return r.URL.Query().Get("api_key") != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) title(m Movie, lang string) string {
	if strings.HasPrefix(lang, "sv") && m.Title != "" {
		return m.Title
	}
	return m.Original
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	s.TMDBCalls.Add(1)
	if !s.authed(r) {
		http.Error(w, `{"status_code":7}`, 401)
		return
	}
	q := strings.ToLower(r.URL.Query().Get("query"))
	lang := r.URL.Query().Get("language")
	var res []map[string]any
	for id := int64(1001); id < int64(1001+len(s.Movies)) && len(res) < 20; id++ {
		m := s.Movies[id]
		if !strings.Contains(strings.ToLower(m.Title), q) && !strings.Contains(strings.ToLower(m.Original), q) {
			continue
		}
		res = append(res, map[string]any{"id": m.ID, "title": s.title(m, lang), "original_title": m.Original,
			"release_date": fmt.Sprintf("%d-05-01", m.Year), "poster_path": fmt.Sprintf("/p%d.svg", m.ID), "genre_ids": m.Genres})
	}
	if res == nil {
		res = []map[string]any{}
	}
	writeJSON(w, map[string]any{"page": 1, "results": res, "total_results": len(res)})
}

func (s *Server) details(w http.ResponseWriter, r *http.Request) {
	s.TMDBCalls.Add(1)
	if !s.authed(r) {
		http.Error(w, `{"status_code":7}`, 401)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, ok := s.Movies[id]
	if !ok {
		http.Error(w, `{"status_code":34}`, 404)
		return
	}
	lang := r.URL.Query().Get("language")
	overview := "An invented film called " + m.Original + "."
	if strings.HasPrefix(lang, "sv") {
		overview = m.Overview
	}
	var genres []map[string]any
	for _, g := range m.Genres {
		genres = append(genres, map[string]any{"id": g, "name": genreNames[g]})
	}
	out := map[string]any{"id": m.ID, "title": s.title(m, lang), "original_title": m.Original, "overview": overview,
		"release_date": fmt.Sprintf("%d-05-01", m.Year), "runtime": 85 + int(m.ID%60), "poster_path": fmt.Sprintf("/p%d.svg", m.ID),
		"imdb_id": fmt.Sprintf("tt%07d", m.ID), "genres": genres}
	if strings.Contains(r.URL.Query().Get("append_to_response"), "videos") {
		out["videos"] = map[string]any{"results": []map[string]any{
			{"key": "dQw4w9WgXcQ", "site": "YouTube", "type": "Trailer", "official": true, "iso_639_1": "en"}}}
		prov := map[string]any{}
		if m.ID%7 != 0 {
			prov["SE"] = map[string]any{"link": "https://www.themoviedb.org/movie/" + strconv.FormatInt(m.ID, 10) + "/watch?locale=SE",
				"flatrate": []map[string]any{{"provider_id": 8, "provider_name": "Netflix", "logo_path": "/logo8.svg", "display_priority": 1}},
				"rent":     []map[string]any{{"provider_id": 2, "provider_name": "Apple TV", "logo_path": "/logo2.svg", "display_priority": 2}}}
		}
		out["watch/providers"] = map[string]any{"results": prov}
	}
	writeJSON(w, out)
}

var palette = []string{"#3b1f2b", "#1f2f3b", "#2b3b1f", "#3b2f1f", "#2a1f3b", "#1f3b33", "#3b1f1f"}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(name, "p"), "logo"), ".svg"), 10, 64)
	m := s.Movies[id]
	label := m.Title
	if strings.HasPrefix(name, "logo") {
		label = "TV"
	}
	bg := palette[id%int64(len(palette))]
	w.Header().Set("Content-Type", "image/svg+xml")
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 300"><defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="#0b0a09"/></linearGradient></defs><rect width="200" height="300" fill="url(#g)"/><circle cx="100" cy="110" r="46" fill="none" stroke="#e8c37a" stroke-opacity=".5" stroke-width="2"/><text x="100" y="230" fill="#efe6d6" font-family="Georgia,serif" font-size="15" text-anchor="middle">%s</text><text x="100" y="252" fill="#a89f91" font-family="sans-serif" font-size="11" text-anchor="middle">%d</text></svg>`,
		bg, xmlEscape(label), m.Year)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func (s *Server) mdb(w http.ResponseWriter, r *http.Request) {
	s.MDBListCalls.Add(1)
	if s.MDBListDown.Load() {
		http.Error(w, "down", 503)
		return
	}
	if r.URL.Query().Get("apikey") == "" {
		http.Error(w, "unauthorized", 401)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if _, ok := s.Movies[id]; !ok {
		http.Error(w, "not found", 404)
		return
	}
	writeJSON(w, map[string]any{"title": "x", "ratings": []map[string]any{
		{"source": "imdb", "value": 5.0 + float64(id%50)/10, "score": 70, "votes": 12345, "url": "https://www.imdb.com/title/tt" + strconv.FormatInt(id, 10)},
		{"source": "metacritic", "value": 40 + id%60, "score": 60, "votes": 30},
		{"source": "tomatoes", "value": nil, "score": nil},
		{"source": "letterboxd", "value": "3.6", "score": 72},
	}})
}
