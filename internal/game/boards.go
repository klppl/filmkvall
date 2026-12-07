package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"filmkvall/internal/movies"
)

// MaxBoardName is the longest board name in runes.
const MaxBoardName = 60

var (
	ErrBoardName  = &Error{400, "Ge brädet ett namn (högst 60 tecken).", nil}
	ErrBoardSize  = &Error{400, fmt.Sprintf("Antalet filmer ska vara ett jämnt tal från %d till %d.", MinSize, MaxSize), nil}
	ErrBadGenre   = &Error{400, "Okänd genre.", nil}
	ErrBadQuota   = &Error{400, "Ett genrekrav ska vara minst 1 och bara anges en gång per genre.", nil}
	ErrQuotaSum   = &Error{400, "Genrekraven får tillsammans vara högst lika många som huvudlistan.", nil}
	ErrQuotaGenre = &Error{400, "Genrekrav kan bara gälla genrer som brädet är låst till.", nil}
	ErrNotCreator = &Error{403, "Bara den som skapade brädet kan radera det.", nil}
)

// Quota is a minimum number of films of a genre in each person's main list.
type Quota struct {
	Genre int
	Min   int
}

// Rules are chosen when a board is created and never change.
type Rules struct {
	Size   int     // even, MinSize..MaxSize; 0 means DefaultSize
	Genres []int   // genre lock: allowed TMDB genres; empty = any film
	Quotas []Quota // per-genre minimums for each person's main list
}

// Board is one scratch board with its own lists, reconciliation and tiles.
// Position and Partner are from the point of view of the member it was
// loaded for (BoardFor, Boards); they are zero for the admin.
type Board struct {
	ID        int64
	Name      string
	CreatedBy int64
	CreatedAt string
	State
	Genres   []int
	Quotas   []Quota
	Members  int     // 1 until the invite is accepted, then 2
	Position int     // the caller's position: 1 = creator, 2 = partner
	Partner  *Member // the other member, once joined
}

// Member is a board partner as shown to the other member.
type Member struct {
	UserID   int64
	Username string
	Name     string
	Position int
}

// Waiting reports whether the board still needs its second member.
func (b Board) Waiting() bool { return b.Members < 2 }

// IsCreator reports whether the caller created the board (position 1).
func (b Board) IsCreator() bool { return b.Position == 1 }

// PartnerName is the other member's display name, or "".
func (b Board) PartnerName() string {
	if b.Partner == nil {
		return ""
	}
	return b.Partner.Name
}

// RulesText describes the board's rules in one short Swedish line, e.g.
// "20 filmer · Skräck, Thriller · minst 5 Skräck".
func (b Board) RulesText() string {
	parts := []string{fmt.Sprintf("%d filmer", b.Size)}
	if len(b.Genres) > 0 {
		names := make([]string, 0, len(b.Genres))
		for _, g := range b.Genres {
			names = append(names, movies.GenreName(g))
		}
		parts = append(parts, strings.Join(names, ", "))
	}
	if len(b.Quotas) > 0 {
		qs := make([]string, 0, len(b.Quotas))
		for _, q := range b.Quotas {
			qs = append(qs, fmt.Sprintf("minst %d %s", q.Min, movies.GenreName(q.Genre)))
		}
		parts = append(parts, strings.Join(qs, ", "))
	}
	return strings.Join(parts, " · ")
}

// BoardSummary is a board as listed on /brader for one member. Locked is the
// caller's own lock state; the other members' lock state is never included.
type BoardSummary struct {
	Board
	Locked   bool
	Revealed int // revealed tiles (board phase)
	Total    int // tiles on the board (board phase)
}

// Done reports whether every tile has been scratched.
func (b BoardSummary) Done() bool {
	return b.Phase == PhaseBoard && b.Total > 0 && b.Revealed >= b.Total
}

