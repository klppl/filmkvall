# Startsidan: UX- och flödesspec

Amended by `docs/landing-ux-plan-v2.md`.

Build spec for `GET /` (not logged in). It replaces the current landing's audience, CTAs, step flow and run-it-yourself section. It keeps the visual world from `DESIGN.md` and the ticket-roll form. Copy is Swedish; rationale is English. The builder must also update `.impeccable/surfaces/web-templates-landing-html.md` (audience, job, story, first viewport) and the Ticket section of `DESIGN.md` to match.

Status: decided. Where this spec says "must", it is not a suggestion.

---

## 1. Audience and jobs

The page is for people who will **play**, usually on a phone, usually tonight or this week. Self-hosters get one footer link.

| # | Situation | Arrives from | Must understand in 10 s | Must be able to do |
|---|---|---|---|---|
| A | **"Min sambo/kompis skickade en länk"** | Usually `/inbjudan/{token}` first, then taps "Hur funkar det?" (new link, §2.4). Sometimes typed the bare domain they were told. | "We each make a secret list, it becomes a scratch board, we scratch a film on movie night. It's free and runs in the browser." | Go **back to the invite** and accept it (creates an account on the way). Never lose the invite. |
| B | **"Hörde om det och vill testa"** | Bare domain, shared by word of mouth. | Same ritual, plus "how do I get in here?" | Open mode: create an account. Invite mode: understand they need a link from a friend or a code. Closed mode: understand who to ask. |
| C | **"Har konto, vill logga in"** | Bookmark, expired session. | Nothing. They know. | Find **Logga in** without scrolling, top right, on every screen size. |

Design consequence: the first viewport carries one benefit headline, one sentence of mechanism, one primary action that matches the server's sign-up mode, and Logga in. Everything else is below the fold.

---

## 2. Primary action strategy

### 2.1 What the server passes

`handleRoot` (`internal/server/landing.go`) must add to the template data:

| Key | Type | Value |
|---|---|---|
| `Signup` | string | `s.Cfg.Signup`: `"open"`, `"invite"` or `"closed"` |
| `Invite` | `*game.InviteInfo` or nil | Set only when the URL has `?inbjudan={token}` **and** the token is valid (same lookup as `/inbjudan/{token}`, read-only, same rate limiter). Never consumes it. |
| `InviteURL` | string | `/inbjudan/{token}` when `Invite` is set |

When `?inbjudan=` is present the response must set `Referrer-Policy: no-referrer` (as `renderInvite` does). An invalid or expired token is silently ignored: the page renders as if no token was given (the visitor can still sign up / log in; the invite page itself explains the dead token).

### 2.2 CTA matrix

The same matrix drives three places: the hero ticket, the mobile sticky bar (§4.4) and the final ticket (§6). "Logga in" is always present in the top bar.

| Mode | Primary (foil / on-ticket button) | Secondary (ghost) | Help line under the buttons |
|---|---|---|---|
| **Invite token present** (any mode) | **Tillbaka till inbjudan** → `InviteURL` | Logga in → `/login?next={InviteURL}` | `{Inviter} har bjudit in dig till {BoardName}.` |
| **open** | **Skapa konto** → `/registrera` | Logga in → `/login` | Gratis. Ingen app att ladda ner. |
| **invite** | **Skapa konto med kod** → `/registrera` | Logga in → `/login` | Fått en länk av någon? Öppna den, så hamnar du direkt i ert bräde. |
| **closed** | **Logga in** → `/login` | (none) | Konton skapas av den som driver den här Filmkvällen. Fråga den som tipsade dig. |

Why no dead ends:
- `/registrera` in invite mode shows the code field (`NeedCode`), so "Skapa konto med kod" lands on a working form. The help line routes link-holders to the better path.
- In closed mode `/registrera` renders a "closed" page; the landing never links to it.
- In the invite-token row, `/inbjudan/{token}` already offers "Logga in och acceptera" and, unless closed, "Skapa konto och gå med". The landing just returns them there.

### 2.3 Top bar

- Left: wordmark (unchanged).
- Right, all widths: **Logga in** (outlined foil-hi pill, as today).
- Right, ≥720 px only: "Så funkar det" (anchor to the roll). In open mode also a small foil pill **Skapa konto** after Logga in.
- Remove "Kör själv" and "GitHub" from the bar.

