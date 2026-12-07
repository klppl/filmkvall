package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"filmkvall/internal/game"
	"filmkvall/internal/movies"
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
	Size     int    `json:"size"`
	Rules    string `json:"rules"`
	Waiting  bool   `json:"waiting"`
	Partner  string `json:"partner,omitempty"` // display name, once joined
	// PartnerUser is the partner's username: only shown to board members.
	PartnerUser string      `json:"-"`
	Invite      *inviteView `json:"-"`          // creator only, never in the API
	CanDelete   bool        `json:"can_delete"` // the caller created the board
}

var svMonths = [...]string{"jan.", "feb.", "mars", "apr.", "maj", "juni", "juli", "aug.", "sep.", "okt.", "nov.", "dec."}

func svDate(s string) string {
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return ""
	}
	return strconv.Itoa(t.Day()) + " " + svMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// boardCards lists the caller's boards. With withInvite the creator's
// invite panel is filled in (HTML page only; the JSON API never has tokens).
func (s *Server) boardCards(r *http.Request, uid int64, withInvite bool) ([]boardCard, error) {
	list, err := s.Game.Boards(r.Context(), uid)
	if err != nil {
		return nil, err
	}
	out := make([]boardCard, 0, len(list))
	for _, b := range list {
		c := boardCard{ID: b.ID, Name: b.Name, Phase: string(b.Phase), Status: b.Status(), Revealed: b.Revealed,
			Total: b.Total, Locked: b.Locked, Done: b.Done(), Created: b.CreatedAt, Date: svDate(b.CreatedAt),
			Size: b.Size, Rules: b.RulesText(), Waiting: b.Waiting(), Partner: b.PartnerName(),
			CanDelete: b.CreatedBy == uid}
		if b.Partner != nil {
			c.PartnerUser = b.Partner.Username
		}
		if withInvite {
			if c.Invite, err = s.inviteView(r, b.Board, "/brader"); err != nil {
				return nil, err
			}
		}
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

// quotaRows is how many quota rows the create form offers.
const quotaRows = 4

type genreOpt struct {
	ID      int
	Name    string
	Checked bool
}

type quotaRow struct {
	Genre int
	Min   string
}

// createForm is the /brader create form, refilled after a validation error.
type createForm struct {
	Name    string
	Size    string
	Genres  []genreOpt
	Quotas  []quotaRow
	Open    bool // show "Fler regler" expanded
	MaxName int
	MinSize int
	MaxSize int
}

func newCreateForm() createForm {
	f := createForm{Size: strconv.Itoa(game.DefaultSize), MaxName: game.MaxBoardName, MinSize: game.MinSize, MaxSize: game.MaxSize}
	for _, g := range movies.Genres {
		f.Genres = append(f.Genres, genreOpt{ID: g.ID, Name: g.Name})
	}
	f.Quotas = make([]quotaRow, quotaRows)
	return f
}

// parseCreateForm reads name, size, genre lock and quota rows. Shape errors
// come back as game errors; the rules themselves are validated by the game.
func parseCreateForm(r *http.Request) (createForm, game.Rules, error) {
	f := newCreateForm()
	f.Name = r.PostFormValue("name")
	var rules game.Rules
	var err error
	if v := strings.TrimSpace(r.PostFormValue("size")); v != "" {
		f.Size = v
		if rules.Size, err = strconv.Atoi(v); err != nil || rules.Size == 0 {
			err = game.ErrBoardSize
		}
	}
	checked := map[int]bool{}
	for _, v := range r.PostForm["genre"] {
		g, perr := strconv.Atoi(v)
		if perr != nil {
			err = game.ErrBadGenre
			continue
		}
		checked[g] = true
		rules.Genres = append(rules.Genres, g)
	}
	for i := range f.Genres {
		f.Genres[i].Checked = checked[f.Genres[i].ID]
	}
	qg, qm := r.PostForm["qg"], r.PostForm["qm"]
	for i := 0; i < len(qg) && i < quotaRows; i++ {
		g, _ := strconv.Atoi(qg[i])
		min := ""
		if i < len(qm) {
			min = strings.TrimSpace(qm[i])
		}
		f.Quotas[i] = quotaRow{Genre: g, Min: min}
		if g == 0 {
			continue // empty row
		}
		n, perr := strconv.Atoi(min)
		if perr != nil {
			err = game.ErrBadQuota
			continue
		}
		rules.Quotas = append(rules.Quotas, game.Quota{Genre: g, Min: n})
	}
	f.Open = len(rules.Genres) > 0
	for _, q := range f.Quotas {
		f.Open = f.Open || q.Genre != 0
	}
	return f, rules, err
}

func (s *Server) renderBoards(w http.ResponseWriter, r *http.Request, status int, msg string, form createForm) {
	u, _ := UserFrom(r.Context())
	cards, err := s.boardCards(r, u.ID, true)
	if err != nil {
		serverError(w, err)
		return
	}
	s.render(w, status, "brader", map[string]any{"User": u, "Active": "brader", "Title": pageTitles["brader"],
		"BodyClass": "page-brader", "Boards": cards, "Error": msg, "Form": form, "InviteJS": true, "Script": "brader"})
}

func (s *Server) handleBoards(w http.ResponseWriter, r *http.Request) {
	s.renderBoards(w, r, http.StatusOK, "", newCreateForm())
}

func (s *Server) handleBoardCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return
	}
	form, rules, err := parseCreateForm(r)
	var id int64
	if err == nil {
		id, err = s.Game.CreateBoard(r.Context(), u.ID, form.Name, rules)
	}
	var ge *game.Error
	if errors.As(err, &ge) {
		s.renderBoards(w, r, ge.Status, ge.Msg, form)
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
	cards, err := s.boardCards(r, u.ID, false)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"boards": cards})
}

// handleBoardDelete deletes a board for its creator: 403 for the partner,
// 404 for anyone else and for an unknown board.
func (s *Server) handleBoardDelete(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	id, err := strconv.ParseInt(r.PathValue("board"), 10, 64)
	if err != nil || id <= 0 {
		notFound(w, r)
		return
	}
	if err := s.Game.DeleteBoard(r.Context(), u.ID, id); err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