// Status is the Swedish status line for the board card.
func (b BoardSummary) Status() string {
	switch {
	case b.Phase == PhaseCollect && b.Waiting():
		return "Väntar på filmkompis"
	case b.Phase == PhaseCollect:
		return "Samlar"
	case b.Phase == PhaseReconcile:
		return "Lottning"
	case b.Done():
		return "Klart"
	default:
		return fmt.Sprintf("Pågår · %d av %d skrapade", b.Revealed, b.Total)
	}
}

// normalize validates rules and returns them with the default size filled in,
// genres in catalogue order and quotas in the given order.
func (r Rules) normalize() (Rules, error) {
	if r.Size == 0 {
		r.Size = DefaultSize
	}
	if r.Size < MinSize || r.Size > MaxSize || r.Size%2 != 0 {
		return r, ErrBoardSize
	}
	pick := map[int]bool{}
	for _, g := range r.Genres {
		if movies.GenreName(g) == "" {
			return r, ErrBadGenre
		}
		pick[g] = true
	}
	r.Genres = nil
	for _, g := range movies.Genres {
		if pick[g.ID] {
			r.Genres = append(r.Genres, g.ID)
		}
	}
	sum := 0
	seen := map[int]bool{}
	for _, q := range r.Quotas {
		if movies.GenreName(q.Genre) == "" {
			return r, ErrBadGenre
		}
		if q.Min < 1 || seen[q.Genre] {
			return r, ErrBadQuota
		}
		if len(pick) > 0 && !pick[q.Genre] {
			return r, errorf(ErrQuotaGenre, "Genrekravet på %s gäller en genre som brädet inte är låst till.", movies.GenreName(q.Genre))
		}
		seen[q.Genre] = true
		sum += q.Min
	}
	if sum > r.Size/2 {
		return r, errorf(ErrQuotaSum, "Genrekraven är %d filmer tillsammans, men huvudlistan har bara %d platser.", sum, r.Size/2)
	}
	return r, nil
}

func isMember(ctx context.Context, q queryer, board, uid int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM board_members WHERE board_id = ? AND user_id = ?`, board, uid)
}

// requireMember returns ErrNotFound unless uid is a member of board, so an
// unknown board and someone else's board look the same.
func requireMember(ctx context.Context, q queryer, board, uid int64) error {
	ok, err := isMember(ctx, q, board, uid)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// loadRules fills in a board's genre lock and quotas.
func loadRules(ctx context.Context, q queryer, b *Board) error {
	var err error
	if b.Genres, err = boardGenres(ctx, q, b.ID); err != nil {
		return err
	}
	b.Quotas, err = boardQuotas(ctx, q, b.ID)
	return err
}

func boardGenres(ctx context.Context, q queryer, board int64) ([]int, error) {
	ids, err := int64s(ctx, q, `SELECT genre_id FROM board_genres WHERE board_id = ? ORDER BY rowid`, board)
	var out []int
	for _, id := range ids {
		out = append(out, int(id))
	}
	return out, err
}

func boardQuotas(ctx context.Context, q queryer, board int64) ([]Quota, error) {
	rows, err := q.QueryContext(ctx, `SELECT genre_id, minimum FROM board_quotas WHERE board_id = ? ORDER BY rowid`, board)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Quota
	for rows.Next() {
		var qt Quota
		if err := rows.Scan(&qt.Genre, &qt.Min); err != nil {
			return nil, err
		}
		out = append(out, qt)
	}
	return out, rows.Err()
}

// filmGenres reads a cached film's TMDB genre ids.
func filmGenres(ctx context.Context, q queryer, tmdbID int64) ([]int, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT genre_ids FROM movies WHERE tmdb_id = ?`, tmdbID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var ids []int
	_ = json.Unmarshal([]byte(raw), &ids)
	return ids, nil
}

// Allowed reports whether a film with these genres fits a genre lock: no lock,
// or at least one shared genre. A film without genre data never fits a lock.
func Allowed(lock, genres []int) bool {
	if len(lock) == 0 {
		return true
	}
	for _, g := range genres {
		for _, l := range lock {
			if g == l {
				return true
			}
		}
	}
	return false
}

