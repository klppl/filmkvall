---
name: Filmkväll
description: A private scratch-card ritual for movie night, printed as gold-foil cinema tickets in the dark.
colors:
  ink-0: "#0d0b09"
  ink-1: "#15120e"
  ink-2: "#1e1a15"
  ink-3: "#2b251e"
  ink-4: "#3d352b"
  cream: "#f1e8d8"
  cream-2: "#bfb29d"
  cream-3: "#998c79"
  foil-hi: "#f6e2a8"
  foil: "#d6b062"
  foil-lo: "#8d6c33"
  foil-ink: "#241a0a"
  ticket-ink: "#1a140c"
  ember: "#e0553a"
  sage: "#9fbf8f"
typography:
  display:
    fontFamily: "Big Shoulders, Avenir Next Condensed, Arial Narrow, sans-serif"
    fontSize: "clamp(64px, 11.5vw, 96px)"
    fontWeight: 900
    lineHeight: 0.84
    letterSpacing: "-0.01em"
  headline:
    fontFamily: "Big Shoulders, Avenir Next Condensed, Arial Narrow, sans-serif"
    fontSize: "clamp(44px, 13vw, 88px)"
    fontWeight: 800
    lineHeight: 0.86
    letterSpacing: "-0.005em"
  title:
    fontFamily: "Big Shoulders, Avenir Next Condensed, Arial Narrow, sans-serif"
    fontSize: "clamp(26px, 6vw, 34px)"
    fontWeight: 750
    lineHeight: 0.95
    letterSpacing: "0.02em"
  body:
    fontFamily: "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Roboto, sans-serif"
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.5
  lede:
    fontFamily: "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Roboto, sans-serif"
    fontSize: "17px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Big Shoulders, Avenir Next Condensed, Arial Narrow, sans-serif"
    fontSize: "17px"
    fontWeight: 800
    lineHeight: 1
    letterSpacing: "0.12em"
  ticket-field:
    fontFamily: "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Roboto, sans-serif"
    fontSize: "11px"
    fontWeight: 700
    lineHeight: 1
    letterSpacing: "0.22em"
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.65
rounded:
  s: "6px"
  m: "12px"
  l: "20px"
  ticket: "26px"
  pill: "999px"
spacing:
  tight: "6px"
  sm: "10px"
  md: "16px"
  gutter: "18px"
  lg: "22px"
  xl: "28px"
components:
  button-foil:
    backgroundColor: "{colors.foil}"
    textColor: "{colors.foil-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    padding: "0 22px"
    height: "48px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.cream}"
    rounded: "{rounded.pill}"
    padding: "0 18px"
    height: "44px"
  button-ghost-hover:
    textColor: "{colors.foil-hi}"
  button-on-ticket:
    backgroundColor: "{colors.ink-1}"
    textColor: "{colors.foil-hi}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    padding: "0 28px"
    height: "52px"
  input:
    backgroundColor: "{colors.ink-1}"
    textColor: "{colors.cream}"
    rounded: "{rounded.m}"
    padding: "14px 16px"
    height: "52px"
  chip:
    backgroundColor: "transparent"
    textColor: "{colors.cream-2}"
    rounded: "{rounded.pill}"
    padding: "4px 10px"
  chip-foil:
    backgroundColor: "{colors.foil}"
    textColor: "{colors.foil-ink}"
    rounded: "{rounded.pill}"
    padding: "4px 10px"
  card:
    backgroundColor: "{colors.ink-1}"
    textColor: "{colors.cream}"
    rounded: "{rounded.l}"
    padding: "18px"
  ticket-face:
    backgroundColor: "{colors.foil}"
    textColor: "{colors.ticket-ink}"
    rounded: "{rounded.ticket}"
    padding: "64px"
  ticket-stub:
    backgroundColor: "{colors.ink-2}"
    textColor: "{colors.cream}"
    rounded: "{rounded.ticket}"
    padding: "36px"
  scratch-tile:
    backgroundColor: "{colors.foil}"
    textColor: "{colors.foil-ink}"
    rounded: "7px"
---

# Design System: Filmkväll

## Overview

**Creative North Star: "The Scratch Ticket in the Cinema Dark"**

