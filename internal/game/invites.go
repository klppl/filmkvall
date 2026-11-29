package game

import (
	"context"
	"database/sql"
	"errors"

	"filmkvall/internal/auth"
)

// Board invites. A board has at most one active invite at a time; whoever
// opens its link can join as the second member, which uses it up. Lookups go
// through the token's SHA-256, never the plain token. The plain token is
// stored only so the creator can see the link again, and it is cleared when
// the invite is used or revoked.

var (
	// ErrInviteInvalid covers unknown, used, revoked and full-board invites
	// alike, so the answer says nothing about which.
	ErrInviteInvalid = &Error{404, "Inbjudan gäller inte längre.", nil}
	ErrOwnInvite     = &Error{409, "Det här är din egen inbjudan. Skicka länken till den du vill spela med.", nil}
	ErrBoardFull     = &Error{409, "Brädet har redan två spelare.", nil}
)

// validInvite is the condition for an invite that can still be accepted.
const validInvite = `i.used_at IS NULL AND i.revoked_at IS NULL
	AND (SELECT COUNT(*) FROM board_members m WHERE m.board_id = i.board_id) < 2`

// newInvite revokes the board's active invite (if any) and creates a new one.
func newInvite(ctx context.Context, q queryer, board, uid int64, now string) (string, error) {
	tok, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	if err := revokeInvites(ctx, q, board, now); err != nil {
		return "", err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO board_invites(board_id, token_hash, token, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		board, auth.HashToken(tok), tok, uid, now)
	return tok, err
}

func revokeInvites(ctx context.Context, q queryer, board int64, now string) error {
	_, err := q.ExecContext(ctx, `UPDATE board_invites SET revoked_at = ?, token = NULL
		WHERE board_id = ? AND used_at IS NULL AND revoked_at IS NULL`, now, board)
	return err
}

// requireCreatorWaiting: invite management is for the creator of a board that
// still waits for its partner. Anyone else gets ErrNotFound.
func requireCreatorWaiting(ctx context.Context, q queryer, board, uid int64) error {
	pos, err := memberPosition(ctx, q, board, uid)
	if err != nil {
		return err
	}
	if pos != 1 {
		return ErrNotFound
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM board_members WHERE board_id = ?`, board).Scan(&n); err != nil {
		return err
	}
	if n >= 2 {
		return ErrBoardFull
	}
	return nil
}

// Invite returns the active invite token of a board for its creator. ok is
// false when there is none (revoked) or the partner has already joined.
func (s *Service) Invite(ctx context.Context, board, uid int64) (string, bool, error) {
	if err := requireCreatorWaiting(ctx, s.DB, board, uid); err != nil {
		if errors.Is(err, ErrBoardFull) {
			return "", false, nil
		}
		return "", false, err
	}
	var tok string
	err := s.DB.QueryRowContext(ctx, `SELECT i.token FROM board_invites i
		WHERE i.board_id = ? AND i.token IS NOT NULL AND `+validInvite+` ORDER BY i.id DESC LIMIT 1`, board).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return tok, err == nil, err
}

// RenewInvite replaces the board's invite with a new link; the old one stops
// working.
func (s *Service) RenewInvite(ctx context.Context, board, uid int64) (string, error) {
	var tok string
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireCreatorWaiting(ctx, tx, board, uid); err != nil {
			return err
		}
		var err error
		tok, err = newInvite(ctx, tx, board, uid, s.now())
		return err
	})
	return tok, err
}

// RevokeInvite stops the board's invite from working.
func (s *Service) RevokeInvite(ctx context.Context, board, uid int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireCreatorWaiting(ctx, tx, board, uid); err != nil {
			return err
		}
		return revokeInvites(ctx, tx, board, s.now())
	})
}

// InviteInfo is everything the invite page may show: the board's name and
// rules and the inviter's display name. Nothing else about the board, its
// lists or the inviter is included.
type InviteInfo struct {
	BoardName string
	Rules     string
	Inviter   string
	inviterID int64
}

// IsInviter reports whether uid created the invite (to refuse accepting it).
func (i InviteInfo) IsInviter(uid int64) bool { return i.inviterID == uid }

// wellFormed rejects anything that cannot be a token before touching the DB.
func wellFormed(tok string) bool {
	if len(tok) != 43 {
		return false
	}
	for _, r := range tok {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// LookupInvite returns what the invite page shows, or ErrInviteInvalid.
func (s *Service) LookupInvite(ctx context.Context, tok string) (InviteInfo, error) {
	var info InviteInfo
	if !wellFormed(tok) {
		return info, ErrInviteInvalid
	}
	var b Board
	err := s.DB.QueryRowContext(ctx, `SELECT i.board_id, b.name, b.size, COALESCE(i.created_by, 0), COALESCE(u.name, '')
		FROM board_invites i JOIN boards b ON b.id = i.board_id LEFT JOIN users u ON u.id = i.created_by
		WHERE i.token_hash = ? AND `+validInvite, auth.HashToken(tok)).Scan(&b.ID, &b.Name, &b.Size, &info.inviterID, &info.Inviter)
	if errors.Is(err, sql.ErrNoRows) {
		return info, ErrInviteInvalid
	}
	if err != nil {
		return info, err
	}
	if err := loadRules(ctx, s.DB, &b); err != nil {
		return info, err
	}
	info.BoardName, info.Rules = b.Name, b.RulesText()
	return info, nil
}

// AcceptInvite makes uid the board's second member and uses up the invite.
func (s *Service) AcceptInvite(ctx context.Context, tok string, uid int64) (int64, error) {
	var board int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		board, err = s.AcceptInviteTx(ctx, tx, tok, uid)
		return err
	})
	return board, err
}

// AcceptInviteTx is AcceptInvite inside the caller's transaction (used when
// an account is created from an invite).
func (s *Service) AcceptInviteTx(ctx context.Context, tx *sql.Tx, tok string, uid int64) (int64, error) {
	if !wellFormed(tok) {
		return 0, ErrInviteInvalid
	}
	var id, board, creator int64
	err := tx.QueryRowContext(ctx, `SELECT i.id, i.board_id, COALESCE(i.created_by, 0) FROM board_invites i
		WHERE i.token_hash = ? AND `+validInvite, auth.HashToken(tok)).Scan(&id, &board, &creator)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInviteInvalid
	}
	if err != nil {
		return 0, err
	}
	if member, err := isMember(ctx, tx, board, uid); err != nil || member || creator == uid {
		if err != nil {
			return 0, err
		}
		return 0, ErrOwnInvite
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO board_members(board_id, user_id, position, joined_at) VALUES (?, ?, 2, ?)`,
		board, uid, s.now()); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE board_invites SET used_at = ?, used_by = ?, token = NULL WHERE id = ?`, s.now(), uid, id); err != nil {
		return 0, err
	}
	return board, revokeInvites(ctx, tx, board, s.now())
}