// checkGenre enforces the board's genre lock for a film entering its lists or
// pool. Callers fetch genre data first (movies.Service.EnsureGenres); a film
// still without genres is refused.
func checkGenre(ctx context.Context, q queryer, board, tmdbID int64) error {
	lock, err := boardGenres(ctx, q, board)
	if err != nil || len(lock) == 0 {
		return err
	}
	gs, err := filmGenres(ctx, q, tmdbID)
	if err != nil {
		return err
	}
	if !Allowed(lock, gs) {
		return ErrGenre
	}
	return nil
}

const boardCols = `b.id, b.name, COALESCE(b.created_by, 0), b.created_at, b.phase, b.slots, b.round, b.size`

func scanBoard(sc interface{ Scan(...any) error }, b *Board, extra ...any) error {
	return sc.Scan(append([]any{&b.ID, &b.Name, &b.CreatedBy, &b.CreatedAt, &b.Phase, &b.Slots, &b.Round, &b.Size}, extra...)...)
}

// BoardFor returns the board with its rules if uid is a member, else ErrNotFound.
func (s *Service) BoardFor(ctx context.Context, board, uid int64) (Board, error) {
	var b Board
	err := scanBoard(s.DB.QueryRowContext(ctx, `SELECT `+boardCols+` FROM boards b
		JOIN board_members m ON m.board_id = b.id AND m.user_id = ? WHERE b.id = ?`, uid, board), &b)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	if err != nil {
		return b, err
	}
	if err := loadMembers(ctx, s.DB, &b, uid); err != nil {
		return b, err
	}
	return b, loadRules(ctx, s.DB, &b)
}

// loadMembers fills in the member count, uid's position and the partner.
func loadMembers(ctx context.Context, q queryer, b *Board, uid int64) error {
	ms, err := members(ctx, q, b.ID)
	if err != nil {
		return err
	}
	b.Members = len(ms)
	for i := range ms {
		if ms[i].UserID == uid {
			b.Position = ms[i].Position
		} else {
			b.Partner = &ms[i]
		}
	}
	return nil
}

func members(ctx context.Context, q queryer, board int64) ([]Member, error) {
	rows, err := q.QueryContext(ctx, `SELECT u.id, u.username, u.name, m.position FROM board_members m
		JOIN users u ON u.id = m.user_id WHERE m.board_id = ? ORDER BY m.position`, board)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.Name, &m.Position); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Boards lists the boards uid is a member of, newest first.
func (s *Service) Boards(ctx context.Context, uid int64) ([]BoardSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+boardCols+`, m.locked_at IS NOT NULL,
			(SELECT COUNT(*) FROM board_tiles t WHERE t.board_id = b.id AND t.revealed_at IS NOT NULL),
			(SELECT COUNT(*) FROM board_tiles t WHERE t.board_id = b.id)
		FROM boards b JOIN board_members m ON m.board_id = b.id AND m.user_id = ?
		ORDER BY b.created_at DESC, b.id DESC`, uid)
	if err != nil {
		return nil, err
	}
	var out []BoardSummary
	for rows.Next() {
		var bs BoardSummary
		if err := scanBoard(rows, &bs.Board, &bs.Locked, &bs.Revealed, &bs.Total); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, bs)
	}
	rows.Close() // single connection: close before the next queries
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := loadRules(ctx, s.DB, &out[i].Board); err != nil {
			return nil, err
		}
		if err := loadMembers(ctx, s.DB, &out[i].Board, uid); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CurrentBoard picks the board old URLs and / lead to: the newest board that
// is not finished, else the newest one. ok is false when uid has no boards.
func (s *Service) CurrentBoard(ctx context.Context, uid int64) (Board, bool, error) {
	list, err := s.Boards(ctx, uid)
	if err != nil || len(list) == 0 {
		return Board{}, false, err
	}
	for _, b := range list {
		if !b.Done() {
			return b.Board, true, nil
		}
	}
	return list[0].Board, true, nil
}

