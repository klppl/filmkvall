package auth

import (
	"context"
	"database/sql"
	"errors"
)

// Personal login links (AUTH_MODE=link). The token is the credential; only
// its SHA-256 is stored, and lookups go by that hash through a unique index,
// so no stored secret is ever compared byte by byte.

// NewLoginLink gives userID a new login token inside q, replacing (and so
// invalidating) any old one, and returns the plain token to show once.
func (s *Store) NewLoginLink(ctx context.Context, q queryer, userID int64) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	res, err := q.ExecContext(ctx, `UPDATE users SET login_link_hash = ?, login_link_at = ?, updated_at = ? WHERE id = ?`,
		hashToken(tok), s.now(), s.now(), userID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return tok, nil
}

// ResetLoginLink makes a new link and ends the user's sessions, except the
// one with keepToken (the caller's own cookie; "" ends them all).
func (s *Store) ResetLoginLink(ctx context.Context, userID int64, keepToken string) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	tok, err := s.NewLoginLink(ctx, tx, userID)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keepToken)); err != nil {
		return "", err
	}
	return tok, tx.Commit()
}

// UserByLoginLink resolves a login token. Unknown, replaced and malformed
// tokens all give ErrNotFound.
func (s *Store) UserByLoginLink(ctx context.Context, tok string) (User, error) {
	if len(tok) != 43 {
		return User{}, ErrNotFound
	}
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.login_link_hash = ?`, hashToken(tok)))
}

// LoginLinkAt is when the user's current link was made ("" = none).
func (s *Store) LoginLinkAt(ctx context.Context, userID int64) (string, error) {
	var at sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT login_link_at FROM users WHERE id = ?`, userID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return at.String, err
}
