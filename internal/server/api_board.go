package server

import (
	"context"
	"net/http"

	"filmkvall/internal/auth"
	"filmkvall/internal/game"
	"filmkvall/internal/movies"
)

const settingChosenBy = "show_chosen_by"

func (s *Server) boardRoutes(auth, b func(string, http.HandlerFunc)) {
	b("GET /api/b/{board}/board", s.handleBoard)
	b("POST /api/b/{board}/board/random", s.handleBoardRandom)
	b("POST /api/b/{board}/board/tiles/{id}/reveal", s.handleReveal)
	b("GET /api/b/{board}/board/tiles/{id}", s.handleTile)
	b("POST /api/b/{board}/board/tiles/{id}/swap", s.handleSwap)
	b("POST /api/b/{board}/board/tiles/{id}/remix", s.handleRemix)
	b("GET /api/b/{board}/tonight", s.handleTonight)
	b("GET /api/b/{board}/pool", s.handlePool)
	b("POST /api/b/{board}/pool", s.handlePoolAdd)
	b("GET /api/b/{board}/history", s.handleHistory)

	// Global: seen films and ratings span all boards.
	auth("GET /api/history", s.handleAllHistory)
	auth("PUT /api/settings", s.handleSettings)
	auth("GET /api/seen", s.handleSeen)
	auth("POST /api/seen", s.handleSeenAdd)
	auth("PUT /api/seen/{id}/rating", s.handleRate)
}

// tileJSON is the ONLY shape a tile has on the wire. For hidden tiles it
// carries an opaque id, the tile number and the genre icon — never the film.
type tileJSON struct {
	ID       string     `json:"id"`
	N        int        `json:"n"`
	Icon     string     `json:"icon"`
	Revealed bool       `json:"revealed"`
	Film     *movieCard `json:"film,omitempty"`
	Seen     bool       `json:"seen,omitempty"`
}

type tonightJSON struct {
	movieCard
	Source string `json:"source"`
	At     string `json:"at"`
}

func (s *Server) tonight(ctx context.Context, board int64) *tonightJSON {
	t, ok, err := s.Game.Tonight(ctx, board)
	if err != nil || !ok {
		return nil
	}
	c := s.cardOf(ctx, t.TMDBID)
	if c == nil {
		return nil
	}
	return &tonightJSON{movieCard: *c, Source: t.Source, At: t.At}
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	bd := boardFrom(ctx)
	tiles, err := s.Game.Tiles(ctx, bd.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	ids := make([]int64, 0, len(tiles))
	for _, t := range tiles {
		ids = append(ids, t.TMDBID)
	}
	ms, err := movies.GetMany(ctx, s.DB, ids)
	if err != nil {
		handleErr(w, err)
		return
	}
	u, _ := UserFrom(ctx)
	seen := map[int64]bool{}
	if list, err := s.Game.Seen(ctx, game.BoardCircle(bd, u.ID)); err == nil {
		for _, e := range list {
			seen[e.TMDBID] = true
		}
	}
	out := make([]tileJSON, 0, len(tiles))
	for _, t := range tiles {
		m := ms[t.TMDBID]
		tj := tileJSON{ID: t.ID, N: t.Position + 1, Icon: m.Icon(), Revealed: t.Revealed}
		if t.Revealed {
			c := card(m)
			tj.Film = &c
			tj.Seen = seen[t.TMDBID]
		}
		out = append(out, tj)
	}
	pool, _ := s.Game.Pool(ctx, bd.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"tiles": out, "size": bd.Size, "tonight": s.tonight(ctx, bd.ID), "pool_count": len(pool),
		"show_chosen_by": s.Game.Setting(ctx, u.ID, settingChosenBy, true),
	})
}

