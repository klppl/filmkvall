package server

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"filmkvall/internal/config"
)

// selfHostingRe matches run-it-yourself jargon that must stay off the
// players' landing page (it lives in the README).
var selfHostingRe = regexp.MustCompile(`(?i)docker|compose|ghcr\.io|TMDB_API_KEY|API-nyckel|AUTH_MODE|SIGNUP=|SQLite|self-host|egen server`)

// hrefs lists every link target on a page.
var hrefRe = regexp.MustCompile(`href="([^"]*)"`)

func hrefs(page string) []string {
	var out []string
	for _, m := range hrefRe.FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestLandingCTAPerSignupMode(t *testing.T) {
	cases := []struct {
		mode, primary, help string
		signupLink          bool
	}{
		{config.SignupOpen, `<a class="lp-btn" href="/registrera">Skapa konto</a>`, "Gratis. Ingen app att ladda ner.", true},
		{config.SignupInvite, `<a class="lp-btn" href="/registrera">Skapa konto med kod</a>`, "Fått en länk av någon? Öppna den, så hamnar du direkt i ert bräde.", true},
		{config.SignupClosed, `<a class="lp-btn" href="/login">Logga in</a>`, "Konton skapas av den som driver den här Filmkvällen. Fråga den som tipsade dig.", false},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			ts, _ := newTestAppCfg(t, withSignup(tc.mode))
			c := client(t)
			r, page := get(t, c, ts.URL+"/")
			if r.StatusCode != http.StatusOK {
				t.Fatalf("landing: %d", r.StatusCode)
			}
			// The same matrix drives the hero, the final ticket and the sticky bar.
			if n := strings.Count(page, tc.primary); n != 3 {
				t.Fatalf("primary CTA %q appears %d times, want 3", tc.primary, n)
			}
			if !strings.Contains(page, tc.help) {
				t.Fatalf("help line missing: %q", tc.help)
			}
			if !strings.Contains(page, `class="lp-login" href="/login"`) {
				t.Fatal("Logga in must always be in the top bar")
			}
			if strings.Contains(page, "Tillbaka till inbjudan") {
				t.Fatal("no invite, no way back to one")
			}
			if got := strings.Contains(page, `href="/registrera"`); got != tc.signupLink {
				t.Fatalf("links to /registrera: %v, want %v", got, tc.signupLink)
			}
			if got := strings.Contains(page, `class="lp-join lp-wide"`); got != (tc.mode == config.SignupOpen) {
				t.Fatalf("top-bar Skapa konto: %v", got)
			}
			// No dead ends: every same-site target the page links to answers 200.
			for _, h := range hrefs(page) {
				if !strings.HasPrefix(h, "/") || strings.HasPrefix(h, "/static/") {
					continue
				}
				if r, _ := get(t, client(t), ts.URL+h); r.StatusCode != http.StatusOK {
					t.Fatalf("%s links to %s: %d", tc.mode, h, r.StatusCode)
				}
			}
			if tc.mode == config.SignupInvite {
				if _, form := get(t, c, ts.URL+"/registrera"); !strings.Contains(form, `name="code"`) {
					t.Fatal("Skapa konto med kod must land on a form with the code field")
				}
			}
		})
	}
}

