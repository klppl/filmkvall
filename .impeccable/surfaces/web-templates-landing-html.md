---
version: 1
slug: "web-templates-landing-html"
primary_target: "web/templates/landing.html"
related_targets: []
---

# Startsidan (landing)

Scope: `GET /` for visitors who are not logged in. Visitor mode: Persuade. Audience: self-hosters who found Filmkväll on GitHub or on someone's instance; secondary: existing players who just want to log in.
Job: understand the ritual in under a minute, believe it is fair and fun, then either copy the docker command / open GitHub, or log in.
Proof on hand: the real mechanism (secret lists, overlap, crypto/rand draw, genre-icon scratch tiles, blind ratings), real film posters via TMDB, real docker image and config. No users, counts or testimonials exist.

## Direction contract

THESIS: The page is a roll of gold-foil cinema tickets. Each step of the ritual is a stub you tear off along the perforation by scrolling; under it is the next stub. Refuses the dev-tool split hero (copy left, screenshot right, feature cards below).

OWN-WORLD: Warm velvet black (#0d0b09), gold foil gradient as the ticket face, dark stub backs (#1e1a15) with dotted perforations, cream type, Big Shoulders display set huge, printed ticket fields (Nº, rad, plats, license) as small tracked caps on the ticket edges. Real posters only inside ticket windows.

STORY: Visitor sees one giant ticket that says what Filmkväll is and how to run it; scrolling tears five stubs (Listorna, Lottningen, Brädet, Skrapet, Betygen), each demonstrating its mechanism with real posters; lands on the run-it-yourself stub (compose, requirements, login modes) and a final Admit Two close with GitHub and Logga in.

FIRST VIEWPORT: Top bar: wordmark left; Så funkar det, Kör själv, GitHub, Logga in right. A gold ticket ~60% wide on the left: FILMKVÄLL at display max, one-line hook, primary "Kör din egen" + copyable `docker pull ghcr.io/klppl/filmkvall`, ticket fields along the bottom edge. Perforation, then a dark first stub tilted on the right showing ten tiles (posters and foil) and "Riv av ↓".

FORM: Biobiljetten, position 3 on the grounded list (dealt lead), seed key 7f336219. Signature interaction: scroll-driven tear along the perforation (rotate + translate + clip on the stub edge), with the step's demo animating as its stub becomes the front ticket.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
