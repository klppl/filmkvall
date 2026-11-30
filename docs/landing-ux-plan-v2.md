# Startsidan v2: tydlighet och ordval

Plan for the second round on `GET /` (not logged in). It amends `docs/landing-ux-spec.md`; where the two disagree, this file wins. The visual world stays: gold ticket roll, the tear on scroll, the real scratch. This round changes **what the page says and what the demos show**, so that a first-time visitor on a phone understands each step without help. Copy is Swedish, rationale English.

Status: decided. One recommendation per decision.

Reviewed live at 390×700 (dev mode with devfake, so posters were blank frames; everything else rendered as in production).

---

## 1. Diagnosis

| # | Feedback | Why it fails for a first-time visitor on a phone |
|---|---|---|
| 1 | The teaser under the hero ticket is odd and unreadable | On phones the stub shows 6 small tiles plus one tile spanning 2×2, crammed into 5 columns. A board is a grid of **equal** cells; one giant cell breaks that pattern, so the eye reads "a collage" or "icons", not "a board". The big tile is the only one meant to look scratched, but its scratch path is a thin S-curve. On a dark poster (or a poster that hasn't loaded) it shows up as a black squiggle on gold, so it looks like a smudge, not a reveal. Nothing names the object either. The visitor has not read anything about boards yet, so they have no word to hang it on. |
| 2 | "Den andra" is strange | It is a pronoun-ish leftover, not a role. As a column label next to "Du" it reads as "the other one", which sounds cold, and in sentences ("Den andras lista syns inte för dig") it turns into a tongue-twister. "Kim" failed for the opposite reason: a made-up person the visitor doesn't know. The label needs to name a **relationship** the visitor already has. |
| 3 | "Rättvist ihopslaget" is very unclear | The headline is a claim ("fair") about a process the visitor hasn't seen, made with a verb ("slå ihop") that suggests mashing, not dividing places. The sentence then compresses three mechanics into one line: films you both picked, a spot left over, a draw. Its cause ("Valde ni samma film blir det en plats över") is logical only if you already know that each person gets a fixed number of places. Nothing on the page says that, and the demo (cards converge, a pot counts to 9, a slot appears from nowhere) shows the result without the reason. On the phone, mid-scroll, the frame is mostly empty: a slot, an edge-on coin and "8 till brädet". |
| 4 | "Allt hamnar under guld" | "Guld" is our material, not the visitor's word. To a newcomer "under guld" reads as a metaphor (riches? a prize?) rather than "under a scratch-off layer". Everyone in Sweden knows a scratch card has **rutor** you scratch; that is the word to use. |
| 5 | "Inte sugen? Byt." + "Betygen syns när ni båda har röstat" | Two unrelated features share one headline slot, set as headline plus subhead, so the visitor tries to read them as one idea ("you swap… and then ratings appear?"). "Röstat" suggests a vote **about which film to see**, which collides with the swap right above it. The demo has the same problem: a swap card and three score boxes sit side by side with no order between them. |
| 6 | "Ikväll bestämmer guldet" | Same "guld" problem as #4, but worse: the material becomes the subject of a sentence and makes the decision, which sounds mystical and slightly silly. A closing line should restate the visitor's benefit in their own words. |

Two more problems found during the live check, fixed by this plan:
- **"Låst" stamps in step 1.** "Lock" is app procedure, not a benefit. A visitor doesn't know what locking means and reads the lock as "can't edit".
- **The 20-tile deal in step 3.** On a 360 px phone the tiles are ~44 px wide and the board doesn't connect to step 2 (which ended in a pot reading "9"). Where did 20 come from? The story breaks between the steps.

---

## 2. The explanation as a story

**Five steps.** Step 4 of v1 splits into **swap** (4) and **ratings** (5). Board and scratch stay one stub (3) with two phases, because the lift from board to card is the page's best moment and works.

One demo world runs through all five steps, so every step visibly hands off to the next:

- **Brädet has 6 rutor, 3 from each list.** Small enough to read on a phone, the same size as a Triss ticket (which every Swede has scratched), and true to the real rule (each person's top half goes in).
- Du: Arrival, Looper, District 9 (top 3 after the drag in step 1), then Interstellar, The Thing.
- Filmkompis: hidden, except Arrival (shared, revealed in step 2) and Parasite (their proposal in the draw, which is public in the app as well).
- The draw: Du proposes Big Fish, Filmkompis proposes Parasite. Parasite wins, Big Fish becomes a reserve.
- Scratched in step 3: Looper. Swapped in step 4: Looper out, Big Fish (the reserve from step 2) in. Rated in step 5: Big Fish.

Roll length: `WEIGHT = [1, 1.3, 1.6, 0.7, 0.6]` (total 5.2), track `520svh` (was 440). Steps 4 and 5 are short. Scroll cost on a phone grows by under one screen.

### Step 1: Var för sig, i hemlighet

- **Idea:** you each make your own ranked list, and you can't see each other's.
- **Headline:** `Var för sig, i hemlighet` (unchanged; it works)
- **Text:** `Du och din filmkompis gör varsin topplista med filmer ni vill se. Ni ser inte varandras listor.`
- **Animation** (layout as today, two columns):
  1. Column labels appear: `Du` (left), `Filmkompis` (right).
  2. Du: five posters drop in one by one; Looper drags from 4 to 2 (as today).
  3. Filmkompis: five face-down cards with the lock icon drop in at the same pace. Caption under them fades in: `Dold för dig`.
  4. End: a foil stamp `Klar` lands on each column (Du first, Filmkompis 300 ms later). **No lock icon in the stamp** (the lock means "hidden" on the cards; one icon, one meaning).
- **Shape on phone:** unchanged. Labels: Big Shoulders 800, 18 px, tracking **.08em** under 420 px (was .16em) so `FILMKOMPIS` fits a 120 px column.

### Step 2: Lika många var (replaces "Rättvist ihopslaget")

How it really works (`internal/game/recon.go`): each person's top half (board size / 2) goes into the pot. A film both picked counts once, so each shared film leaves one place empty. For every empty place each person proposes one film, and a coin (`s.Rand.Intn(2)`) picks one. The loser becomes a reserve. Edge cases (identical proposals, a proposal already in the pot) resolve automatically and don't need explaining.

The grandparent version: **the board has the same number of places for each of you; when you both picked the same film a place is left over, and the lottery fills it.** The cause (equal places) goes first, then the consequence. That order is what v1 was missing.

- **Idea:** your top films fill the board, the same number from each of you, and if you picked the same film, the free spot is settled by lottery.
- **Headline:** `Lika många var`
- **Text:** `Toppen av era listor hamnar på brädet, lika många från var och en. Har ni valt samma film blir en ruta ledig, och då föreslår ni varsin film och lotten väljer.`
- **Animation** (new layout, top to bottom; times as fractions of `--q`):
  1. **0–0.12** Top: two short rows side by side, `Du` with 3 small posters (Arrival, Looper, District 9) and `Filmkompis` with 3 face-down cards. Below: an empty board of **6 dashed rutor in 3×2**, with the caption `Brädet · 6 rutor · 3 var` above it.
  2. **0.12–0.32** Du's three posters fly into the top row of the board, 90 ms apart.
  3. **0.32–0.52** Filmkompis's cards fly toward the bottom row, still face down. The first two land in rutor 4 and 5. The third (Arrival) **veers to the Arrival ruta**, flips mid-flight, lands on top of Du's Arrival and merges with it; a sage ring and the chip `Båda valde` appear on that ruta. Ruta 6 stays empty: its dashed edge brightens to foil-lo and the label `Ledig ruta` appears inside it.
  4. **0.52–0.66** Two posters rise above the empty ruta: Big Fish on the left, tagged `Du`, and Parasite on the right, tagged `Filmkompis`. Between them the flat coin labelled `Lott` (keep the current coin).
  5. **0.66–0.80** The coin spins (current scaleX spin) and lands.
  6. **0.80–0.92** Parasite drops into ruta 6. Big Fish slides right to a shelf labelled `Reserv` and greys slightly.
  7. **0.92–1** Result line: `Parasite fick rutan. Big Fish blev reserv.`
- **Remove:** the pot, its counter and `till brädet`; the five-card fan; `En plats över`.
- **Shape on phone (262 px demo width at 360):** row of lists 6 × 36×54 px posters (3 per side, 4 px gaps, 30 px gutter); board rutor 52×78 px, 8 px gaps (172×164 px); proposals 44×66 px; shelf at the board's right edge. Total demo height ≤ 290 px, so headline and text fit under it in a 616 px stage. Desktop: same scene, scaled (rutor 96×144).

### Step 3: the board, then the scratch (one stub, two phases)

**Phase A: the board**
- **Idea:** every film is hidden in a scratch tile that shows only the genre.
- **Headline:** `Varje film göms i en ruta`
- **Text:** `Brädet blandas, och på varje skrapruta syns bara genren. Ni vet ungefär vad ni får, men inte vilken film.`
- **Animation** (replaces the 20-tile deal):
  1. Starts with the full 6-ruta board from step 2, posters visible (rutor 70×105 px on phone, 110×165 desktop).
  2. **Cover:** foil wipes down over each poster, top to bottom, 180 ms each, 80 ms stagger, in reading order. As each finishes, its genre icon stamps on (Arrival scifi, Looper action, District 9 scifi, the two hidden films horror and comedy, Parasite thriller).
  3. **Shuffle:** two FLIP swaps of pairs (Looper↔horror, then Parasite↔scifi), 320 ms each with a slight lift shadow. Time-based once per page view, like the deal was.
  4. Caption under the board: `Bara genren syns`. A single glint sweeps the board (this replaces the deal's end glint as the one allowed sweep).

**Phase B: the scratch** (as today; copy changes only)
- **Idea:** on movie night you scratch one tile, and that's the film.
- **Headline:** `Skrapa fram kvällens film`
- **Text:** `På filmkvällen skrapar ni en ruta, eller trycker på Slumpa. Där är kvällens film, med betyg, trailer och var den går att se.`
- **Animation:** unchanged. The Looper ruta pulses, lifts and becomes the scratch card; `Skrapa med fingret`; reveal stamp `Kvällens film: Looper`; facts `Betyg 6,9` · `Längd 1 h 59 min` (verified values stay).

### Step 4: Byt om det inte känns rätt

- **Idea:** if the film doesn't suit tonight, swap it for one of your reserves.
- **Headline:** `Inte rätt film ikväll? Byt.`
- **Text:** `Byt mot en av era reserver. Filmen ni hoppade över göms i en ny ruta på brädet.`
- **Animation** (one row on phone: card in the centre, a reserve stack on the right):
  1. The revealed Looper card from step 3, with a stack of two reserve posters to its right (Big Fish on top), labelled `Reserver`.
  2. The ghost button `Byt mot reserv` under the card presses itself once (0.04–0.14).
  3. Foil re-covers Looper top to bottom (0.14–0.26), then the card shrinks into a single ruta that slides down-left and settles beside a small caption: `Tillbaka i en ny ruta` (0.26–0.40).
  4. Big Fish lifts off the reserve stack and slides into the card frame (0.40–0.56). The stamp `Kvällens film: Big Fish` lands (0.56–0.66).
- **Remove from this stub:** the score boxes and the `<small>` subhead.
- **Shape on phone:** card 100×150 px, stack 64×96 px, ruta 44×66 px. Demo height ≤ 200 px.

### Step 5: Betyg i hemlighet

- **Idea:** after the film you each rate it, and neither sees the other's score until both have rated.
- **Headline:** `Betyg i hemlighet`
- **Text:** `När filmen är slut ger ni den varsitt betyg från 1 till 10. Ni ser varandras först när båda har satt sitt.`
- **Animation:**
  1. A small Big Fish poster (56×84 px) on the left; to its right three boxes: `Du` · `Filmkompis` · `Snitt`, each showing `?` (or `–` for Snitt).
  2. Du's box flips to `8` (0.10–0.22). Under Filmkompis a status line appears: `Väntar` (0.22).
  3. Beat. Then Filmkompis flips to `9` and `Väntar` disappears (0.50–0.62).
  4. `Snitt` flips to `8,5` in foil-hi (0.70–0.82).
- **Shape on phone:** one row; boxes use the current `dr-score` sizes (34–48 px numerals). Labels in 13 px system sans; `Filmkompis` is ~70 px wide and fits.
- Last stub: it doesn't tear (as v1's step 4 today).

---

## 3. The other person

**Decision: "filmkompis".** It names the relationship, not a person. It fits a partner, a friend, a teenager and a parent alike, it's warm, it's everyday Swedish, and it's unmistakably "the person you watch films with".

Exact strings:

| Where | String |
|---|---|
| Demo labels (columns, tags, score boxes) | `Filmkompis` (no article, paired with `Du`) |
| In sentences, subject/object | `din filmkompis` |
| Plural/both | `ni`, `varsin`, `varandras` (never "den andra", "den andras") |
| Caption under hidden list | `Dold för dig` (avoids the awkward genitive "din filmkompis lista") |
| FAQ question | `Kan min filmkompis se min lista?` |

Width check, 360 px phone: step 1 columns are ~120 px wide. `FILMKOMPIS` in Big Shoulders 800 at 18 px with .08em tracking ≈ 104 px, so it fits. Step 2 row labels are 15 px, ≈ 88 px. Score labels are 13 px sans, ≈ 70 px.

Never use: `Den andra`, `Kim` or any first name, `motspelare` (it sounds like an opponent; this is a shared ritual), `partner` (excludes friends), `hen` as a label.

---

## 4. The board teaser under the hero ticket

**Decision:** replace the collage with a **miniature of the step 2–3 board: 6 equal rutor in 3×2, one of them clearly half-scratched, with a caption above that names it.** The hero promises "skrapbräde"; the teaser is that word drawn, using the same board the visitor meets two screens later.

Specification:
- **Caption** above the grid, ticket-field style (11 px system sans, 700, .22em tracked caps, cream-3): `Ert skrapbräde`.
- **Grid:** 3 columns × 2 rows, all rutor the same size, 2:3, 6 px radius, 6 px gap. Five have foil plus a genre icon (scifi, horror, comedy, thriller, drama). No numbers.
- **The scratched ruta:** position 2 (top middle), same size as the others. Poster: **Midsommar** (`7LEI8ulZzO5gy9Ww2NVCrKmHeDZ.jpg`, bright, reads at 50 px). About 60 % of the foil is removed in **three thick diagonal scratch strokes** (stroke width 26 % of tile width, round caps), not a thin S-path. Remaining foil edges get a 1 px lighter rim (the `--foil-hi` highlight used in the board's scratch canvas) so the strokes read as scraped. If the image fails, the frame shows `--ink-3`, never black on gold.
- **Motion:** none, apart from the existing arrow nudge. Reduced motion: identical.
- **Mobile (< 860 px; stub is a horizontal strip under the face):** stub is a row. Left: caption + grid, tile width `clamp(40px, 12vw, 54px)` (grid ≈ 132–174 px). Right: `Se hur det funkar ↓`, `flex: none`, 7em, vertically centred. On 360 px: inner width 284 px = grid 132 + gap 16 + CTA ~118 + slack. Remove `.stub-board .lp-tile:nth-child(n+8) { display: none }` and the 5-column rule.
- **Desktop (≥ 860 px; stub is the right-hand column):** caption, then grid with tile width `clamp(54px, 5vw, 72px)`, then the CTA below with 22 px gap, all left-aligned.
- Remove `.lp-hook` 2×2 spanning, the inline S-path mask, and tiles 7–13 from the markup.

---

## 5. Vocabulary

One word per thing, everywhere on the page (copy, demo labels, alt text, FAQ, meta).

| Concept | Use | Never on the landing |
|---|---|---|
| The board | `skrapbräde` (first mention), then `brädet` | bräda, spelplan, "av guld" |
| A tile | `ruta`, `rutor`; `skrapruta` when the scratch quality matters | bricka, kort, guld, guldet, "plats" |
| Empty place in the draw | `ledig ruta` | plats över, slot |
| Scratching | `skrapa`, `skrapa fram` | riva, avslöja |
| Random pick button | `Slumpa` (the app's button name, only as a name) | |
| The list | `topplista` (once), then `lista` | huvudval, bubblare-lista |
| The draw | `lotten`, `lott` (coin label) | slumpen, dragning, crypto |
| Reserves | `reserv`, `reserver` | bubblare |
| Tonight's film | `kvällens film` | vinnaren |
| Ratings | `betyg`, `sätta betyg` | rösta, röstat, poäng |
| The other person | `din filmkompis` / `Filmkompis` | den andra, Kim, motspelare |
| The material | not named in text. Foil stays visual. | guld/guldet as a noun for the mechanism |

App mismatch to note for a later round (out of scope here, nothing on the landing depends on it): the app says `bricka/brickor` for tiles, `bubblare` for reserves and `motspelare` for the other player. The landing deliberately uses `ruta`, `reserv` and `filmkompis` because a first-time visitor understands them without help. Aligning the app is a separate decision.

---

## 6. Close

- **Headline:** `Slipp välja film ikväll`
- **Line (open mode):** `Skapa ett bräde, skicka länken till din filmkompis och börja lägga till filmer.`
- Why: it restates the promise ("nobody has to decide") as the visitor's benefit, in their words, with no metaphor. `ikväll` stays because a board can be ready the same evening.

---

## 7. Copy deck (every changed string)

Unchanged strings are not repeated. `{…}` are template values.

### `<head>`
- Meta description: `Gör varsin hemlig topplista. Filmkväll lägger ihop dem till ett skrapbräde, och på filmkvällen skrapar ni fram filmen. Gratis, i webbläsaren.`

### Hero ticket
- Hook: `Ni gör varsin hemlig topplista. Filmkväll lägger ihop dem till ett skrapbräde. På filmkvällen skrapar ni en ruta, och ingen behöver bestämma.`
- Stub caption: `Ert skrapbräde`
- Stub CTA: `Se hur det funkar` (unchanged)

### Roll
- Step counter: `1 av 5` … `5 av 5`

Step 1
- H2: `Var för sig, i hemlighet`
- Text: `Du och din filmkompis gör varsin topplista med filmer ni vill se. Ni ser inte varandras listor.`
- Demo: `Du` · `Filmkompis` · `Dold för dig` · stamp `Klar`

Step 2
- H2: `Lika många var`
- Text: `Toppen av era listor hamnar på brädet, lika många från var och en. Har ni valt samma film blir en ruta ledig, och då föreslår ni varsin film och lotten väljer.`
- Demo: `Du` · `Filmkompis` · `Brädet · 6 rutor · 3 var` · `Båda valde` · `Ledig ruta` · `Lott` · `Reserv`
- Result line: `Parasite fick rutan. Big Fish blev reserv.`

Step 3
- H2 (phase A): `Varje film göms i en ruta`
- Text (phase A): `Brädet blandas, och på varje skrapruta syns bara genren. Ni vet ungefär vad ni får, men inte vilken film.`
- Demo caption: `Bara genren syns`
- H2 (phase B): `Skrapa fram kvällens film`
- Text (phase B): `På filmkvällen skrapar ni en ruta, eller trycker på Slumpa. Där är kvällens film, med betyg, trailer och var den går att se.`
- Demo: `Skrapa med fingret` · `Skrapa åt mig` · `Skrapa igen` · stamp `Kvällens film: Looper` · `Betyg` `6,9` · `Längd` `1 h 59 min` (unchanged)

Step 4
- H2: `Inte rätt film ikväll? Byt.`
- Text: `Byt mot en av era reserver. Filmen ni hoppade över göms i en ny ruta på brädet.`
- Demo: `Reserver` · `Byt mot reserv` · `Tillbaka i en ny ruta` · stamp `Kvällens film: Big Fish`

Step 5
- H2: `Betyg i hemlighet`
- Text: `När filmen är slut ger ni den varsitt betyg från 1 till 10. Ni ser varandras först när båda har satt sitt.`
- Demo: `Du` · `Filmkompis` · `Snitt` · `?` · `–` · `Väntar`

### FAQ (changed rows only)
- `Kan min filmkompis se min lista?` — `Nej. Era listor är hemliga. Det enda ni ser av varandras är filmer ni båda valt, och efter skrapet kan ni se vem som valde filmen.`
- `Tänk om vi inte gillar filmen?` — `Byt den mot en av era reserver. Filmen ni hoppade över göms i en ny ruta på brädet.`
- `Hur kommer vi igång?` — `En av er skapar ett bräde och skickar inbjudan som länk eller QR-kod. Din filmkompis öppnar länken och går med.`

### Final ticket
- H2: `Slipp välja film ikväll`
- Hook, open mode: `Skapa ett bräde, skicka länken till din filmkompis och börja lägga till filmer.`
- Other modes: unchanged.

---

## 8. What must change in the code

### `web/templates/landing.html`
- Hero hook: new string (no "av guld").
- Hero `.stub-board`: replace contents with caption `<span class="stub-cap">Ert skrapbräde</span>` + 6 `.lp-tile` (one `.lp-hook` with the Midsommar `<img>` and a new three-stroke mask path). Delete the old 2×2 hook markup and tiles 7–13.
- Step 1: `Den andra` → `Filmkompis`; `.dl-note` → `Dold för dig`; both `.lp-stamp` → `Klar` without `lp-lock`; counters `x av 5`; new text.
- Step 2: rebuild `.dd-scene`: two 3-card rows (`.dd-row-du`, `.dd-row-fk`), a 6-cell `.dd-board` with `.dd-cell` × 6 (cell 6 `.is-free` containing `Ledig ruta`), board caption, proposals (Big Fish left/`Du`, Parasite right/`Filmkompis`), coin, `Reserv` shelf. Delete `.dd-pot`, `.dd-count`, `.dd-slot`, the 10-card fan, `.dd-l-kim` label text `Den andra`. New H2/text/result line.
- Step 3: replace `.db-grid` (20 tiles) with a 3×2 grid of 6 `.lp-tile`, each also holding its poster `<img>` under the foil (for the cover wipe). Genre icons: scifi, action, scifi, horror, comedy, thriller. Add caption `Bara genren syns`. New phase A H2/text; phase B text.
- Step 4: becomes swap only. Remove `<small>` subhead and `.dr-scores`. Add `.da-stack` (two reserve posters, label `Reserver`), `.da-tile` (the shrunk ruta) with caption `Tillbaka i en ny ruta`, stamp `Kvällens film: Big Fish`.
- New step 5 `<article class="stub" data-step="4" aria-labelledby="st-5">` with Big Fish thumb, `.dr-scores` (`Du` / `Filmkompis` / `Snitt`) and a `.dr-wait` span `Väntar` under Filmkompis.
- FAQ: three strings. Close: H2 and open-mode hook.
- `<head>` meta description: the string lives in `internal/server/landing.go` (it also contains "skrapbräde av guld").

### `web/static/app.css` (landing section)
- `.lp-roll` height `520svh` (and the `vh` fallback `520vh`).
- Hero stub: `.stub-board` → 3 equal columns; delete `.lp-hook { grid-column: span 2; grid-row: span 2 }`; delete the `< 860px` 5-column and `nth-child(n+8)` rules; add `.stub-cap` (ticket-field style). Tile widths per §4.
- `.dl-who`: `letter-spacing: .08em` under 420 px.
- Step 2: new styles for `.dd-row-*`, `.dd-board`, `.dd-cell`, `.dd-cell.is-free` (dashed foil-lo, label inside), merge animation for the shared card; delete pot/count/slot/fan rules. Keep coin, chip, shelf, result.
- Step 3: replace the deal styles (`.db-grid` 5×4, `.is-waiting`, flight keyframes) with a 3×2 grid, foil cover wipe (`clip-path` from top, like `.da-foil`) and FLIP shuffle classes.
- Step 4: `.da-stack`, `.da-tile`, stamp; remove `.dr-scores` from step 4's layout.
- Step 5: reuse `.dr-score*`; add `.dr-wait` (13 px, cream-3, opacity driven by `--w`).
- Reduced motion / static baseline: step 2 final state = full board with `Båda valde` and Parasite in ruta 6, Big Fish on the shelf; step 3 = covered, shuffled board; step 4 = Big Fish in the card, the ruta with its caption; step 5 = all three scores shown, no `Väntar`.

### `web/static/landing.js`
- `WEIGHT = [1, 1.3, 1.6, 0.7, 0.6]`; anything keyed to `stubs.length - 1` or `s3` moves to the new last stub (index 4). Index 3 becomes a plain tearing stub with the swap phases (`--press`, `--cover`, `--out` → shrink-to-ruta, `--in`, `--stamp`).
- Step 2 phase variables per §2 (replace `--b`, the pot counter and its `textContent` writes).
- Replace `startDeal`/`dealNow` with `startCover`/`coverNow` (cover wipe + two FLIP swaps + glint), same trigger points and once-per-view rule. Keep the lift/scratch code, which now picks the shuffled Looper ruta.
- Step 5: score flips at the §2 times, plus `--w` for `Väntar` (on at 0.22, off at 0.50).
- The skip link's hold position uses the new `START[2]`/`WEIGHT[2]` (unchanged formula).

### Docs
- `DESIGN.md` Ticket section: five stubs, `520svh`, the 6-ruta board instead of the 20-tile deal, the teaser description.
- `docs/landing-ux-spec.md`: add one line at the top: "Amended by `docs/landing-ux-plan-v2.md`."
- `.impeccable/surfaces/web-templates-landing-html.md`: story beats and step count.

### Mobile checks the builder must run
- 360×640 and 390×700: every stub's demo + headline + text fits the stage without the static fallback kicking in (`MIN_FIT`). Step 2 is the tightest (≤ 290 px demo).
- `FILMKOMPIS` never wraps or truncates at 360 px.
- The teaser grid and `Se hur det funkar` sit on one row at 360 px.
- The Midsommar ruta in the teaser reads as "a poster under scraped foil" at arm's length; if not, widen the strokes, don't enlarge the tile.
