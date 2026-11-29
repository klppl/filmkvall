package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"filmkvall/internal/game"
	"filmkvall/internal/movies"
)

// handleErr maps rule violations to their status and Swedish message.
func handleErr(w http.ResponseWriter, err error) {
	var ge *game.Error
	switch {
	case errors.As(err, &ge):
		apiError(w, ge.Status, ge.Msg)
	case errors.Is(err, movies.ErrNotFound):
		apiError(w, http.StatusNotFound, "Filmen hittades inte.")
	default:
		log.Printf("api error: %v", err)
		apiError(w, http.StatusInternalServerError, "Något gick fel.")
	}
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	return json.NewDecoder(r.Body).Decode(v)
}

type idBody struct {
	TMDBID int64 `json:"tmdb_id"`
}

func (s *Server) cards(ctx context.Context, ids []int64) ([]movieCard, error) {
	m, err := movies.GetMany(ctx, s.DB, ids)
	if err != nil {
		return nil, err
	}
	out := make([]movieCard, 0, len(ids))
	for _, id := range ids {
		if mv, ok := m[id]; ok {
			out = append(out, card(mv))
		} else {
			out = append(out, movieCard{TMDBID: id, Title: "Okänd film"})
		}
	}
	return out, nil
}

func (s *Server) cardOf(ctx context.Context, id int64) *movieCard {
	if id == 0 {
		return nil
	}
	c, err := s.cards(ctx, []int64{id})
	if err != nil || len(c) == 0 {
		return nil
	}
	return &c[0]
}

// handleState returns the board's phase and only the caller's own status.
// Whether the other person has locked is deliberately not exposed.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	st, err := s.Game.State(r.Context(), bd.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	locked, err := s.Game.Locked(r.Context(), bd.ID, u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"board": map[string]any{"id": bd.ID, "name": bd.Name},
		"phase": st.Phase, "round": st.Round, "slots": st.Slots, "size": st.Size, "main_size": st.Main(),
		"me": map[string]any{"name": u.Name, "slot": u.Slot, "locked": locked},
	})
}

type quotaJSON struct {
	Genre int    `json:"genre"`
	Name  string `json:"name"`
	Min   int    `json:"min"`
	Have  int    `json:"have"`
}

// ensureFilm caches a film before it enters a board's lists or pool. On a
// board with a genre lock or quotas it also makes sure genre data is there
// (fetching TMDB details if needed), so the game layer never has to guess.
func (s *Server) ensureFilm(ctx context.Context, id int64) error {
	bd := boardFrom(ctx)
	if len(bd.Genres) > 0 || len(bd.Quotas) > 0 {
		_, err := s.Movies.EnsureGenres(ctx, id)
		return err
	}
	_, err := s.Movies.Ensure(ctx, id)
	return err
}