func TestLandingIsForPlayers(t *testing.T) {
	ts := newTestServer(t)
	r, page := get(t, client(t), ts.URL+"/")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("landing: %d", r.StatusCode)
	}
	if m := selfHostingRe.FindString(page); m != "" {
		t.Fatalf("self-hosting text on the players' page: %q", m)
	}
	if !strings.Contains(page, "<title>Filmkväll – skrapa fram kvällens film</title>") || !strings.Contains(page, `<meta name="description"`) {
		t.Fatal("title and description from the copy deck")
	}
	// GitHub only once, in the footer, as "Kör din egen"; TMDB attribution stays.
	if strings.Count(page, "github.com") != 1 || !strings.Contains(page, `<a href="https://github.com/klppl/filmkvall" rel="noopener">Kör din egen</a>`) {
		t.Fatal("GitHub belongs in the footer only")
	}
	if !strings.Contains(page, `href="/om"`) || !strings.Contains(page, "Filmdata och bilder från TMDB") {
		t.Fatal("footer: /om and the TMDB line")
	}
	// The v2 copy deck: one word for the other person, the cause before the
	// draw, and the visitor's benefit as the close. Retired words stay off.
	for _, want := range []string{"Filmkompis", "din filmkompis", "Lika många var", "Ledig ruta", "Varje film göms i en ruta", "Inte rätt film ikväll? Byt.", "Betyg i hemlighet", "Slipp välja film ikväll", "Ert skrapbräde", "1 av 5", "5 av 5"} {
		if !strings.Contains(page, want) {
			t.Errorf("landing copy missing %q", want)
		}
	}
	if m := regexp.MustCompile(`(?i)den andra|den andras|\bKim\b|guldet|av guld|under guld|motspelare|bubblare|röstat|Rättvist ihopslaget|Låst`).FindString(page); m != "" {
		t.Errorf("retired landing word %q", m)
	}
	// Keyboard and screen-reader users can leave the roll for the linear stack.
	if !strings.Contains(page, `<button type="button" class="roll-skip roll-show-all" hidden>Visa alla steg</button>`) {
		t.Error("the roll needs a Visa alla steg route")
	}
	// The scratch card has a keyboard route and a live region.
	if !strings.Contains(page, `<button type="button" class="ds-btn ds-auto" hidden>Skrapa åt mig</button>`) || !strings.Contains(page, `role="status"`) {
		t.Fatal("scratch needs Skrapa åt mig and a live region")
	}
	// Every poster the page shows is on the allowlist.
	for _, m := range regexp.MustCompile(`/landing/img/([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if !landingPosters[m[1]] {
			t.Fatalf("poster %s is not allowlisted", m[1])
		}
	}
	// Logged in: straight to the board list, not the landing.
	c := login(t, ts, "1")
	if _, home := get(t, c, ts.URL+"/"); strings.Contains(home, "lp-hero") {
		t.Fatal("players skip the landing page")
	}
}

func TestLandingInviteToken(t *testing.T) {
	for _, mode := range []string{config.SignupOpen, config.SignupInvite, config.SignupClosed} {
		t.Run(mode, func(t *testing.T) {
			ts, s := newTestAppCfg(t, withSignup(config.SignupOpen))
			a := login(t, ts, "1")
			b := login(t, ts, "2")
			s.Cfg.Signup = mode // switch after both have registered
			id := createBoard(t, a, ts.URL, "Fredag")
			tok := inviteToken(t, a, ts.URL, id)
			anon := client(t)

			// The invite page links here, carrying the token.
			if _, inv := get(t, anon, ts.URL+"/inbjudan/"+tok); !strings.Contains(inv, `href="/?inbjudan=`+tok+`#sa-funkar-det">Hur funkar Filmkväll?</a>`) {
				t.Fatal("invite page must link to the landing with its token")
			}

			// Valid: every CTA returns to the invite, whatever the mode.
			r, page := get(t, anon, ts.URL+"/?inbjudan="+tok)
			if r.StatusCode != http.StatusOK || r.Header.Get("Referrer-Policy") != "no-referrer" {
				t.Fatalf("landing with invite: %d %q", r.StatusCode, r.Header.Get("Referrer-Policy"))
			}
			back := `<a class="lp-btn" href="/inbjudan/` + tok + `">Tillbaka till inbjudan</a>`
			if strings.Count(page, back) != 3 {
				t.Fatal("hero, sticky bar and final ticket lead back to the invite")
			}
			if !strings.Contains(page, "Alexander har bjudit in dig till Fredag.") || !strings.Contains(page, "Alexander väntar på dig i Fredag.") {
				t.Fatal("help line and close name the inviter and board")
			}
			if strings.Count(page, `href="/login?next=%2Finbjudan%2F`+tok+`"`) != 4 { // top bar + three CTA rows
				t.Fatal("Logga in returns to the invite")
			}
			if strings.Contains(page, `href="/registrera`) || strings.Contains(page, `href="/login"`) {
				t.Fatal("no CTA may drop the invite")
			}
			// Read-only: the invite still works afterwards.
			if r, _ := get(t, anon, ts.URL+"/inbjudan/"+tok); r.StatusCode != http.StatusOK {
				t.Fatal("looking at the landing must not use the invite")
			}

			// Invalid: ignored, the page renders for the mode.
			r, page = get(t, anon, ts.URL+"/?inbjudan="+strings.Repeat("x", 43))
			if r.StatusCode != http.StatusOK || strings.Contains(page, "Tillbaka till inbjudan") || r.Header.Get("Referrer-Policy") != "no-referrer" {
				t.Fatal("an invalid token is silently ignored")
			}

			// Used: once the partner has joined, the token shows nothing.
			if r := post(t, b, ts.URL+"/inbjudan/"+tok, nil); r.StatusCode != http.StatusSeeOther {
				t.Fatalf("accept: %d", r.StatusCode)
			}
			if _, page := get(t, anon, ts.URL+"/?inbjudan="+tok); strings.Contains(page, "Tillbaka till inbjudan") || strings.Contains(page, "Fredag") {
				t.Fatal("a used invite must not be shown")
			}
		})
	}
}

