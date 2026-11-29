package server

import (
	"log"
	"net/http"
)

// landingPosters are the only TMDB poster files the public landing page may
// load. They go through the same on-disk image cache as everything else.
var landingPosters = map[string]bool{
	"pEzNVQfdzYDzVK0XqxERIw2x2se.jpg": true, // Arrival
	"yQvGrMoipbRoddT0ZR8tPoR7NfX.jpg": true, // Interstellar
	"7IiTTgloJzvGI1TAYymCfbfl3vT.jpg": true, // Parasite
	"k9IAS4TehZFcKi4HVByxZNPfqex.jpg": true, // Children of Men
	"dmJW8IAKHKxFNiUnoDR7JfsK7Rp.jpg": true, // Ex Machina
	"tjK063yCgaBAluVU72rZ6PKPH2l.jpg": true, // Big Fish
	"7LEI8ulZzO5gy9Ww2NVCrKmHeDZ.jpg": true, // Midsommar
	"gnAfqiV7yO3Jq9IntTmwkcaICqc.jpg": true, // Palm Springs
	"nBM9MMa2WCwvMG4IJ3eiGUdbPe6.jpg": true, // Edge of Tomorrow
	"4GFPuL14eXi66V96xBWY73Y9PfR.jpg": true, // Hereditary
	"eCOtqtfvn7mxGl6nfmq4b1exJRc.jpg": true, // Her
	"khBQ6nN5FLfg9XgPXIZDkABJjqo.jpg": true, // Pan's Labyrinth
	"sNjL6SqErDBE8OUZlrDLkexfsCj.jpg": true, // Looper
	"6XN1vxHc7kUSqNWtaQKN45J5x2v.jpg": true, // Uncut Gems
	"tzGY49kseSE9QAKk47uuDGwnSCu.jpg": true, // The Thing
	"tuGlQkqLxnodDSk6mp5c2wvxUEd.jpg": true, // District 9
	"kw6YQudA0TMcNmGUGy5XIw7zbnV.jpg": true, // Snowpiercer
	"eWdyYQreja6JGCzqHWXpWHDrrPo.jpg": true, // The Grand Budapest Hotel
	"7fn624j5lj3xTme2SgiLCeuedmO.jpg": true, // Whiplash
	"tFXcEccSQMf3lfhfXKSU9iRBpa3.jpg": true, // Get Out
}

// handleRoot shows the landing page to visitors and sends players to their
// current board.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if _, ok := UserFrom(r.Context()); ok {
		s.handleHome(w, r)
		return
	}
	s.render(w, http.StatusOK, "landing", map[string]any{
		"Title": "Filmkväll – ingen behöver bestämma", "BodyClass": "is-landing", "Script": "landing",
	})
}

// handleLandingPoster serves one of the allowlisted posters without login.
func (s *Server) handleLandingPoster(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !landingPosters[name] {
		http.NotFound(w, r)
		return
	}
	p, err := s.Movies.ImagePath(r.Context(), "w342", name)
	if err != nil {
		log.Printf("landing poster %s: %v", name, err)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
	http.ServeFile(w, r, p)
}
