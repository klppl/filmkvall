package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"filmkvall/internal/game"
)

// boardPages are the pages that belong to one board, under /b/{board}/.
var boardPages = []string{"samla", "avstamning", "bradet", "bubblare"}

type boardKey struct{}

// boardFrom returns the board withBoard resolved for this request.
func boardFrom(ctx context.Context) game.Board {
	b, _ := ctx.Value(boardKey{}).(game.Board)
	return b
}

// withBoard resolves {board} and checks that the logged-in user is a member.
// An unknown board and someone else's board get the same bare 404.
func (s *Server) withBoard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := UserFrom(r.Context())
		id, err := strconv.ParseInt(r.PathValue("board"), 10, 64)
		if err != nil || id <= 0 {
			notFound(w, r)
			return
		}
		b, err := s.Game.BoardFor(r.Context(), id, u.ID)
		if errors.Is(err, game.ErrNotFound) {
			notFound(w, r)
			return
		}
		if err != nil {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				handleErr(w, err)
			} else {
				serverError(w, err)
			}
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), boardKey{}, b)))
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		apiError(w, http.StatusNotFound, "Hittades inte.")
		return
	}
	http.NotFound(w, r)
}

func boardURL(id int64, page string) string { return "/b/" + itoa(id) + "/" + page }

func phasePage(p game.Phase) string {
	switch p {
	case game.PhaseReconcile:
		return "avstamning"
	case game.PhaseBoard:
		return "bradet"
	}
	return "samla"
}

// handleBoardHome sends /b/{board}/ to the page for that board's phase.
func (s *Server) handleBoardHome(w http.ResponseWriter, r *http.Request) {
	b := boardFrom(r.Context())
	http.Redirect(w, r, boardURL(b.ID, phasePage(b.Phase)), http.StatusSeeOther)
}

// handleHome sends the user to the current board's phase page, or to /brader.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	b, ok, err := s.Game.CurrentBoard(r.Context(), u.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if !ok {
		http.Redirect(w, r, "/brader", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, boardURL(b.ID, phasePage(b.Phase)), http.StatusSeeOther)
}

// handleOldPage redirects a pre-boards URL (/samla, /bradet, ...) to the same
// page on the current board.
func (s *Server) handleOldPage(page string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := UserFrom(r.Context())
		b, ok, err := s.Game.CurrentBoard(r.Context(), u.ID)
		if err != nil {
			serverError(w, err)
			return
		}
		if !ok {
			http.Redirect(w, r, "/brader", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, boardURL(b.ID, page), http.StatusSeeOther)
	}
}

// boardCard is one board on /brader. Only the caller's own lock state is
// included, never the other member's.
type boardCard struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Phase    string `json:"phase"`
	Status   string `json:"status"`
	Chip     string `json:"-"`
	Revealed int    `json:"revealed"`
	Total    int    `json:"total"`
	Pct      int    `json:"-"`
	Locked   bool   `json:"locked"`
	Done     bool   `json:"done"`
	Created  string `json:"created_at"`
	Date     string `json:"-"`
}

var svMonths = [...]string{"jan.", "feb.", "mars", "apr.", "maj", "juni", "juli", "aug.", "sep.", "okt.", "nov.", "dec."}

func svDate(s string) string {
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return ""
	}
	return strconv.Itoa(t.Day()) + " " + svMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func (s *Server) boardCards(ctx context.Context, uid int64) ([]boardCard, error) {
	list, err := s.Game.Boards(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]boardCard, 0, len(list))
	for _, b := range list {
		c := boardCard{ID: b.ID, Name: b.Name, Phase: string(b.Phase), Status: b.Status(), Revealed: b.Revealed,
			Total: b.Total, Locked: b.Locked, Done: b.Done(), Created: b.CreatedAt, Date: svDate(b.CreatedAt)}
		switch {
		case c.Done:
			c.Chip = "chip-sage"
		case b.Phase == game.PhaseBoard:
			c.Chip = "chip-foil"
		case b.Phase == game.PhaseReconcile:
			c.Chip = "chip-ember"
		}
		if c.Total > 0 {
			c.Pct = c.Revealed * 100 / c.Total
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Server) renderBoards(w http.ResponseWriter, r *http.Request, status int, msg, name string) {
	u, _ := UserFrom(r.Context())
	cards, err := s.boardCards(r.Context(), u.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	s.render(w, status, "brader", map[string]any{"User": u, "Active": "brader", "Title": pageTitles["brader"],
		"BodyClass": "page-brader", "Boards": cards, "Error": msg, "Name": name, "MaxName": game.MaxBoardName})
}

func (s *Server) handleBoards(w http.ResponseWriter, r *http.Request) {
	s.renderBoards(w, r, http.StatusOK, "", "")
}

func (s *Server) handleBoardCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	name := r.PostFormValue("name")
	id, err := s.Game.CreateBoard(r.Context(), u.ID, name)
	var ge *game.Error
	if errors.As(err, &ge) {
		s.renderBoards(w, r, ge.Status, ge.Msg, name)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, boardURL(id, "samla"), http.StatusSeeOther)
}

func (s *Server) handleAPIBoards(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	cards, err := s.boardCards(r.Context(), u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"boards": cards})
}