func TestLandingInviteRateLimited(t *testing.T) {
	ts, _ := newTestAppCfg(t, withSignup(config.SignupOpen))
	a := login(t, ts, "1")
	id := createBoard(t, a, ts.URL, "Fredag")
	tok := inviteToken(t, a, ts.URL, id)
	c := client(t)
	for i := 0; i < inviteLimit; i++ {
		get(t, c, ts.URL+"/?inbjudan="+strings.Repeat("x", 43))
	}
	// Guessing on the landing counts against the same limit as the invite page.
	if r, _ := get(t, c, ts.URL+"/inbjudan/"+tok); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("invite page after landing guesses: %d", r.StatusCode)
	}
	if r, page := get(t, c, ts.URL+"/?inbjudan="+tok); r.StatusCode != http.StatusOK || strings.Contains(page, "Tillbaka till inbjudan") {
		t.Fatal("blocked clients get the plain landing")
	}
}

// The invite token must not leak as a referrer: the header and the page's
// <meta name="referrer"> (which overrides the header once parsed) agree.
func TestInviteReferrerPolicy(t *testing.T) {
	ts, _ := newTestAppCfg(t, withSignup(config.SignupOpen))
	a := login(t, ts, "1")
	tok := inviteToken(t, a, ts.URL, createBoard(t, a, ts.URL, "Fredag"))
	const meta = `<meta name="referrer" content="%s">`
	for _, tc := range []struct{ path, want string }{
		{"/?inbjudan=" + tok, "no-referrer"},
		{"/?inbjudan=", "no-referrer"},
		{"/?inbjudan=" + strings.Repeat("x", 43), "no-referrer"},
		{"/inbjudan/" + tok, "no-referrer"},
		{"/inbjudan/" + strings.Repeat("y", 43), "no-referrer"},
		{"/", "same-origin"},
	} {
		r, page := get(t, client(t), ts.URL+tc.path)
		if got := r.Header.Get("Referrer-Policy"); got != tc.want {
			t.Errorf("%s: header %q, want %q", tc.path, got, tc.want)
		}
		if !strings.Contains(page, fmt.Sprintf(meta, tc.want)) || strings.Count(page, `name="referrer"`) != 1 {
			t.Errorf("%s: meta referrer must be exactly %q", tc.path, tc.want)
		}
	}
}

func TestTicketDate(t *testing.T) {
	cases := map[string]string{
		"2026-11-30": "Mån 30 nov",
		"2026-05-02": "Lör 2 maj",
		"2027-01-03": "Sön 3 jan",
	}
	for in, want := range cases {
		d, err := time.Parse("2006-01-02", in)
		if err != nil {
			t.Fatal(err)
		}
		if got := ticketDate(d); got != want {
			t.Errorf("ticketDate(%s) = %q, want %q", in, got, want)
		}
	}
}