func (s *Server) handleBoardRandom(w http.ResponseWriter, r *http.Request) {
	id, err := s.Game.RandomHidden(r.Context(), boardFrom(r.Context()).ID)
	if err != nil {
		if err == game.ErrNotFound {
			apiError(w, http.StatusConflict, "Alla rutor är redan skrapade.")
			return
		}
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"tile_id": id})
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	film, err := s.Game.Reveal(r.Context(), boardFrom(r.Context()).ID, u.ID, r.PathValue("id"))
	if err != nil {
		handleErr(w, err)
		return
	}
	m, err := movies.Get(r.Context(), s.DB, film)
	if err != nil {
		handleErr(w, err)
		return
	}
	c := card(m)
	writeJSON(w, http.StatusOK, map[string]any{"tile_id": r.PathValue("id"), "film": c,
		"poster_large":    movies.PosterURL("w780", m.PosterPath),
		"rejected_before": s.Game.RejectedBefore(r.Context(), boardFrom(r.Context()).ID, film)})
}

type fullJSON struct {
	movieDetail
	TileID   string `json:"tile_id,omitempty"`
	ChosenBy string `json:"chosen_by,omitempty"`
	Seen     *struct {
		Mine   float64 `json:"mine"`
		Theirs float64 `json:"theirs"`
		Both   bool    `json:"both"`
	} `json:"seen"`
	OtherName string `json:"other_name"`
	// RejectedBefore: the film was already swapped out or mixed back once on
	// this board, so it cannot be rejected again.
	RejectedBefore bool `json:"rejected_before,omitempty"`
}

// full is a film's detail sheet on a board. Ratings and "valdes av" only
// involve the two members of this board.
func (s *Server) full(ctx context.Context, u auth.User, bd game.Board, tmdbID int64) (fullJSON, error) {
	m, err := s.Movies.Full(ctx, tmdbID)
	if err != nil {
		return fullJSON{}, err
	}
	f := fullJSON{movieDetail: detail(m), OtherName: bd.PartnerName(), RejectedBefore: s.Game.RejectedBefore(ctx, bd.ID, tmdbID)}
	if s.Game.Setting(ctx, u.ID, settingChosenBy, true) {
		f.ChosenBy = chosenByText(game.ChosenBy(ctx, s.DB, bd.ID, tmdbID), u, bd)
	}
	if e, ok, err := s.Game.SeenStatus(ctx, game.BoardCircle(bd, u.ID), tmdbID); err == nil && ok {
		f.Seen = &struct {
			Mine   float64 `json:"mine"`
			Theirs float64 `json:"theirs"`
			Both   bool    `json:"both"`
		}{e.Mine, e.Theirs, e.Both}
	}
	return f, nil
}

// chosenByText turns a pot mask (bit 1 = position 1, bit 2 = position 2)
// into a name.
func chosenByText(mask int, u auth.User, bd game.Board) string {
	switch {
	case mask == 3:
		return "båda"
	case mask == 1<<(bd.Position-1):
		return u.Name
	case bd.Partner != nil && mask == 1<<(bd.Partner.Position-1):
		return bd.Partner.Name
	}
	return ""
}

func (s *Server) handleTile(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	film, err := s.Game.RevealedFilm(r.Context(), bd.ID, r.PathValue("id"))
	if err != nil {
		handleErr(w, err)
		return
	}
	f, err := s.full(r.Context(), u, bd, film)
	if err != nil {
		handleErr(w, err)
		return
	}
	f.TileID = r.PathValue("id")
	writeJSON(w, http.StatusOK, f)
}

// handleSwap swaps the revealed film for a random reserve. The reserves are
// hidden, so nobody can pick one: the client scratches the drawn one forward.
func (s *Server) handleSwap(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	y, err := s.Game.Swap(r.Context(), bd.ID, u.ID, r.PathValue("id"), 0)
	if err != nil {
		handleErr(w, err)
		return
	}
	f, err := s.full(r.Context(), u, bd, y)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tonight": f})
}

// handleRemix covers the revealed film again, reshuffles the hidden tiles and
// returns a new hidden tile to scratch.
func (s *Server) handleRemix(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	id, err := s.Game.Remix(r.Context(), boardFrom(r.Context()).ID, u.ID, r.PathValue("id"))
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"tile_id": id})
}

func (s *Server) handleTonight(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	t, ok, err := s.Game.Tonight(r.Context(), bd.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"tonight": nil})
		return
	}
	f, err := s.full(r.Context(), u, bd, t.TMDBID)
	if err != nil {
		handleErr(w, err)
		return
	}
	if t.Source == "bubblare" {
		f.ChosenBy = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"tonight": f, "source": t.Source, "at": t.At})
}