### 2.4 Required adjacent change: the invite page links here

`web/templates/inbjudan.html`, logged-out branch, below the buttons: add `<p class="auth-alt"><a href="/?inbjudan={{$.Token}}#sa-funkar-det">Hur funkar Filmkväll?</a></p>`. This is the main way audience A reaches the landing, and it is what makes "Tillbaka till inbjudan" possible. Without it the most important visitor never sees the explanation.

---

## 3. The explanation flow

**Four steps**, down from five. Board and scratch merge into one continuous moment (the board deals out, one tile lifts and becomes the card you scratch). Swap moves next to ratings in an "after" step. Four stubs on the roll, each one idea.

Scroll track: `4 × 100svh` of demo + tear (currently 560vh for five; target ~420svh including the scratch hold, §4.2). Step counter "1 av 4" stays as a small ticket field, not a label above the headline.

Names in demos: the visitor is **Du**; the other player is **Kim** (a gender-neutral placeholder, clearly a demo; no invented users or quotes).

### Step 1 — Secrecy

- **Idea:** you each make your own list, and nobody can peek.
- **Headline:** `Var för sig, i hemlighet`
- **Sentence:** `Du och den du ser film med lägger till filmer ni vill se och sorterar dem i den ordning ni helst vill. Ingen ser den andras lista.`
- **Animation must show (the aha):** two lists side by side, styled as two phones or two ticket columns: **Du** and **Kim**.
  1. On "Du", five posters drop in one by one and one row visibly drags from position 4 to 2 (ranking is a thing you do, not a form).
  2. On "Kim", rows also fill in, but each row arrives as a **face-down dark card** with a small lock; poster and title never appear. A one-line caption under it: `Kims lista syns inte för dig.`
  3. At the end both columns get a foil **Låst** stamp (ember lock icon is for locks per DESIGN.md).
- **Cut:** "top half main picks / rest bubblare" from the visible step. It's true but it's mechanics; the FAQ covers reserves.

### Step 2 — Fairness

- **Idea:** both lists count equally; films you both picked are safe, and chance settles the rest.
- **Headline:** `Rättvist ihopslaget`
- **Sentence:** `Filmer ni båda valt går rakt in. Valde ni samma film blir det en plats över, och då föreslår ni varsin film och slumpen avgör.`
- **Animation must show:**
  1. The two columns from step 1 slide toward each other. Kim's cards stay face down **except** the ones that match yours: those flip and **merge into one poster** with a sage `Båda valde` chip. This is the only moment Kim's picks become visible, which is also true in the app.
  2. All posters pour into a single "pot" (a ticket box / slot under the columns), counter ticks up.
  3. One empty dashed slot appears, labelled `En plats över`. Two posters slide in from left (Du) and right (Kim). The **coin** spins (keep the current flat scaleX coin, it reads well) and lands. Winner drops into the pot; loser slides to a small shelf labelled `Reserv`.
- **Cut:** "crypto/rand", "servern", "när båda låst". Non-technical people need "slumpen avgör", not the RNG.

### Step 3 — The board and the scratch (emotional peak)

