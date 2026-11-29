package server

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"

	"filmkvall/internal/auth"
	"filmkvall/internal/game"
)

// Method is one way to sign in, chosen with AUTH_MODE. Everything that is
// common to all methods (username, display name, sign-up codes, board
// invites, sessions, rate limits, the admin pages) lives in the server; a
// method only deals with its own credential.
//
// To add a method:
//  1. implement Method in internal/server/method_<name>.go and register it
//     from an init func: methods["<name>"] = func(s *Server) Method { ... }
//  2. add web/templates/method-<name>.html defining the four blocks
//     "method-login", "method-signup", "method-settings" and
//     "method-admin-create" (see method-password.html). Only the active
//     method's file is parsed, so the block names are the same for all.
//
// An AUTH_MODE without a registered method stops the server at start-up.
type Method interface {
	// Name is the AUTH_MODE value.
	Name() string

	// Routes adds the method's own endpoints: pub needs no login (e.g. a
	// login-link landing page), user requires a logged-in user (e.g. "Byt
	// lösenord"). Both get the same-origin check for non-GET requests.
	Routes(pub, user func(pattern string, h http.HandlerFunc))

	// HandleLogin answers POST /login. It is rate limited per IP by the
	// server (see Server.loginLimited / loginFailed). On success it calls
	// Server.startSession and redirects to safeNext(r.PostFormValue("next")).
	HandleLogin(w http.ResponseWriter, r *http.Request)

	// ParseSignup reads the method's own fields from the /registrera form
	// (block "method-signup"). A non-empty msg is shown to the user and
	// nothing is created.
	ParseSignup(r *http.Request) (cred Credential, msg string)

	// ParseAdminCreate reads the method's fields from the admin's "Skapa
	// konto" form (block "method-admin-create"); the password method needs
	// none and makes a temporary password.
	ParseAdminCreate(r *http.Request) (cred Credential, msg string)

	// SaveCredential stores cred for an account created in tx (by
	// self-service sign-up or by the admin). Returning an error rolls the
	// whole account back.
	SaveCredential(ctx context.Context, tx *sql.Tx, u auth.User, cred Credential) error

	// SignedUp answers a successful self-service registration after the
	// transaction committed: log in and redirect to next (password), or tell
	// the user to check their mail, or show their secret login link. next is
	// already a safe local path.
	SignedUp(w http.ResponseWriter, r *http.Request, u auth.User, cred Credential, next string)

	// AdminCreated is what the admin sees once after "Skapa konto".
	AdminCreated(ctx context.Context, u auth.User, cred Credential) (AdminNotice, error)

	// AdminReset resets u's credential ("Återställ" in /admin) and returns
	// what the admin sees once. It must end all of u's sessions.
	AdminReset(ctx context.Context, u auth.User) (AdminNotice, error)

	// AdminStatus is a short Swedish status for the admin's user list,
	// e.g. "Lösenord satt".
	AdminStatus(u game.AdminUser) string
}

// Credential is whatever a method collects at sign-up (a password, an
// email address, ...). Only the method that produced it looks inside.
type Credential any

// AdminNotice is shown once at the top of /admin after an admin action.
// Secret (a temporary password, a login link) is shown in a copyable field
// and never stored in plain text.
type AdminNotice struct {
	Title  string
	Text   string
	Secret string
	QR     template.URL // optional data: URL of a QR code for Secret
}

// pageProvider is optionally implemented by a Method that needs whole pages
// of its own (e.g. a login-link landing page). Each name is parsed like the
// built-in pages from web/templates/<name>.html.
type pageProvider interface {
	Pages() []string
}

// methods maps AUTH_MODE values to constructors. Phase-2 methods register
// themselves here from their own file's init func.
var methods = map[string]func(*Server) Method{}

func newMethod(s *Server, mode string) (Method, error) {
	mk, ok := methods[mode]
	if !ok {
		return nil, fmt.Errorf("AUTH_MODE=%s is not implemented yet", mode)
	}
	return mk(s), nil
}