Filmkväll is a cinema with the house lights down. The ground is warm velvet black, the type is cream like the print on an old programme, and gold foil appears only where something can be scratched, pressed or torn off: the primary button, the hidden board tiles, the selected chip, the ticket face. Everything else stays dark and quiet so the foil reads as a physical object you can act on.

The public landing page extends the same world into a roll of cinema tickets: a foil ticket face joined to a dark stub along a dotted perforation, punched half-circle notches at the tear line, and small printed ticket fields (Gäller, Plats, Kostar, Nº) along the edges. Inside the app, the same materials stay smaller and more functional: velvet cards, pill buttons, a board of foil tiles carrying genre icons drawn for Filmkväll, and a canvas scratch reveal.

The voice is lagom: playful and tactile, never loud. Display type is huge, condensed and uppercase. Body copy is a plain system sans in cream-grey. Density is phone-first and generous; the app is built for a sofa at night.

**Key Characteristics:**
- Warm velvet blacks (five ink steps) as the only surfaces; no light mode.
- Gold foil is a material, not a colour: always the diagonal foil gradient, always meaning "touch this".
- Big Shoulders, uppercase, very tight leading, for every headline, number and button label.
- Cream text in three steps; ember and sage are sparse status signals.
- Ticket anatomy (face, perforation, notch, stub, printed fields) is the signature form language.
- Real film posters only, always in 2:3 frames.

## Colors

A warm, near-monochrome dark palette where gold foil carries all emphasis and two small status hues do the rest.

