---
version: 2
slug: "web-templates-landing-html"
primary_target: "web/templates/landing.html"
related_targets: ["web/static/landing.js", "web/static/scratch.js", "web/templates/inbjudan.html", "internal/server/landing.go"]
---

# Startsidan (landing)

Scope: `GET /` for visitors who are not logged in (logged-in players go straight to their board). Visitor mode: Persuade. Audience: non-technical people who will play, usually on a phone: someone sent an invite link by a partner or friend (often arriving from `/inbjudan/{token}` via "Hur funkar Filmkväll?"), someone who heard about it and wants in, and returning players who just want to log in. Self-hosters get one footer link.
Job: understand the ritual in seconds (secret lists, equal places on the board, every film hidden under a genre, scratch tonight's film), feel "I want this for our movie nights", then take the one next step the server's sign-up mode allows: back to the invite, create an account (with a code in invite mode), or log in. No CTA may dead-end in any SIGNUP mode.
Proof on hand: the real mechanism shown with real posters (allowlisted `/landing/img/`), a real scratch the visitor does themselves, and real facts for the revealed film (TMDB). No users, counts, testimonials or app ratings exist. No Docker, compose, keys or hosting talk on the page; the build spec is `docs/landing-ux-spec.md`.

## Direction contract

THESIS: The page is a roll of gold-foil cinema tickets. Each step of the ritual is a stub you tear off along the perforation by scrolling; under it is the next stub. The peak is a scratch card you scratch yourself. Refuses the SaaS split hero (copy left, screenshot right, feature cards below) and any self-hosting pitch.

OWN-WORLD: Warm velvet black (#0d0b09), gold foil gradient as the ticket face and on everything touchable, dark stub backs (#1e1a15) with dotted ink-0 perforations, cream type, Big Shoulders display set huge, printed ticket fields (Gäller, Plats, Kostar, Beslut, Nº) as small tracked caps. Real posters only inside ticket windows and cards.

STORY: One giant ticket feeds out of the bar: what Filmkväll does for two people and the one action that gets this visitor in. Scrolling tears five stubs, one demo world throughout, the other person always "Filmkompis": (1) "Var för sig, i hemlighet": Du ranks five posters, Filmkompis's list is face down ("Dold för dig"), both get a "Klar" stamp; (2) "Lika många var": three from each list fill a 3×2 board, the shared film merges ("Båda valde") and leaves a "Ledig ruta", two proposals and the coin ("Lott") fill it, the loser goes to "Reserv"; (3) "Varje film göms i en ruta": the same board is covered in foil, shows only genres, shuffles; one ruta lifts into a card and the visitor scratches tonight's film (Looper) with finger or mouse, or presses "Skrapa åt mig" ("Skrapa fram kvällens film"); (4) "Inte rätt film ikväll? Byt.": the card re-covers into a new ruta and a reserve (Big Fish) slides in; (5) "Betyg i hemlighet": scores flip one at a time, "Väntar" until both have rated. Then a short FAQ stub, and a closing foil ticket ("Slipp välja film ikväll") repeating the same CTA. Footer: Om Filmkväll · Kör din egen (GitHub) · TMDB line. Words: ruta/rutor, skrapbräde/brädet, reserv, lotten, betyg, din filmkompis; never "guld/guldet" as a noun for the mechanism, "den andra", "Kim", "motspelare", "bubblare".

FIRST VIEWPORT: Top bar: wordmark left; Logga in (always), plus Så funkar det and, in open mode, a small foil Skapa konto at ≥720px. A gold ticket: "Skrapa fram kvällens film" at display size, a three-sentence hook, the CTA pair from the sign-up matrix (or "Tillbaka till inbjudan" with an invite token), a one-line help answer (free, no app / who to ask / who invited you), ticket fields Gäller · Plats · Kostar · Beslut, and a serial "Filmkväll · för två" printed in the corner. Perforation, then a dark stub (beside on desktop, below on phones) captioned "Ert skrapbräde": six equal foil rutor in 3×2, the top-middle one half-scratched in three thick strokes to show a poster, and "Se hur det funkar ↓". On phones the CTA buttons are full width and a sticky CTA bar takes over after the hero.

FORM: Biobiljetten, position 3 on the grounded list (dealt lead), seed key 7f336219. Signature interactions: the once-per-session ticket feed-out; the scroll-driven tear pivoting on the perforation corner; the time-based cover-and-shuffle of the six-ruta board; and the real canvas scratch shared with the app (`FKScratch`), held until revealed.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance (posters are TMDB images served through the allowlisted proxy; no other rasters ship).