// CreateBoard starts a new board in the collect phase with rules that are
// fixed from then on. The creator is its only member (position 1) until
// someone accepts the board's invite, which is created here too.
func (s *Service) CreateBoard(ctx context.Context, uid int64, name string, rules Rules) (int64, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxBoardName {
		return 0, ErrBoardName
	}
	rules, err := rules.normalize()
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO boards(name, created_by, created_at, size) VALUES (?, ?, ?, ?)`,
			name, uid, s.now(), rules.Size)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO board_members(board_id, user_id, position, joined_at) VALUES (?, ?, 1, ?)`, id, uid, s.now()); err != nil {
			return err
		}
		if _, err := newInvite(ctx, tx, id, uid, s.now()); err != nil {
			return err
		}
		for _, g := range rules.Genres {
			if _, err := tx.ExecContext(ctx, `INSERT INTO board_genres(board_id, genre_id) VALUES (?, ?)`, id, g); err != nil {
				return err
			}
		}
		for _, q := range rules.Quotas {
			if _, err := tx.ExecContext(ctx, `INSERT INTO board_quotas(board_id, genre_id, minimum) VALUES (?, ?, ?)`, id, q.Genre, q.Min); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// DeleteBoard removes a board and, through ON DELETE CASCADE, everything on
// it: members, invite, lists, pot, reconciliation, draws, tiles, reserves and
// history. Only the creator may do it. Anyone who is not a member gets
// ErrNotFound, like an unknown board; the partner gets ErrNotCreator.
func (s *Service) DeleteBoard(ctx context.Context, uid, board int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		var creator sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT created_by FROM boards WHERE id = ?`, board).Scan(&creator); err != nil {
			return err
		}
		if !creator.Valid || creator.Int64 != uid {
			return ErrNotCreator
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM boards WHERE id = ?`, board)
		return err
	})
}

// QuotaStatus is one quota measured against the caller's own main list.
type QuotaStatus struct {
	Quota
	Name string
	Have int
}

// QuotaProgress measures the board's quotas against uid's own main list (the
// top size/2). It never looks at anyone else's list.
func (s *Service) QuotaProgress(ctx context.Context, board, uid int64) ([]QuotaStatus, error) {
	if err := requireMember(ctx, s.DB, board, uid); err != nil {
		return nil, err
	}
	return quotaProgress(ctx, s.DB, board, uid)
}

func quotaProgress(ctx context.Context, q queryer, board, uid int64) ([]QuotaStatus, error) {
	quotas, err := boardQuotas(ctx, q, board)
	if err != nil || len(quotas) == 0 {
		return nil, err
	}
	st, err := getState(ctx, q, board)
	if err != nil {
		return nil, err
	}
	main, err := mainList(ctx, q, board, uid, st.Main())
	if err != nil {
		return nil, err
	}
	have := map[int]int{}
	for _, id := range main {
		gs, err := filmGenres(ctx, q, id)
		if err != nil {
			return nil, err
		}
		for _, g := range gs {
			have[g]++ // a film counts toward every quota genre it has
		}
	}
	out := make([]QuotaStatus, 0, len(quotas))
	for _, qt := range quotas {
		out = append(out, QuotaStatus{Quota: qt, Name: movies.GenreName(qt.Genre), Have: have[qt.Genre]})
	}
	return out, nil
}

// quotaError describes what the caller's own main list is missing, or nil.
func quotaError(qs []QuotaStatus) error {
	var miss []string
	for _, q := range qs {
		if q.Have < q.Min {
			miss = append(miss, fmt.Sprintf("minst %d %s (du har %d)", q.Min, q.Name, q.Have))
		}
	}
	if len(miss) == 0 {
		return nil
	}
	return errorf(ErrQuota, "Din huvudlista behöver %s.", joinSv(miss))
}

// joinSv joins "a", "b", "c" as "a, b och c".
func joinSv(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " och " + xs[len(xs)-1]
}
