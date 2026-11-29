package auth

import (
	"context"
	"time"
)

const adminSessionTTL = 24 * time.Hour

// CreateAdminSession starts a session with no player identity.
func (s *Store) CreateAdminSession(ctx context.Context) (string, time.Time, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.Now().UTC()
	exp := now.Add(adminSessionTTL)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO admin_sessions(token_hash, expires_at) VALUES (?, ?)`,
		hashToken(tok), exp.Format(timeFmt))
	if err != nil {
		return "", time.Time{}, err
	}
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at <= ?`, now.Format(timeFmt))
	return tok, exp, nil
}

// AdminSessionValid checks only the admin session store.
func (s *Store) AdminSessionValid(ctx context.Context, tok string) (bool, error) {
	var valid bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM admin_sessions WHERE token_hash = ? AND expires_at > ?
	)`, hashToken(tok), s.Now().UTC().Format(timeFmt)).Scan(&valid)
	return valid, err
}

// DeleteAdminSession invalidates an admin cookie token.
func (s *Store) DeleteAdminSession(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM admin_sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}