// handlePool gives only how many reserves there are: which films they are
// stays hidden until one is scratched forward in a swap.
func (s *Server) handlePool(w http.ResponseWriter, r *http.Request) {
	ids, err := s.Game.Pool(r.Context(), boardFrom(r.Context()).ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(ids)})
}

func (s *Server) handlePoolAdd(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var b idBody
	if err := decode(r, &b); err != nil || b.TMDBID <= 0 {
		apiError(w, http.StatusBadRequest, "Ogiltig film.")
		return
	}
	if err := s.ensureFilm(r.Context(), b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.Game.AddBubblare(r.Context(), boardFrom(r.Context()).ID, u.ID, b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	s.handlePool(w, r)
}

// handleHistory is one board's swap log.
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	sw, err := s.Game.Swaps(r.Context(), boardFrom(r.Context()).ID)
	s.writeHistory(w, r, sw, err)
}

// handleAllHistory is the swap log of every board the caller is a member of.
func (s *Server) handleAllHistory(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	sw, err := s.Game.AllSwaps(r.Context(), u.ID)
	s.writeHistory(w, r, sw, err)
}

func (s *Server) writeHistory(w http.ResponseWriter, r *http.Request, sw []game.SwapEntry, err error) {
	ctx := r.Context()
	if err != nil {
		handleErr(w, err)
		return
	}
	type entry struct {
		Rejected *movieCard `json:"rejected"`
		Chosen   *movieCard `json:"chosen"`
		By       string     `json:"by"`
		At       string     `json:"at"`
		Board    string     `json:"board"`
		BoardID  int64      `json:"board_id"`
	}
	out := []entry{}
	for _, e := range sw {
		out = append(out, entry{Rejected: s.cardOf(ctx, e.Rejected), Chosen: s.cardOf(ctx, e.Chosen), By: e.By, At: e.At,
			Board: e.BoardName, BoardID: e.BoardID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"swaps": out})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var b struct {
		ShowChosenBy *bool `json:"show_chosen_by"`
	}
	if err := decode(r, &b); err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltig inställning.")
		return
	}
	if b.ShowChosenBy != nil {
		if err := s.Game.SetSetting(r.Context(), u.ID, settingChosenBy, *b.ShowChosenBy); err != nil {
			handleErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"show_chosen_by": s.Game.Setting(r.Context(), u.ID, settingChosenBy, true)})
}

func (s *Server) handleSeen(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	ctx := r.Context()
	partners, err := s.Game.Partners(ctx, u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	circle := []int64{u.ID}
	for _, p := range partners {
		circle = append(circle, p.UserID)
	}
	list, err := s.Game.Seen(ctx, circle)
	if err != nil {
		handleErr(w, err)
		return
	}
	otherName := ""
	switch len(partners) {
	case 0:
	case 1:
		otherName = partners[0].Name
	default:
		otherName = "de andra"
	}
	type entry struct {
		movieCard
		SeenAt string  `json:"seen_at"`
		Mine   float64 `json:"mine"`
		Theirs float64 `json:"theirs"`
		Both   bool    `json:"both"`
	}
	out := []entry{}
	for _, e := range list {
		c := s.cardOf(ctx, e.TMDBID)
		if c == nil {
			continue
		}
		out = append(out, entry{movieCard: *c, SeenAt: e.SeenAt, Mine: e.Mine, Theirs: e.Theirs, Both: e.Both})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "other_name": otherName})
}

func (s *Server) handleSeenAdd(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var b idBody
	if err := decode(r, &b); err != nil || b.TMDBID <= 0 {
		apiError(w, http.StatusBadRequest, "Ogiltig film.")
		return
	}
	if err := s.Game.MarkSeen(r.Context(), u.ID, b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	s.handleSeen(w, r)
}

func (s *Server) handleRate(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var b struct {
		Score float64 `json:"score"`
	}
	if err := decode(r, &b); err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltigt betyg.")
		return
	}
	if err := s.Game.Rate(r.Context(), u.ID, pathID(r, "id"), b.Score); err != nil {
		handleErr(w, err)
		return
	}
	s.handleSeen(w, r)
}
