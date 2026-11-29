package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"filmkvall/internal/db"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return NewStore(d)
}

// mkUser creates an account, with a password when pw is not empty.
func mkUser(t *testing.T, s *Store, username, pw string) User {
	t.Helper()
	ctx := context.Background()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	u, err := s.CreateUser(ctx, tx, username, strings.ToUpper(username[:1])+username[1:])
	if err != nil {
		t.Fatal(err)
	}
	if pw != "" {
		if err := s.SetPassword(ctx, tx, u.ID, pw); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestHashVerify(t *testing.T) {
	h, err := HashPassword("hemligt123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$") {
		t.Fatalf("unexpected hash format %q", h)
	}
	if ok, _ := VerifyPassword("hemligt123", h); !ok {
		t.Fatal("correct password rejected")
	}
	if ok, _ := VerifyPassword("fel", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestNormalizeUsername(t *testing.T) {
	for in, want := range map[string]string{"Alex": "alex", " malin.k ": "malin.k", "a_b-c": "a_b-c", "007": "007"} {
		if got, err := NormalizeUsername(in); err != nil || got != want {
			t.Errorf("%q -> %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ab", "åsa", "a b", ".alex", "-alex", strings.Repeat("a", 33), "alex!"} {
		if _, err := NormalizeUsername(bad); !errors.Is(err, ErrUsername) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCreateUserUniqueUsername(t *testing.T) {
	s := newStore(t)
	mkUser(t, s, "alex", "")
	ctx := context.Background()
	tx, _ := s.DB.BeginTx(ctx, nil)
	defer tx.Rollback()
	if _, err := s.CreateUser(ctx, tx, "alex", "Någon annan"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("duplicate username: %v", err)
	}
}

func TestLoginChangeReset(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := mkUser(t, s, "alex", "popcorn-1")
	nopw := mkUser(t, s, "malin", "")

	if _, err := s.Login(ctx, "ALEX", "popcorn-1"); err != nil {
		t.Fatalf("login is case-insensitive on username: %v", err)
	}
	for _, c := range [][2]string{{"alex", "fel-lösen"}, {"okänd", "popcorn-1"}} {
		if _, err := s.Login(ctx, c[0], c[1]); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("%v: want ErrBadPassword, got %v", c, err)
		}
	}
	if _, err := s.Login(ctx, "malin", "vadsomhelst"); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("no password: %v", err)
	}
	if err := s.SetPassword(ctx, s.DB, u.ID, "kort"); !errors.Is(err, ErrPasswordShort) {
		t.Fatalf("short: %v", err)
	}

	keep, _, _ := s.CreateSession(ctx, u.ID)
	other, _, _ := s.CreateSession(ctx, u.ID)
	if err := s.ChangePassword(ctx, u.ID, "fel", "popcorn-2", keep); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("change with wrong current: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, "popcorn-1", "popcorn-2", keep); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, keep); err != nil {
		t.Fatal("the session that changed the password stays")
	}
	if _, err := s.SessionUser(ctx, other); !errors.Is(err, ErrNotFound) {
		t.Fatal("other sessions end on password change")
	}

	// Admin reset ends every session.
	if err := s.ResetPassword(ctx, u.ID, "ny-popcorn"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, keep); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old session should be gone, got %v", err)
	}
	if _, err := s.Login(ctx, "alex", "ny-popcorn"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UserByID(ctx, nopw.ID); got.HasPassword {
		t.Fatal("the other user is untouched")
	}
}

func TestSignupCodes(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	n := 0
	use := func(code string) error {
		n++
		u := mkUser(t, s, fmt.Sprintf("user%d", n), "")
		tx, _ := s.DB.BeginTx(ctx, nil)
		defer tx.Rollback()
		if err := s.UseSignupCode(ctx, tx, code, u.ID); err != nil {
			return err
		}
		return tx.Commit()
	}
	code, err := s.CreateSignupCode(ctx, "till Malin", time.Time{})
	if err != nil || len(code) != 14 {
		t.Fatalf("code %q %v", code, err)
	}
	var stored string
	s.DB.QueryRow(`SELECT code_hash FROM signup_codes`).Scan(&stored)
	if strings.Contains(stored, strings.ReplaceAll(code, "-", "")) {
		t.Fatal("plain code must not be stored")
	}
	// Case and dashes do not matter; single use.
	if err := use(strings.ToLower(strings.ReplaceAll(code, "-", " "))); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if err := use(code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("second use: %v", err)
	}
	if err := use("AAAA-BBBB-CCCC"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("unknown code: %v", err)
	}

	revoked, _ := s.CreateSignupCode(ctx, "", time.Time{})
	list, _ := s.SignupCodes(ctx)
	if err := s.RevokeSignupCode(ctx, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := use(revoked); !errors.Is(err, ErrBadCode) {
		t.Fatalf("revoked code: %v", err)
	}

	expiring, _ := s.CreateSignupCode(ctx, "", time.Now().Add(time.Hour))
	s.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if err := use(expiring); !errors.Is(err, ErrBadCode) {
		t.Fatalf("expired code: %v", err)
	}
	list, _ = s.SignupCodes(ctx)
	got := map[string]bool{}
	for _, c := range list {
		got[c.Status(s.Now())] = true
	}
	if !got["använd"] || !got["återkallad"] || !got["utgången"] {
		t.Fatalf("statuses: %v", got)
	}
}

func TestSessionExpiryAndStorage(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := mkUser(t, s, "malin", "popcorn-2")
	tok, _, err := s.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	s.DB.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored)
	if stored == tok || stored == "" {
		t.Fatal("raw token must not be stored")
	}
	s.Now = func() time.Time { return time.Now().Add(SessionTTL + time.Hour) }
	if _, err := s.SessionUser(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session accepted: %v", err)
	}
}