type listItem struct {
	movieCard
	Position int  `json:"position"`
	Main     bool `json:"main"`
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	ids, err := s.Game.List(r.Context(), bd.ID, u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	cs, err := s.cards(r.Context(), ids)
	if err != nil {
		handleErr(w, err)
		return
	}
	items := make([]listItem, len(cs))
	for i, c := range cs {
		items[i] = listItem{movieCard: c, Position: i, Main: i < bd.Main()}
	}
	locked, _ := s.Game.Locked(r.Context(), bd.ID, u.ID)
	// Quota meters describe only the caller's own main list.
	qs, err := s.Game.QuotaProgress(r.Context(), bd.ID, u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	quotas := make([]quotaJSON, 0, len(qs))
	for _, q := range qs {
		quotas = append(quotas, quotaJSON{Genre: q.Genre, Name: q.Name, Min: q.Min, Have: q.Have})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "locked": locked, "main_size": bd.Main(), "quotas": quotas})
}

func (s *Server) handleListAdd(w http.ResponseWriter, r *http.Request) {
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
	if err := s.Game.Add(r.Context(), boardFrom(r.Context()).ID, u.ID, b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	s.handleList(w, r)
}

func pathID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func (s *Server) handleListRemove(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	if err := s.Game.Remove(r.Context(), boardFrom(r.Context()).ID, u.ID, pathID(r, "id")); err != nil {
		handleErr(w, err)
		return
	}
	s.handleList(w, r)
}

func (s *Server) handleListOrder(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var b struct {
		Order []int64 `json:"order"`
	}
	if err := decode(r, &b); err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltig ordning.")
		return
	}
	if err := s.Game.Reorder(r.Context(), boardFrom(r.Context()).ID, u.ID, b.Order); err != nil {
		handleErr(w, err)
		return
	}
	s.handleList(w, r)
}

func (s *Server) handleListLock(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	if err := s.Game.Lock(r.Context(), boardFrom(r.Context()).ID, u.ID); err != nil {
		handleErr(w, err)
		return
	}
	s.handleState(w, r)
}

type drawJSON struct {
	Round   int        `json:"round"`
	Slot    int        `json:"slot"`
	Mine    *movieCard `json:"mine"`
	Theirs  *movieCard `json:"theirs"`
	Winner  *movieCard `json:"winner"`
	WonBy   string     `json:"won_by"` // me | them | both | none
	Outcome string     `json:"outcome"`
}

func (s *Server) handleRecon(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	ctx := r.Context()
	v, err := s.Game.Recon(ctx, boardFrom(ctx).ID, u.ID)
	if err != nil {
		handleErr(w, err)
		return
	}
	shared, _ := s.cards(ctx, v.Shared)
	cands, _ := s.cards(ctx, v.Candidates)
	mine := map[string]*movieCard{}
	for sl, id := range v.Mine {
		mine[strconv.Itoa(sl)] = s.cardOf(ctx, id)
	}
	draws := []drawJSON{}
	for _, d := range v.Draws {
		my, their := d.TMDB1, d.TMDB2
		if v.MySlotIndex == 2 {
			my, their = their, my
		}
		dj := drawJSON{Round: d.Round, Slot: d.Slot, Mine: s.cardOf(ctx, my), Theirs: s.cardOf(ctx, their),
			Winner: s.cardOf(ctx, d.Winner), Outcome: d.Outcome, WonBy: "none"}
		switch {
		case d.Winner == 0:
		case d.Outcome == "same":
			dj.WonBy = "both"
		case d.Winner == my:
			dj.WonBy = "me"
		default:
			dj.WonBy = "them"
		}
		draws = append(draws, dj)
	}
	open := v.OpenSlots
	if open == nil {
		open = []int{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"other_name": s.otherName(ctx, u.Slot),
		"phase":      v.State.Phase, "round": v.State.Round, "slots": v.State.Slots, "size": v.State.Size,
		"shared": shared, "open_slots": open, "mine": mine, "submitted": v.Submitted,
		"draws": draws, "candidates": cands,
	})
}

func (s *Server) handlePropose(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	slot, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltig plats.")
		return
	}
	var b idBody
	if err := decode(r, &b); err != nil || b.TMDBID <= 0 {
		apiError(w, http.StatusBadRequest, "Ogiltig film.")
		return
	}
	if err := s.ensureFilm(r.Context(), b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	if err := s.Game.Propose(r.Context(), boardFrom(r.Context()).ID, u.ID, slot, b.TMDBID); err != nil {
		handleErr(w, err)
		return
	}
	s.handleRecon(w, r)
}

func (s *Server) handleUnpropose(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	slot, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltig plats.")
		return
	}
	if err := s.Game.Unpropose(r.Context(), boardFrom(r.Context()).ID, u.ID, slot); err != nil {
		handleErr(w, err)
		return
	}
	s.handleRecon(w, r)
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	if err := s.Game.Submit(r.Context(), boardFrom(r.Context()).ID, u.ID); err != nil {
		handleErr(w, err)
		return
	}
	s.handleRecon(w, r)
}

// otherName returns the other person's display name (names are not private).
func (s *Server) otherName(ctx context.Context, mySlot int) string {
	users, err := s.Auth.Users(ctx)
	if err != nil {
		return ""
	}
	for _, u := range users {
		if u.Slot != mySlot {
			return u.Name
		}
	}
	return ""
}
