package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
)

const MagicLinkTTL = 15 * time.Minute

var (
	ErrInvalidEmail = errors.New("auth: invalid email")
	ErrEmailTaken   = errors.New("auth: email already used")
	ErrBadMagicLink = errors.New("auth: invalid or expired magic link")
)

func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, "@") ||
		len(email) > 254 || strings.ContainsFunc(email, unicode.IsSpace) {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func (s *Store) Email(ctx context.Context, userID int64) (string, error) {
	return s.email(ctx, s.DB, userID)
}

func (s *Store) email(ctx context.Context, q queryer, userID int64) (string, error) {
	var email string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(email, '') FROM users WHERE id = ?`, userID).Scan(&email)
	return email, err
}

func (s *Store) SetEmail(ctx context.Context, tx *sql.Tx, userID int64, raw string) error {
	email, err := NormalizeEmail(raw)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE users SET email = ?, updated_at = ? WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM users WHERE email = ? AND id <> ?)`, email, s.now(), userID, email, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrEmailTaken
	}
	return nil
}

// IssueMagicLink issues a login link only if the address still belongs to
// the intended account. A zero userID looks up the account by email alone.
func (s *Store) IssueMagicLink(ctx context.Context, userID int64, email, next string) (string, error) {
	return s.issueMagicLink(ctx, s.DB, `SELECT id, ?, NULL FROM users WHERE email = ? AND (? = 0 OR id = ?)`,
		next, email, userID, userID)
}

// IssueEmailChange checks the initiating session again after mail delivery
// to the current address. The link only authorizes the requested change.
func (s *Store) IssueEmailChange(ctx context.Context, userID int64, session, oldEmail, newEmail string) (string, error) {
	return s.issueMagicLink(ctx, s.DB, `SELECT id, '/installningar', ? FROM users
		WHERE id = ? AND email = ?
		AND EXISTS (SELECT 1 FROM sessions WHERE user_id = users.id AND token_hash = ? AND expires_at > ?)
		AND NOT EXISTS (SELECT 1 FROM users WHERE email = ?)`,
		newEmail, userID, oldEmail, hashToken(session), s.now(), newEmail)
}

func (s *Store) issueMagicLink(ctx context.Context, q queryer, selectUser string, args ...any) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	now := s.Now().UTC()
	if _, err := q.ExecContext(ctx, `DELETE FROM magic_links WHERE expires_at <= ?`, now.Format(timeFmt)); err != nil {
		return "", err
	}
	params := append([]any{hashToken(token), now.Add(MagicLinkTTL).Format(timeFmt)}, args...)
	res, err := q.ExecContext(ctx, `INSERT INTO magic_links (token_hash, expires_at, user_id, next_path, new_email)
		SELECT ?, ?, candidate.* FROM (`+selectUser+`) AS candidate`, params...)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", err
	} else if n == 0 {
		return "", ErrNotFound
	}
	return token, nil
}

func (s *Store) ForgetMagicLink(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM magic_links WHERE token_hash = ?`, hashToken(token))
	return err
}

func (s *Store) InspectMagicLink(ctx context.Context, token string) (emailChange bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT new_email IS NOT NULL FROM magic_links WHERE token_hash = ? AND expires_at > ?`,
		hashToken(token), s.now()).Scan(&emailChange)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrBadMagicLink
	}
	return emailChange, err
}

// UseMagicLink updates the credential (for an email change), invalidates
// outstanding links, and starts a session in one transaction.
func (s *Store) UseMagicLink(ctx context.Context, token string) (cookie string, exp time.Time, next string, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, "", err
	}
	defer tx.Rollback()
	var userID int64
	var email sql.NullString
	err = tx.QueryRowContext(ctx, `DELETE FROM magic_links WHERE token_hash = ? AND expires_at > ?
		RETURNING user_id, next_path, new_email`, hashToken(token), s.now()).Scan(&userID, &next, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, "", ErrBadMagicLink
	}
	if err != nil {
		return "", time.Time{}, "", err
	}
	if email.Valid {
		if err := s.SetEmail(ctx, tx, userID, email.String); err != nil {
			return "", time.Time{}, "", err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
			return "", time.Time{}, "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM magic_links WHERE user_id = ?`, userID); err != nil {
		return "", time.Time{}, "", err
	}
	cookie, exp, err = s.createSession(ctx, tx, userID, SessionTTL)
	if err != nil {
		return "", time.Time{}, "", err
	}
	return cookie, exp, next, tx.Commit()
}

// ResetMagicLinks replaces the email when requested, revokes credentials
// and issues a fresh link for the admin to pass on.
func (s *Store) ResetMagicLinks(ctx context.Context, userID int64, newEmail string) (email, token string, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	if newEmail != "" {
		if err := s.SetEmail(ctx, tx, userID, newEmail); err != nil {
			return "", "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return "", "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM magic_links WHERE user_id = ?`, userID); err != nil {
		return "", "", err
	}
	email, err = s.email(ctx, tx, userID)
	if err != nil {
		return "", "", err
	}
	if email != "" {
		token, err = s.issueMagicLink(ctx, tx, `SELECT id, '/', NULL FROM users WHERE id = ?`, userID)
		if err != nil {
			return "", "", err
		}
	}
	return email, token, tx.Commit()
}