- **Idea:** every film is hidden under gold; on movie night you scratch one, and that's the film.
- **Headline (board phase):** `Allt hamnar under guld`
- **Sentence:** `Filmerna blandas och läggs på ett skrapbräde. Varje ruta visar bara genren, så ni vet ungefär vad ni får men inte vad.`
- **Headline (scratch phase, swaps in on the same stub):** `Skrapa fram kvällens film`
- **Sentence:** `Skrapa en ruta, eller tryck Slumpa. Under guldet finns filmen, med betyg, trailer och var den går att streama.`
- **Animation must show:**
  1. **The deal** (wow #1, §4): the pot empties and 20 foil tiles deal onto a 5×4 grid in a fast cascade, each landing with a tiny bounce and a genre icon stamping on. A single light glint sweeps across the whole board when the last tile lands.
  2. One tile pulses, lifts off the board (scale + shadow from "Lifted object") and grows into the full scratch card in the centre.
  3. **The scratch** (wow #2, the peak): the visitor scratches it themselves (spec in §4.1). Caption before scratching: `Skrapa med fingret`. On reveal the poster pops, a ticket-stamp lands: `Kvällens film: Looper`, and under it a row of three facts as printed ticket fields: `Betyg 7,4` · `Längd 1 h 59 min` · `Finns på` + one streaming name. Use only data that is real for that film.
- **Board rules (size, genre lock):** not in the step. One FAQ entry (§5). They are creator settings and add a decision the visitor doesn't need yet.

### Step 4 — After

- **Idea:** you're never stuck with a film, and you find out what the other really thought.
- **Headline:** `Inte sugen? Byt.`
  `Betygen syns när ni båda röstat.` (second line of the headline set smaller, as a subhead in title style)
- **Sentence:** `Passar filmen inte ikväll kan ni byta den mot en reserv. Efteråt sätter ni varsitt betyg från 1 till 10, och ingen ser den andras förrän båda har satt sitt.`
- **Animation must show:**
  1. On the revealed Looper card a ghost button `Byt mot reserv` presses itself once: the poster slides out to the side, foil re-covers its place, and a reserve poster (Big Fish, the step 2 loser) slides in. This closes the loop with step 2: the reserve shelf was for this.
  2. Two score boxes `Du` and `Kim` show `?`; Du's flips to `8`, a beat later Kim's flips to `9`, then `Snitt 8,5` appears in foil-hi. Keep the current dr-score timing, it works.

---

## 4. Wow moments, restraint, motion rules

The roll stays scroll-driven with native scrolling (no scroll-jacking, no snap). Motion is spent in three places only.

### 4.1 Wow: a real scratch on the landing (the peak)

- Reuse the app's canvas scratch technique (same foil gradient, hatch texture, glint sweep as `bradet.js`) so the landing scratch feels identical to the real thing. Extract shared code rather than writing a second scratcher.
- Pointer events on the canvas only, `touch-action: none` on the card only. Card width: `min(62vw, 300px)` on phones, so there is always a 19vw strip of page on each side to keep scrolling with a thumb.
- Brush ~34 px radius, soft edge; tiny foil-dust particles fall from the stroke (CSS or canvas, ≤ 30 particles alive, fade in 400 ms).
- On Android, `navigator.vibrate(8)` at most every 120 ms while scratching (no-op on iOS; never on reduced motion).
- At **55 % cleared**: the remaining foil blurs off (300 ms), the glint sweeps, the stamp `Kvällens film: Looper` lands with a 1.15 → 1 scale and a short shadow thump. No confetti, no sound.
- **Hold:** while the card is unscratched the stub does not tear; the step's scroll range gets an extra 60svh so normal scrolling doesn't skip it. If the visitor keeps scrolling past the hold without scratching, the card **auto-scratches** along the current S-path (the existing SVG mask path animation) driven by scroll. Nobody is forced to interact; everyone sees the reveal.
- Two small controls under the card: `Skrapa åt mig` (auto-scratch, button) and after reveal `Skrapa igen` (resets foil). The first is the keyboard and switch-access route; it's the landing's version of "Skrapa fram allt direkt".
- The scratch card is the only element on the page that captures pointer drags.

### 4.2 Wow: the deal

- 20 tiles, 35 ms stagger, each tile 260 ms from the pot position to its cell with a slight rotation (`--rz`, already computed in `landing.js`) settling to 0, ending in a 4 px overshoot. Genre icon fades in at 80 % of each tile's flight. One board-wide glint at the end.
- Triggered when step 3 becomes the front stub, then **time-based**, not scroll-scrubbed (scrubbing a deal backwards looks broken). Plays once per page view; scrolling back up shows the dealt board.

### 4.3 Wow (small): the ticket feeds out

- On first load, the hero ticket feeds down out of the top bar as from a ticket machine: 520 ms, translateY(-30 %) → 0 with a slight overshoot, the perforation dots "punch" in left to right (60 ms), then the stub drops into its tilted hang with a 2° swing that settles. Once per session (`sessionStorage`).
- The tear between steps stays (the user likes it) but gets more physical: the stub rotates from its **top-left corner** like paper tearing along the perforation (pivot at the perf line, not the centre), the dots along the tear briefly fray (3 dots offset 1–2 px), and the stub falls away with an accelerating curve (ease-in) and a shadow that grows as it "drops toward the viewer". Duration is still scroll-driven by `--t`.

### 4.4 Restraint

- Steps 1, 2, 4: small motions only (drop-ins, flips, the coin). No parallax on text. Headlines and body text never move except with their stub.
- Foil glints: only on the deal's final sweep, the scratch reveal, and buttons' existing hover. No ambient shimmer loops anywhere; foil that sparkles constantly stops meaning "touch this".
- Hero: no auto-playing demo. The hero's stub shows a static row of foil tiles (genre icons) with one partly scratched tile (poster corner showing) as the visual hook, and `Se hur det funkar ↓`.
- Mobile sticky CTA bar: appears after the hero leaves the viewport, 64 px + safe area, ink-0 at 92 % with blur, primary + Logga in from the CTA matrix. It **hides during step 3** (the scratch) and on the final ticket (which has its own CTA).

### 4.5 Mobile first (~390 px)

- Hero ticket fills the first `100svh` minus the bar; headline at `clamp(52px, 15vw, 96px)`; buttons full width, 52 px tall, primary first.
- Stubs stack vertically, perforation horizontal (as today). Each stub's demo sits **above** its text on phones so the motion is seen first, text is under the thumb.
- Total scroll for the roll on a phone: no more than ~5 screen heights. Test on a 390×844 and a 360×740 viewport; the scratch card and its two buttons must fit without scrolling inside the stub.
- Use `svh`, not `vh`, for the sticky stage (mobile URL bar).
- Posters: `w342` from the allowlist, `loading="lazy"` except step 1, explicit `width/height` to prevent layout shift.

### 4.6 Reduced motion

- No feed-out, no tear, no deal flight, no glints, no particles, no vibration. Stubs stack fully shown, as today.
- Every demo renders its **final state**: Kim's face-down list with "Låst"; merged posters with "Båda valde", the coin result as text; the dealt board; the scratch card **still scratchable** (scratching is the visitor's own action, not motion) with an instant reveal at 55 %; the swapped poster and revealed scores.
- `Skrapa åt mig` reveals instantly.

### 4.7 Accessibility

- Every demo stays `aria-hidden`; the step text alone must explain the step (it does, by design of §3).
- The scratch card is the exception: a real `<button>` `Skrapa åt mig` with a live region announcing `Kvällens film: Looper`.
- Focus order: bar → hero CTAs → steps → FAQ → final CTA → footer. Stubs that are torn away are `inert` (already done).

---

## 5. Trust and objections

Answer the two biggest inline in the hero help line (free, no app). Everything else goes in a short FAQ right after the roll, before the final ticket, as `<details>` rows on a dark stub. Max six questions. Answers are one or two sentences.

| Question | Answer | Where |
|---|---|---|
| Kostar det något? | Nej. Inga annonser, inga betalningar. | Hero help line (open mode) + FAQ |
| Måste jag ladda ner en app? | Nej, allt funkar i webbläsaren på mobilen eller datorn. Vill du kan du lägga den på hemskärmen. | Hero help line + FAQ |
| Ser Kim min lista? | Nej. Medan ni bygger listorna ser ingen den andras. Det enda som syns är filmer ni båda valt, och efter skrapet kan ni se vem som valde filmen. | FAQ (reinforced in step 1) |
| Tänk om vi inte gillar filmen? | Byt den mot en reserv. Filmen läggs tillbaka under guldet på en ny plats. | FAQ (shown in step 4) |
| Kan vi bestämma vad som hamnar på brädet? | Den som skapar brädet väljer hur många filmer det ska vara, från 10 till 100, och kan låsa det till vissa genrer, till exempel bara skräck. | FAQ only |
| Hur kommer vi igång? | En av er skapar ett bräde och skickar inbjudan som länk eller QR-kod. Den andra öppnar länken och går med. | FAQ (this is the bridge to the CTA) |

Verify "efter skrapet kan ni se vem som valde filmen": true by default (`show_chosen_by` setting, defaults on). If that default changes, change the answer.

Do not add testimonials, user counts or ratings of the app; none exist (PRODUCT.md).

---

## 6. Close and footer

### Final ticket

Keep the closing foil ticket with the "Admit two" stub; change its job from GitHub to the CTA matrix.

- Headline: `Ikväll bestämmer guldet`
- Hook: `Skapa ett bräde, skicka länken till den du ser film med, och börja lägga till filmer.` (open mode; see copy deck for other modes)
- Buttons: the CTA matrix (§2.2), as on-ticket dark pills.
- Stub fields (aria-hidden, decorative): `Nº 0002` · `Gäller två` · `Plats soffan`.

### Footer

A single quiet line under the final ticket, cream-3, 14 px:

`Om Filmkväll` (→ `/om`) · `Kör din egen` (→ `https://github.com/klppl/filmkvall`, `rel="noopener"`) · `Filmdata och bilder från TMDB` (plain text; full attribution stays on `/om`)

### Remove from the page entirely

The whole `#kor-sjalv` section: compose file, docker pull pill, copy buttons, run-facts (`AUTH_MODE`, SQLite, amd64/arm64, TMDB key, MDBList, admin), "Installationsguiden". Also the `Drift: egen server` hero ticket field and the copy-button JS. The README already covers running it.

---

## 7. Copy deck

Every visible string. `{…}` are template values. Ticket fields are tracked caps (CSS uppercases them; write them in normal case).

### `<head>`
- Title: `Filmkväll – skrapa fram kvällens film`
- Meta description: `Gör varsin hemlig topplista. Filmkväll blandar dem till ett skrapbräde av guld, och på filmkvällen skrapar ni fram filmen. Gratis, i webbläsaren.`

### Top bar
- Wordmark: `Filmkväll` (aria-label `Filmkväll, startsidan`)
- `Så funkar det` (≥720 px)
- `Skapa konto` (open mode, ≥720 px)
- `Logga in`

### Hero ticket
- Kicker (ticket field): `Filmkväll · för två`
- H1: `Skrapa fram kvällens film`
- Hook: `Ni gör varsin hemlig topplista. Filmkväll blandar dem till ett skrapbräde av guld. På filmkvällen skrapar ni en ruta, och ingen behöver bestämma.`
- CTAs + help line: per §2.2:
  - Invite token: `Tillbaka till inbjudan` / `Logga in` / `{Inviter} har bjudit in dig till {BoardName}.`
  - open: `Skapa konto` / `Logga in` / `Gratis. Ingen app att ladda ner.`
  - invite: `Skapa konto med kod` / `Logga in` / `Fått en länk av någon? Öppna den, så hamnar du direkt i ert bräde.`
  - closed: `Logga in` / `Konton skapas av den som driver den här Filmkvällen. Fråga den som tipsade dig.`
- Ticket fields: `Gäller` `två personer` · `Plats` `soffan` · `Kostar` `inget` · `Beslut` `på sekunder`
- Stub CTA: `Se hur det funkar` (aria-label `Se hur det funkar`)

### Roll
- Section aria-label: `Så funkar det`
- Step counter: `1 av 4`, `2 av 4`, `3 av 4`, `4 av 4`

Step 1
- H2: `Var för sig, i hemlighet`
- Text: `Du och den du ser film med lägger till filmer ni vill se och sorterar dem i den ordning ni helst vill. Ingen ser den andras lista.`
- Demo: `Du` · `Kim` · `Kims lista syns inte för dig.` · `Låst`

Step 2
- H2: `Rättvist ihopslaget`
- Text: `Filmer ni båda valt går rakt in. Valde ni samma film blir det en plats över, och då föreslår ni varsin film och slumpen avgör.`
- Demo: `Båda valde` · `En plats över` · `Lott` (coin) · `Reserv` · result line `Parasite fick platsen. Big Fish blev reserv.`

Step 3
- H2 (board): `Allt hamnar under guld`
- Text (board): `Filmerna blandas och läggs på ett skrapbräde. Varje ruta visar bara genren, så ni vet ungefär vad ni får men inte vad.`
- H2 (scratch): `Skrapa fram kvällens film`
- Text (scratch): `Skrapa en ruta, eller tryck Slumpa. Under guldet finns filmen, med betyg, trailer och var den går att streama.`
- Demo: `Skrapa med fingret` · `Skrapa åt mig` · `Skrapa igen` · stamp `Kvällens film: Looper` · fields `Betyg` · `Längd` · `Finns på` (values from real data for Looper; if streaming data can't be verified at build time, drop `Finns på` rather than invent it)
- Live region on reveal: `Kvällens film: Looper`

Step 4
- H2: `Inte sugen? Byt.`
- Subhead: `Betygen syns när ni båda röstat.`
- Text: `Passar filmen inte ikväll kan ni byta den mot en reserv. Efteråt sätter ni varsitt betyg från 1 till 10, och ingen ser den andras förrän båda har satt sitt.`
- Demo: `Byt mot reserv` · `Du` · `Kim` · `?` · `Snitt`

### FAQ
- H2: `Bra att veta`
- `Kostar det något?` — `Nej. Inga annonser, inga betalningar.`
- `Måste jag ladda ner en app?` — `Nej, allt funkar i webbläsaren på mobilen eller datorn. Vill du kan du lägga den på hemskärmen.`
- `Ser den andra min lista?` — `Nej. Medan ni bygger listorna ser ingen den andras. Det enda som syns är filmer ni båda valt, och efter skrapet kan ni se vem som valde filmen.`
- `Tänk om vi inte gillar filmen?` — `Byt den mot en reserv. Filmen läggs tillbaka under guldet på en ny plats.`
- `Kan vi bestämma vad som hamnar på brädet?` — `Den som skapar brädet väljer hur många filmer det ska vara, från 10 till 100, och kan låsa det till vissa genrer, till exempel bara skräck.`
- `Hur kommer vi igång?` — `En av er skapar ett bräde och skickar inbjudan som länk eller QR-kod. Den andra öppnar länken och går med.`

### Final ticket
- H2: `Ikväll bestämmer guldet`
- Hook by mode:
  - Invite token: `{Inviter} väntar på dig i {BoardName}.`
  - open: `Skapa ett bräde, skicka länken till den du ser film med, och börja lägga till filmer.`
  - invite: `Har du fått en länk? Öppna den. Har du en kod? Skapa ett konto.`
  - closed: `Har du ett konto? Logga in och skrapa fram kvällens film.`
- Buttons: per §2.2
- Stub fields: `Nº` `0002` · `Gäller` `två` · `Plats` `soffan`

### Mobile sticky bar
- Same primary/secondary labels as §2.2. No help line.

### Footer
- `Om Filmkväll` · `Kör din egen` · `Filmdata och bilder från TMDB`

### Invite page addition (`inbjudan.html`)
- `Hur funkar Filmkväll?`

---

## 8. Keep and cut

### Keep
- **The ticket roll and the scroll tear.** The user likes it, and it is the page's identity. Made more physical (§4.3), not replaced.
- **The visual system.** Velvet blacks, foil-means-touch, Big Shoulders uppercase, perforations in ink-0, real posters in 2:3. Unchanged.
- **The poster allowlist and `/landing/img/` route.** Posters used: Arrival, District 9, Interstellar, Looper, The Thing (Du); Parasite, Big Fish, Midsommar (Kim / draw); Looper (scratch). Add none unless also added to `landingPosters`.
- **The coin, the blind-score reveal, `--q`/`--t` progress model, `inert` on torn stubs, poster error fallback, reduced-motion stacking.** All work; extend, don't rewrite.
- **The closing foil ticket with the Admit-two stub.** New job (CTA), same object.

### Cut
- **`#kor-sjalv` (compose, docker pull, run facts, install link)** — wrong audience; it's jargon to a player and lives in the README.
- **"Kör din egen", "docker pull" and the copy pill in the hero** — the hero's only action must be the one that gets a player in.
- **"Kör själv" and "GitHub" in the top bar** — moved to one footer link.
- **"Drift: egen server" and "Licens: lagom" hero fields** — they answer questions players don't ask; replaced by "Kostar: inget" and "Beslut: på sekunder".
- **Step 5 as its own stub** — board and scratch merge (one continuous moment); swap joins ratings. Four steps explain more than five because each hands off to the next visibly (the reserve from step 2 is the swap in step 4).
- **"TMDB", "servern", "crypto", "lås listorna", "huvudval/reserver"-mechanics in step copy** — true but technical; the animation shows it without naming it.
- **"Admit two" as the closing headline** — English, and says nothing about what to do. Kept only as the stub's spirit.
- **Copy-button JS in `landing.js`** — nothing left to copy.
