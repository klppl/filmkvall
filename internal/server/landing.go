package server

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"filmkvall/internal/game"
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
// current board. The page's call to action follows the sign-up mode; with
// ?inbjudan={token} (linked from the invite page) it leads back to that
// invite instead. The token is only looked up, never used, and an invalid
// one is ignored: the invite page itself explains a dead link.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if _, ok := UserFrom(r.Context()); ok {
		s.handleHome(w, r)
		return
	}
	data := map[string]any{
		"Title":       "Filmkväll – skrapa fram kvällens film",
		"FullTitle":   true,
		"Description": "Gör varsin hemlig topplista. Filmkväll lägger ihop dem till ett skrapbräde, och på filmkvällen skrapar ni fram filmen. Gratis, i webbläsaren.",
		"BodyClass":   "is-landing", "Script": "landing",
		"Signup": s.Cfg.Signup, "LoginURL": "/login",
		"TicketDate": ticketDate(time.Now()),
	}
	if q := r.URL.Query(); q.Has("inbjudan") {
		// The token is in this URL: never send it on as a referrer.
		w.Header().Set("Referrer-Policy", "no-referrer")
		if tok := q.Get("inbjudan"); tok != "" {
			if info, ok := s.peekInvite(r, tok); ok {
				inv := "/inbjudan/" + tok
				data["Invite"] = &info
				data["InviteURL"] = inv
				data["LoginURL"] = "/login?next=" + url.QueryEscape(inv)
			}
		}
	}
	s.render(w, http.StatusOK, "landing", data)
}

// peekInvite looks an invite token up for display only, under the same rate
// limit as the invite page: misses count, and a blocked client gets nothing.
func (s *Server) peekInvite(r *http.Request, tok string) (game.InviteInfo, bool) {
	if s.inviteLim.blocked(r) {
		return game.InviteInfo{}, false
	}
	info, err := s.Game.LookupInvite(r.Context(), tok)
	if errors.Is(err, game.ErrInviteInvalid) {
		s.inviteLim.hit(r)
		return info, false
	}
	if err != nil {
		log.Printf("landing invite lookup: %v", err)
		return info, false
	}
	return info, true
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

var (
	svWeekdays   = [...]string{"Sön", "Mån", "Tis", "Ons", "Tor", "Fre", "Lör"}
	ticketMonths = [...]string{"jan", "feb", "mar", "apr", "maj", "jun", "jul", "aug", "sep", "okt", "nov", "dec"}
)

// ticketDate prints a date the way a Swedish cinema ticket does: "Mån 30 nov".
func ticketDate(t time.Time) string {
	return svWeekdays[t.Weekday()] + " " + strconv.Itoa(t.Day()) + " " + ticketMonths[t.Month()-1]
}
