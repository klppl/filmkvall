package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"rsc.io/qr"

	"filmkvall/internal/game"
)

// publicBase is PUBLIC_URL, or (with a start-up warning) the scheme and host
// of the request.
func (s *Server) publicBase(r *http.Request) string {
	if s.Cfg.PublicURL != "" {
		return s.Cfg.PublicURL
	}
	scheme := "http"
	if s.Cfg.CookieSecure || r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

type baseKey struct{}

// withBase puts the public base URL into the request context, for code that
// builds links without the request (e.g. a Method's AdminReset).
func (s *Server) withBase(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), baseKey{}, s.publicBase(r))))
	})
}

// baseFrom returns the public base URL withBase stored, or PUBLIC_URL.
func (s *Server) baseFrom(ctx context.Context) string {
	if b, ok := ctx.Value(baseKey{}).(string); ok {
		return b
	}
	return s.Cfg.PublicURL
}

// qrDataURL encodes text as a QR code SVG in a data: URL, for showing a
// one-time secret link without an endpoint that could serve it again.
func qrDataURL(text string) (template.URL, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(qrSVG(code)))), nil
}

// inviteView is the creator's invite panel for a board waiting for its
// partner. URL is empty when the invite was revoked.
type inviteView struct {
	BoardID int64
	URL     string
	Back    string // where the panel's buttons return to
}

// inviteView returns the panel data, or nil when the caller is not the
// creator or the partner has joined. The token is only ever put in the
// creator's own pages.
func (s *Server) inviteView(r *http.Request, bd game.Board, back string) (*inviteView, error) {
	if !bd.Waiting() || !bd.IsCreator() {
		return nil, nil
	}
	u, _ := UserFrom(r.Context())
	tok, ok, err := s.Game.Invite(r.Context(), bd.ID, u.ID)
	if err != nil {
		return nil, err
	}
	iv := &inviteView{BoardID: bd.ID, Back: back}
	if ok {
		iv.URL = s.publicBase(r) + "/inbjudan/" + tok
	}
	return iv, nil
}

// handleInviteQR is the QR code of the board's invite link as SVG, for the
// creator only (everyone else: bare 404).
func (s *Server) handleInviteQR(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	tok, ok, err := s.Game.Invite(r.Context(), bd.ID, u.ID)
	if errors.Is(err, game.ErrNotFound) || (err == nil && !ok) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	code, err := qr.Encode(s.publicBase(r)+"/inbjudan/"+tok, qr.M)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(qrSVG(code)))
}

// qrSVG draws the code as one path of unit squares with a 4-module quiet
// zone, dark on white so every scanner reads it.
func qrSVG(c *qr.Code) string {
	n := c.Size
	var p strings.Builder
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if !c.Black(x, y) {
				continue
			}
			run := 1
			for x+run < n && c.Black(x+run, y) {
				run++
			}
			fmt.Fprintf(&p, "M%d %dh%dv1h-%dz", x+4, y+4, run, run)
			x += run - 1
		}
	}
	size := n + 8
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`, size, size, size, size, p.String())
}

// handleInviteManage is the panel's "Skapa ny länk" and "Återkalla".
func (s *Server) handleInviteManage(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	bd := boardFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var err error
	switch r.PostFormValue("action") {
	case "ny":
		_, err = s.Game.RenewInvite(r.Context(), bd.ID, u.ID)
	case "aterkalla":
		err = s.Game.RevokeInvite(r.Context(), bd.ID, u.ID)
	default:
		http.Error(w, "Ogiltig förfrågan.", http.StatusBadRequest)
		return
	}
	var ge *game.Error
	switch {
	case errors.Is(err, game.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &ge):
		http.Error(w, ge.Msg, ge.Status)
		return
	case err != nil:
		serverError(w, err)
		return
	}
	back := safeNext(r.PostFormValue("back"))
	if back != "/brader" {
		back = boardURL(bd.ID, "samla")
	} else {
		back += fmt.Sprintf("#b%d", bd.ID)
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// renderInvite renders /inbjudan/{token}. Only the board name, its rules and
// the inviter's display name are shown; an invalid token gets one friendly
// page whatever the reason.
func (s *Server) renderInvite(w http.ResponseWriter, r *http.Request, status int, tok string, info *game.InviteInfo, msg string) {
	data := map[string]any{"Title": "Inbjudan", "BodyClass": "is-auth", "Error": msg}
	u, loggedIn := UserFrom(r.Context())
	if loggedIn {
		data["User"] = u
	}
	if info != nil {
		data["Invite"] = info
		data["Token"] = tok
		data["Own"] = loggedIn && info.IsInviter(u.ID)
		next := "/inbjudan/" + tok
		data["LoginURL"] = "/login?next=" + url.QueryEscape(next)
		if s.signupPossible() {
			data["SignupURL"] = "/registrera?inbjudan=" + url.QueryEscape(tok)
		}
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.render(w, status, "inbjudan", data)
}

func (s *Server) handleInvitePage(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	if s.inviteLim.blocked(r) {
		s.renderInvite(w, r, http.StatusTooManyRequests, "", nil, "För många försök. Vänta en stund och försök igen.")
		return
	}
	info, err := s.Game.LookupInvite(r.Context(), tok)
	if errors.Is(err, game.ErrInviteInvalid) {
		s.inviteLim.hit(r)
		s.renderInvite(w, r, http.StatusNotFound, "", nil, "")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.renderInvite(w, r, http.StatusOK, tok, &info, "")
}

func (s *Server) handleInviteAccept(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	u, ok := UserFrom(r.Context())
	if !ok {
		http.Redirect(w, r, "/login?next="+url.QueryEscape("/inbjudan/"+tok), http.StatusSeeOther)
		return
	}
	if s.inviteLim.blocked(r) {
		s.renderInvite(w, r, http.StatusTooManyRequests, "", nil, "För många försök. Vänta en stund och försök igen.")
		return
	}
	s.inviteLim.hit(r)
	board, err := s.Game.AcceptInvite(r.Context(), tok, u.ID)
	switch {
	case errors.Is(err, game.ErrInviteInvalid):
		s.renderInvite(w, r, http.StatusNotFound, "", nil, "")
	case errors.Is(err, game.ErrOwnInvite):
		info, lerr := s.Game.LookupInvite(r.Context(), tok)
		if lerr != nil {
			s.renderInvite(w, r, http.StatusNotFound, "", nil, "")
			return
		}
		s.renderInvite(w, r, http.StatusConflict, tok, &info, game.ErrOwnInvite.Msg)
	case err != nil:
		serverError(w, err)
	default:
		http.Redirect(w, r, boardURL(board, "samla"), http.StatusSeeOther)
	}
}