### Primary
- **Gold Foil** (#d6b062): the base of the foil gradient (`linear-gradient(135deg, #8d6c33 0%, #e9cd86 22%, #f8e7b5 34%, #c9a254 52%, #f1d998 70%, #9a7639 100%)`). Used as the gradient on primary buttons, hidden scratch tiles, selected chips and scores, progress bars and the landing ticket face; as a flat colour for links, active row numbers, slot numbers and the wordmark stroke.
- **Foil Highlight** (#f6e2a8): focus rings, active tab labels, hover text, highlighted values on dark ground (chosen film, stats, run-field values).
- **Foil Shadow** (#8d6c33): the dark end of the foil; card hover borders, perforation dots on dark tickets.
- **Foil Ink** (#241a0a): text printed on foil inside the app (buttons, chips, selected scores).
- **Ticket Ink** (#1a140c): text printed on the landing ticket face and spine; slightly deeper than Foil Ink.

### Secondary
- **Ember** (#e0553a): sparing. Locks, rejections, destructive actions, errors and the strike-through on a swapped film. Usually at reduced alpha for borders and fills (`rgba(224,85,58,.35)`), with pale ember text (#f1a48f, #f6b8a6).

### Tertiary
- **Sage** (#9fbf8f): confirmations only. Copied, saved, quota met, film seen, a film both people chose.

### Neutral
- **Velvet Black** (#0d0b09, ink-0): the page. Also the colour of perforation dots and notches, because they are holes through to the page.
- **Raised Velvet** (#15120e, ink-1): rows, inputs, notes, cards, the sheet.
- **Card Velvet** (#1e1a15, ink-2): stubs, hovered/dragged rows, rating boxes, thumbnail placeholders.
- **Hairline** (#2b251e, ink-3): 1px borders and dividers; empty poster frames.
- **Strong Hairline** (#3d352b, ink-4): ghost-button and chip borders, sheet edge, ticket stub border, dashed empty slots.
- **Cream** (#f1e8d8): primary text and headings.
- **Cream Grey** (#bfb29d, cream-2): secondary text, ledes, body copy on stubs.
- **Cream Dim** (#998c79, cream-3): tertiary text, hints, metadata. Holds at least 4.5:1 on ink-0 and ink-1; do not go dimmer for text.

### Named Rules
**The Foil Means Touch Rule.** The foil gradient appears only on things that can be pressed, scratched, selected or torn, plus the ticket face that frames the landing's primary action. Decorative foil on inert content is off-system.

**The Holes Are Page Rule.** Perforations, notches and punched dots are drawn in ink-0, never in a lighter ink, so they read as holes through the ticket to the page behind.

**The Warm Black Rule.** Every dark is warm (brown-black). No neutral greys, no pure #000 surfaces, no cool tints.

## Typography

**Display Font:** Big Shoulders (variable, 100 to 900, self-hosted), with Avenir Next Condensed and Arial Narrow as fallbacks
**Body Font:** the system UI sans stack (ui-sans-serif, -apple-system, Segoe UI, Roboto)
**Label/Mono Font:** ui-monospace, SFMono-Regular, Menlo, for docker commands, compose files and secret links

**Character:** A tall, condensed, poster-weight display face set uppercase and nearly solid, against a neutral system sans that stays out of the way. The display face does all the shouting; the body face only explains.

### Hierarchy
- **Display** (900, clamp(64px, 11.5vw, 96px), 0.84): the landing ticket title and stub headlines (stubs use clamp(40px, 5.6vw, 84px), 0.9; the run ticket clamp(48px, 7vw, 96px), 0.86). Needs `padding-top: .12em` so tight leading does not clip accents (Å, Ä, Ö).
- **Headline** (800 to 850, clamp(44px, 13vw, 88px), 0.82 to 0.9): app page titles, board title, auth titles, film detail titles, the scratch reveal.
- **Title** (750, clamp(26px, 6vw, 34px), 0.95, 0.02em): section headings; h3 at 700, 20px, 1.05.
- **Body** (400, 16px, 1.5): app copy. Ledes at 17px in cream-2, max 46ch; landing stub copy 16 to 19px at 1.6, max 42ch.
- **Label** (800, 17px, 0.12em, uppercase, display face): button labels, stub calls to action, ticket field values (20px, 0.06em).
- **Ticket field** (700, 11px, 0.22em, uppercase, system sans): the printed captions on a ticket edge (dt), paired with a display-face value (dd) beneath. Table headers and fieldset legends use the same small tracked caps at 11 to 12px.
- **Numerals** (display face, tabular-nums): rank numbers, progress counts (850, 56px), ratings (850, 26 to 72px), scores.

### Named Rules
**The Uppercase Display Rule.** Every Big Shoulders setting is uppercase. Sentence-case display text is off-system.

**The Numbers Are Display Rule.** Counts, ranks, ratings and scores are always the display face with tabular figures, never the body sans.

## Layout

Mobile first, built for a phone (~390px) on a sofa. App pages sit in a centred column (max 1120px) with an 18px side gutter and 24px top padding; signed-in pages add a fixed bottom tab bar (64px plus safe area) and a sticky translucent top bar. Forms and auth live in a 420px column; settings and board creation in 480 to 720px. Two-column layouts open at 700, 760 and 900px (list builder: search sticky on the left from 900px).

The board is a flex-wrapped grid of 2:3 tiles, 5 columns with a 7px gap on phones and 10 columns with a 9px gap from 900px; flex rather than grid so a partial last row centres.

The landing uses a wider measure (`min(1240px, 100vw - 40px)`), a 72px bar, a first-viewport ticket at full small-viewport height (`100svh` minus the bar), and, for the ticket roll, a sticky `100svh` stage over a `520svh` scroll track. Below 860px the hero and closing tickets stack vertically with a horizontal perforation; the roll keeps its narrow left spine and vertical tear. The roll's baseline is a document-flow stack; the sticky track is switched on by script only once it is initialised and every stub fits the stage.

Spacing is an observed rhythm rather than a scale: 6 and 10px inside rows and chips, 12 to 16px between controls, 18px gutters and card padding, 22 to 28px between groups, 34px between page sections. Landing spacing is fluid with clamp().

## Elevation & Depth

Depth is mostly tonal: surfaces step up from ink-0 to ink-2 with 1px warm hairlines (ink-3, ink-4). Shadows are soft, dark and directional (deep negative spread, pushed downward), used for things that physically lift: a dragged row, a poster, the scratch card, the sheet, the landing tickets. The page itself carries two faint radial glows (foil at the top, ember at the bottom right), fixed to the viewport, like light spill in a cinema.

### Shadow Vocabulary
- **Foil lift** (`box-shadow: 0 1px 0 rgba(255,255,255,.35) inset, 0 6px 18px -8px rgba(214,176,98,.6)`): primary foil buttons; a top sheen plus a warm gold under-glow.
- **Lifted object** (`box-shadow: 0 18px 40px -12px rgba(0,0,0,.8)`): dragged rows, posters (`0 16px 40px -12px rgba(0,0,0,.9)`).
- **Deep card** (`box-shadow: 0 30px 60px -20px rgba(0,0,0,.95)`): the scratch card and board frame.
- **Sheet** (`box-shadow: 0 -30px 80px -20px rgba(0,0,0,.9)`): bottom sheet rising from the tab bar.
- **Ticket drop** (`filter: drop-shadow(0 30px 40px rgba(0,0,0,.55))`): landing tickets, applied as a filter so it follows the masked notch silhouette.
- **Picked glow** (`box-shadow: 0 0 0 3px #f1e8d8, 0 0 32px 6px rgba(246,226,168,.55)`): the tile the draw lands on.
- **Focus ring** (`outline: 2px solid #f6e2a8; outline-offset: 3px`): every focusable element; inputs use a foil border plus `0 0 0 4px rgba(214,176,98,.16)`.

### Named Rules
**The Shadows Fall Down Rule.** Shadows are always dark, warm-transparent and offset downward with negative spread. No hard offset shadows, no coloured shadows except the foil glow on foil itself.

## Shapes

Soft, ticket-like geometry. Three radii do most of the work: 6px for thumbnails and small boxes, 12px for rows, inputs and notes, 20px for cards, sheets and the scratch card. Buttons, chips and toggles are full pills (999px). Board tiles use 7px; landing tickets 26px (22px stacked on small screens). Posters are always 2:3.

The signature silhouette is the ticket: a face and a stub joined at a dotted perforation (4px dotted ink-0), with 18px half-circle notches punched at the top and bottom of the tear line via CSS masks. Stubs hang slightly rotated (2 to 3.5 degrees) from one corner as if partly torn. A thin inset rule (1.5px, ink at 28% alpha) frames the printed area of a foil face. Dashed borders mean "empty, waiting to be filled" (empty slots, empty states).

## Components

### Buttons
Tactile and confident: thick pills with condensed uppercase labels.
- **Shape:** full pill (999px), minimum height 48px (44px for ghost).
- **Foil (primary):** foil gradient at 200% width, Foil Ink label, display face 800 at 17px with 0.12em tracking, padding 0 22px, foil-lift shadow.
- **Hover / Active:** the gradient slides (background-position 0 to 100% over .5s, ease-out) so the foil catches light; active nudges down 1px and scales to .99. Disabled drops to 35% opacity with no shadow.
- **Ghost:** transparent with an ink-4 border and cream label; hover turns the border foil and the label foil-hi. Danger ghost uses an ember border and pale ember label.
- **Quiet:** borderless 14px system sans in cream-3, for low-stakes actions (log out, small toggles).
- **On-ticket (landing):** a dark pill (ink-1) with foil-hi label, 52px tall, sitting on the foil face; lifts 2px on hover. On dark tickets it inverts to a foil pill.

### Chips
- **Style:** pill, 12px bold uppercase with 0.06em tracking, ink-4 border, cream-2 text.
- **State:** selected or featured chips fill with the foil gradient and Foil Ink text; ember and sage variants carry status. Genre filter chips are 36px tall and fill with foil when checked.

### Cards / Containers
- **Corner Style:** 20px for board cards and seen items; 12px for rows, notes, rating boxes.
- **Background:** ink-1, stepping to ink-2 for nested or active surfaces.
- **Shadow Strategy:** flat at rest; see Elevation for lifted states.
- **Border:** 1px ink-3; hover shifts to foil-lo.
- **Internal Padding:** 12 to 18px.

### Inputs / Fields
- **Style:** ink-1 fill, 1px ink-3 stroke, 12px radius, 52px tall, 17px system sans in cream, cream-3 placeholder. Labels above at 13px semibold cream-2.
- **Focus:** border turns foil with a soft 4px foil halo (16% alpha); no default outline.
- **Error / Disabled:** errors appear as an ember-tinted alert block below the form.

### Navigation
- **Top bar:** sticky, 86% velvet black with 10px backdrop blur and an ink-3 bottom hairline. Wordmark left: a stroked foil ticket glyph plus FILMKVÄLL in display 800, 21px, 0.12em.
- **Tab bar:** fixed bottom, 64px plus safe area, translucent ink with blur. Tabs are an icon (24px, 1.6 stroke) over an 11px label in cream-3; active turns foil-hi with a foil icon stroke.
- **Landing bar:** 72px, wordmark left; right: Så funkar det (cream-2 text link), Logga in (outlined pill in foil-hi) and, when sign-up is open, a small foil Skapa konto pill. Below 720px (a 720px screen still shows them) only Logga in remains.

### Scratch Tile (signature)
A 2:3 tile with a 7px radius. Hidden: foil gradient at 220% plus a fine diagonal hatch overlay and an inner highlight, a small display-face number top left in dark ink, and a genre icon from Filmkväll's own 24px stroked set centred at 52% width in dark brown. Revealed: the real poster fills the tile; the number turns cream with a text shadow; a sage dot marks a seen film. The scratch dialog scratches a canvas foil layer away, then the foil blurs off and a light glint sweeps across.

### Ticket (signature, landing)
A foil face (Ticket Ink text, inset printed rule) joined by a dotted ink-0 perforation to a dark ink-2 stub hung at a slight angle. Notches are punched where they meet. Printed ticket fields pair an 11px tracked caption with a 20px display value; a serial line ("Filmkväll · för två") sits in the face's corner as a printed field, never as an eyebrow above the headline. On phones the stub hangs below the face and the perforation runs horizontally. The hero stub carries the teaser "Ert skrapbräde": a ticket-field caption over a 3×2 grid of equal 2:3 rutor (54–72px wide beside the face, 40–54px in the phone strip, where grid and "Se hur det funkar ↓" share one row). Five rutor are foil with a genre icon; the top-middle one shows a poster (Midsommar) through three thick diagonal scratch strokes (26% of the tile width, round caps) with a 1px foil-hi rim on the remaining foil. No motion beyond the arrow nudge.

- **Feed-out (once per session):** on first load the hero ticket feeds down out of the bar like a ticket machine: 560ms, translateY(-30%) to rest under a moving clip, a slight overshoot; the perforation punches in along its length; then the stub drops into its hang with a small swing that settles.
- **The roll:** five stubs (weights 1 · 1.3 · 1.6 · 0.7 · 0.6) on a sticky stage over a `520svh` track (`svh`, native scrolling, no snap). Scroll sets each stub's `--q` (demo progress) and `--t` (tear), plus named phase variables per demo; sizes are cached and only changed values are written. The tear pivots on the stub's top corner at the perforation, falls away on an accelerating curve with a growing shadow and a slight scale toward the viewer, and three dots along the perforation fray as it starts. Only the front stub is interactive (the others are `inert`); when a focused stub tears, focus moves to the new front stub. A "Hoppa till skrapet" link, visible on focus at the start of the roll, scrolls to the held scratch and focuses its button. Beside it, "Visa alla steg" (also visible only on focus) switches to the linear stack for the rest of the visit and focuses the first heading, so sequential reading reaches every step. The peak's `aria-labelledby` follows the visible heading. On short screens the fit scales only artwork (a demo, or the peak's board-and-card stage), never text or the scratch controls (44px targets); phones under 620px tall also get shorter artwork and tighter stub type.
- **Demos:** one demo world runs through all five steps, and the other person is always "Filmkompis" (never a name). (1) Posters drop into Du's list and one row drags up the ranking; Filmkompis's list arrives as face-down cards with a lock ("Dold för dig"), and a foil "Klar" stamp lands on each column (no lock in the stamp: the lock means hidden), time-based once the list is done: Du first, Filmkompis 300ms later. (2) "Lika många var": the top three of each list fly into a dashed 3×2 board (caption "Brädet · 6 rutor · 3 var"); Filmkompis's shared card flips mid-flight onto Du's Arrival (sage ring, "Båda valde"), the empty ruta brightens to foil-lo as "Ledig ruta", two proposals rise, each with its owner ("Du", "Filmkompis") printed under it, the flat foil coin (`scaleX`, never mirrored text) spins, the winner drops into the ruta and the loser greys onto a "Reserv" shelf. (4) The revealed card re-covers in foil, shrinks back into a ruta ("Tillbaka i en ny ruta"), and the top reserve slides in under a "Kvällens film" stamp. (5) Three score boxes (Du · Filmkompis · Snitt) flip one by one, with "Väntar" under Filmkompis until both have rated.
- **The peak:** the six-ruta board from step 2 appears with its posters showing (hidden films face down), then foil wipes down over each ruta in reading order (180ms each, 80ms stagger, `clip-path` from the top) and its genre icon stamps on; two FLIP swaps of pairs (320ms, slight lift shadow) shuffle the board, and one board-wide glint ends it ("Bara genren syns"). Time-based, once per page view. Only a deliberate fling past the scratch hold (or the skip link) completes it at once; ordinary scrolling waits for it, and the headline switch and lift start once it is done. One tile pulses, lifts (FLIP from its cell) and becomes the scratch card, which is the same canvas foil as the app's scratch dialog (`scratch.js`). At 55% cleared the foil blurs off in 300ms, a glint sweeps, and a foil stamp ("Kvällens film: Looper") lands 1.15 → 1 with a shadow thump; real facts follow as ticket fields. Foil dust (≤30 particles, 400ms) falls from the stroke. The lift waits for the shuffle to finish (a fast skip shows the covered, shuffled board at once). The stub will not tear until the card is revealed: scrolling past the hold scratches it along an S-path. "Skrapa åt mig" and "Skrapa igen" are real buttons; a live region announces the film.
- **Restraint:** glints only at the end of the board's shuffle, the reveal, and button hovers. No ambient shimmer loops; the stub arrow nudges three times and stops.
- **Baseline stack:** without script, with reduced motion (also when it is switched on mid-visit), and on screens where a stub would not fit (short or zoomed), the stubs stack in document flow, fully shown, each demo in its final state and both step 3 texts visible. With script the card stays scratchable (instant reveal under reduced motion); without canvas support it shows a static foil face and the button reveals the film. Final states: step 2 the full board with "Båda valde", Parasite in the last ruta and Big Fish on the shelf; step 3 the whole covered board, with the scratch card on its own row below it (without script the rutor name their genre in text); step 4 Big Fish in the card and the ruta with its caption; step 5 all three scores, no "Väntar". Reduced motion also drops the feed-out, cover and shuffle, glints, dust and vibration.

### Sticky CTA bar (landing, phones)
Fixed 64px plus safe area, ink-0 at 92% with 12px blur and an ink-3 hairline. A foil pill (primary) and a ghost pill (Logga in). Appears after the hero leaves; hidden during the scratch stub and while the closing ticket is in view.

## Do's and Don'ts

### Do:
- **Do** reserve the foil gradient for pressable, scratchable, selectable or tearable things (The Foil Means Touch Rule).
- **Do** set every headline, number and button label in Big Shoulders, uppercase, with leading under 1 and `padding-top` of about .12em so Swedish accents are not clipped.
- **Do** keep surfaces on the ink-0 to ink-4 steps with 1px warm hairlines; step tone before adding shadow.
- **Do** show films as real posters in 2:3 frames, with a dark ink-3 frame left when an image fails.
- **Do** draw perforations and notches in ink-0 so they read as holes (The Holes Are Page Rule).
- **Do** keep ember for locks, rejections and errors and sage for confirmations; neither is decoration.
- **Do** give every motion a reduced-motion fallback that shows the final state.

### Don't:
- **Don't** introduce a light theme, neutral greys, cool tints or pure black surfaces.
- **Don't** use flat gold as a fill for large areas; foil is always the gradient.
- **Don't** set display text in sentence case, or set the body sans in uppercase outside small (11 to 13px), widely tracked captions such as ticket fields, chips, dividers and table headers.
- **Don't** add new icon styles; extend the existing 24px stroked genre set (1.5 to 1.8 stroke, round caps) instead of glyphs or third-party icon fonts.
- **Don't** use hard offset shadows or coloured shadows other than the foil glow.
- **Don't** let cream-3 text get any dimmer; it is the floor for readable text on ink-0 and ink-1.
