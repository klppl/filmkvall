package auth

import (
	"context"
	"errors"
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
	s := NewStore(d)
	if err := s.EnsureUsers(context.Background(), "Alexander", "Malin"); err != nil {
		t.Fatal(err)
	}
	return s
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
	if _, err := VerifyPassword("x", "garbage"); err == nil {
		t.Fatal("malformed hash accepted")
	}
}

func TestEnsureUsersIdempotentAndRenames(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if err := s.EnsureUsers(ctx, "Alex", "Malin"); err != nil {
		t.Fatal(err)
	}
	us, err := s.Users(ctx)
	if err != nil || len(us) != 2 {
		t.Fatalf("users: %v %v", us, err)
	}
	if us[0].Name != "Alex" || us[1].Name != "Malin" || us[0].HasPassword {
		t.Fatalf("unexpected users %+v", us)
	}
}

func TestRenameUserPersistsAcrossEnsureUsers(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	user, err := s.UserBySlot(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := s.RenameUser(ctx, user.ID, "Åsa")
	if err != nil || renamed.ID != user.ID || renamed.Slot != user.Slot || renamed.Name != "Åsa" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}
	other, err := s.UserBySlot(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameUser(ctx, other.ID, "åSA"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("want ErrNameTaken for Unicode case match, got %v", err)
	}
	if err := s.EnsureUsers(ctx, "Alex", "Maja"); err != nil {
		t.Fatal(err)
	}
	users, err := s.Users(ctx)
	if err != nil || len(users) != 2 || users[0].Name != "Åsa" || users[1].Name != "Maja" {
		t.Fatalf("names after EnsureUsers: %+v, %v", users, err)
	}
}

func TestSetupLoginReset(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, _ := s.UserBySlot(ctx, 1)

	if err := s.CheckPassword(ctx, u.ID, "whatever1"); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("want ErrNoPassword, got %v", err)
	}
	if err := s.SetInitialPassword(ctx, u.ID, "kort"); !errors.Is(err, ErrPasswordShort) {
		t.Fatalf("want ErrPasswordShort, got %v", err)
	}
	if err := s.SetInitialPassword(ctx, u.ID, "popcorn-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetInitialPassword(ctx, u.ID, "popcorn-2"); !errors.Is(err, ErrAlreadySet) {
		t.Fatalf("second setup must fail, got %v", err)
	}
	if err := s.CheckPassword(ctx, u.ID, "popcorn-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPassword(ctx, u.ID, "popcorn-2"); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("want ErrBadPassword, got %v", err)
	}

	tok, _, err := s.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if su, err := s.SessionUser(ctx, tok); err != nil || su.ID != u.ID {
		t.Fatalf("session lookup: %+v %v", su, err)
	}

	// Reset needs no old password and logs out existing sessions.
	if err := s.ResetPassword(ctx, u.ID, "ny-popcorn"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old session should be gone, got %v", err)
	}
	if err := s.CheckPassword(ctx, u.ID, "ny-popcorn"); err != nil {
		t.Fatal(err)
	}
	// The other user is untouched.
	other, _ := s.UserBySlot(ctx, 2)
	if other.HasPassword {
		t.Fatal("other user should have no password")
	}
}

func TestSessionExpiryAndStorage(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, _ := s.UserBySlot(ctx, 2)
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
