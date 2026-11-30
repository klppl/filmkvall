# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users
- **Primary (landing page):** non-technical people who will actually play: someone invited by a partner or friend (often via a link or QR code on their phone), or someone who heard about it and wants to try it on an instance. They need to understand the ritual in seconds, feel "I want this for our movie nights", and know exactly what to do next (create an account, accept an invite, or log in). No jargon: no Docker, TMDB keys, SQLite or self-hosting talk on the main page.
- **Returning players:** want to log in quickly.
- **Self-hosters (secondary):** find the GitHub link in the footer; the README covers running it.

## Product Purpose
Ends the "40 minutes of scrolling" problem on movie night. Each person secretly ranks films they want to see; the app reconciles two lists into a scratch board (default 50 films); on movie night you scratch a tile and that's the film. Success: a decision in seconds that both people trust, because every film on the board was wanted by at least one of them.

## Positioning
A private, self-hosted scratch-card ritual for two, not a recommendation engine or a shared watchlist. Secret lists, a fair crypto/rand draw for contested slots, and a physical-feeling scratch reveal; no one has to decide, and no algorithm picks for you.

## Operating Context
- Movie night at home, often on a phone on the sofa; lists are built over days or weeks.
- Runs as a single Go binary / Docker image (`ghcr.io/klppl/filmkvall`), SQLite in a volume, behind a reverse proxy or tunnel. Needs a TMDB key; MDBList optional.
- Login modes via env: password, personal secret link, or email magic link (Resend). Sign-up: invite codes, open, or closed. Optional separate admin.

## Capabilities and Constraints
- Phases per board: collect (private ranked lists, top half = main picks, rest = reserves, "reserver") → reconcile (shared films go straight in; contested slots drawn) → board (scratch tiles showing only a genre icon) → swap a scratched film for a bubblare → seen films with blind 1–10 ratings.
- Multiple boards; each two-person, joined via invite link/QR. Board creator sets size (even 10–100), optional genre lock and per-genre minimums.
- Film data and posters from TMDB; Swedish streaming providers via JustWatch (through TMDB); ratings via MDBList.
- UI language is Swedish. Licensed under the Lagom License.

## Brand Commitments
- Name: Filmkväll. Swedish copy throughout the app.
- Established look in code: dark ground, gold scratch-card foil, Big Shoulders display face, genre icon set drawn for Filmkväll. The user asked to keep and elevate this world.

## Evidence on Hand
- Real screenshots in `docs/screenshots/` (from a demo with real TMDB films).
- Real film posters may be shown on the landing page via TMDB (user's choice); TMDB attribution lives on `/om`.
- No users, testimonials, install counts or press exist; do not invent any.

## Product Principles
1. Nobody has to decide; the ritual decides fairly.
2. Secrecy until reveal: nothing about the other person's list leaks.
3. Every film on the board was wanted by someone in the room.
4. Small, private, self-hosted; no tracking, no accounts elsewhere.
5. Lagom: playful, not loud.

## Accessibility & Inclusion
Works on phones (~390px) and desktop; respects reduced motion; keyboard-usable scratch alternative ("Skrapa fram allt direkt").

## Vocabulary

One word set across the landing page and the app: skrapbräde/brädet, ruta/rutor (scratch tiles), reserv/reserver (never "bubblare"), filmkompis for the other player (never "motspelare", "den andra" or a made-up name), lotten for the draw, betyg for ratings. Internal identifiers (URLs, tables, code names) may keep older names.
