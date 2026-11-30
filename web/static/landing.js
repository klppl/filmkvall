// Startsidan: the ticket roll. Without this script (or with reduced motion,
// or when a stub would not fit the screen) the roll is a plain stack in
// document flow. When the roll runs, scrolling sets each stub's --q (its
// demo, 0..1) and --t (the tear, 0..1) plus a few named phases. Step 3 is
// the peak: the six-ruta board from step 2 is covered and shuffled (time
// based), one ruta lifts into a scratch card, and a real scratch
// (FKScratch, shared with the board) with "Skrapa åt mig" as the keyboard
// route.
(function () {
  "use strict";

  const lp = document.querySelector(".lp");
  if (!lp) return;
  const reduceMQ = window.matchMedia("(prefers-reduced-motion: reduce)");
  const reduce = () => reduceMQ.matches;
  const clamp = (v) => Math.min(1, Math.max(0, v));
  const ramp = (v, a, b) => clamp((v - a) / (b - a));
  const ease = (x) => (x < 0.5 ? 2 * x * x : 1 - Math.pow(-2 * x + 2, 2) / 2);
  const bump = (x) => Math.sin(clamp(x) * Math.PI);

  // Custom properties are written only when their value changes, and every
  // element written to is remembered so the static stack can clear them.
  const written = new Map(); // element -> {prop: value}
  function set(el, k, v) {
    const s = typeof v === "number" ? v.toFixed(3) : v;
    let m = written.get(el);
    if (!m) { m = {}; written.set(el, m); }
    if (m[k] === s) return;
    m[k] = s;
    el.style.setProperty(k, s);
  }
  function clearWritten() {
    written.forEach((m, el) => Object.keys(m).forEach((k) => el.style.removeProperty(k)));
    written.clear();
  }

  // Genre icons on the foil tiles.
  document.querySelectorAll(".lp-tile[data-icon]").forEach((el) => {
    if (window.genreSVG) el.appendChild(window.genreSVG(el.dataset.icon));
  });

  // A poster that fails (also before this script ran) leaves its dark frame
  // and any title next to it.
  lp.querySelectorAll("img").forEach((img) => {
    const hide = () => { img.style.visibility = "hidden"; };
    if (img.complete && !img.naturalWidth && img.getAttribute("src")) hide();
    else img.addEventListener("error", hide, { once: true });
  });

  const roll = lp.querySelector(".lp-roll");
  const stubs = roll ? [...roll.querySelectorAll(".stub")] : [];
  if (!roll || stubs.length !== 5) return;

  // Each stub's share of the roll; the peak gets the extra hold.
  const WEIGHT = [1, 1.3, 1.6, 0.7, 0.6];
  const START = WEIGHT.map((_, i) => WEIGHT.slice(0, i).reduce((a, b) => a + b, 0));
  const TOTAL = WEIGHT.reduce((a, b) => a + b, 0);
  const DEMO = 0.7; // share of a plain stub spent on its demo before the tear

  // ---- Step 3: cover, shuffle, lift, scratch ----
  const peak = stubs[2];
  const demo = peak.querySelector(".demo-board");
  const grid = demo.querySelector(".db-grid");
  const pick = grid.querySelector(".db-pick");
  const tiles = [...grid.querySelectorAll(".db-tile")];
  const at0 = (n) => tiles.find((el) => el.dataset.o0 === String(n));
  const cap = demo.querySelector(".db-cap");
  const stage = demo.querySelector(".db-stage");
  const card = demo.querySelector(".ds-card");
  const canvas = card.querySelector("canvas");
  const ui = demo.querySelector(".ds-ui");
  const autoBtn = demo.querySelector(".ds-auto");
  const again = demo.querySelector(".ds-again");
  const live = demo.querySelector(".ds-live");
  const hint = demo.querySelector(".ds-hint");
  let cover = 0; // 0 board as step 2 left it, 1 covering, 2 covered and shuffled
  let coverAnims = [], coverTimers = [];
  let autoArmed = true, dust = 0;

  // The markup is the final, shuffled board; before the cover the rutor sit
  // in step 2's order (data-o0) with their posters showing.
  function preCover() {
    tiles.forEach((el) => { el.style.order = el.dataset.o0; });
    grid.classList.add("is-waiting");
  }
  function coverNow() { // the covered, shuffled board at once (fast skip, reduced motion)
    coverAnims.forEach((a) => a.cancel());
    coverTimers.forEach(clearTimeout);
    coverAnims = [];
    coverTimers = [];
    tiles.forEach((el) => { el.style.order = ""; el.classList.remove("is-moving"); });
    grid.classList.remove("is-waiting", "is-glint");
    cover = 2;
    measureCard();
  }
  // FLIP: swap two rutor in the grid order, then fly each from its old spot.
  function swap(a, b) {
    const from = new Map([a, b].map((el) => [el, [el.offsetLeft, el.offsetTop]]));
    const o = a.style.order;
    a.style.order = b.style.order;
    b.style.order = o;
    from.forEach(([x, y], el) => {
      const dx = x - el.offsetLeft, dy = y - el.offsetTop;
      el.classList.add("is-moving");
      const anim = el.animate([
        { transform: `translate(${dx}px, ${dy}px)` },
        { transform: `translate(${dx / 2}px, ${dy / 2 - 8}px) scale(1.08)`, boxShadow: "0 22px 26px -10px rgba(0,0,0,.95)", offset: 0.5 },
        { transform: "none" },
      ], { duration: 320, easing: "cubic-bezier(.45,0,.25,1)" });
      coverAnims.push(anim);
      anim.onfinish = () => el.classList.remove("is-moving");
    });
  }
  function startCover() {
    if (cover) return;
    if (reduce() || !grid.animate) { coverNow(); return; }
    cover = 1;
    const later = (ms, fn) => coverTimers.push(setTimeout(fn, ms));
    const reading = [...tiles].sort((a, b) => a.dataset.o0 - b.dataset.o0);
    // A beat with the posters showing, then the foil wipes down over each.
    later(250, () => {
      grid.classList.remove("is-waiting");
      reading.forEach((el, j) => {
        coverAnims.push(el.querySelector(".db-foil").animate(
          [{ clipPath: "inset(0 0 100% 0)" }, { clipPath: "inset(0 0 0% 0)" }],
          { duration: 180, delay: j * 80, easing: "cubic-bezier(.3,.7,.4,1)", fill: "backwards" }));
        const ic = el.querySelector(":scope > svg");
        if (ic) coverAnims.push(ic.animate(
          [{ opacity: 0, transform: "scale(1.35)" }, { opacity: 1, transform: "none" }],
          { duration: 160, delay: j * 80 + 170, easing: "cubic-bezier(.3,1.4,.5,1)", fill: "backwards" }));
      });
      coverAnims.push(cap.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 300, delay: 600, fill: "backwards" }));
    });
    later(1150, () => swap(pick, at0(4)));
    later(1530, () => swap(at0(6), at0(3)));
    later(1900, () => {
      if (cover !== 1) return;
      cover = 2;
      coverAnims = [];
      coverTimers = [];
      measureCard();
      grid.classList.add("is-glint");
      setTimeout(() => grid.classList.remove("is-glint"), 1000);
      schedule();
    });
  }

  // Where the picked tile sits relative to the card's own place: the card
  // starts there, at tile size, and grows into the centre (FLIP).
  // Layout offsets (unaffected by the fit scale) summed up to the stage.
  function offsetIn(el, root) {
    let x = 0, y = 0;
    for (let n = el; n && n !== root; n = n.offsetParent) { x += n.offsetLeft; y += n.offsetTop; }
    return [x, y];
  }
  function measureCard() {
    if (!card.offsetWidth) return;
    const [px, py] = offsetIn(pick, stage), [kx, ky] = offsetIn(card, stage);
    const tx = px + pick.offsetWidth / 2, ty = py + pick.offsetHeight / 2;
    const cx = kx + card.offsetWidth / 2, cy = ky + card.offsetHeight / 2;
    set(demo, "--fx", (tx - cx).toFixed(1) + "px");
    set(demo, "--fy", (ty - cy).toFixed(1) + "px");
    set(demo, "--fs", pick.offsetWidth / card.offsetWidth);
  }

  function spawnDust(x, y) {
    if (reduce() || dust >= 30 || !card.animate) return;
    for (let k = 0; k < 2 && dust < 30; k++) {
      const d = document.createElement("i");
      d.className = "ds-dust";
      card.appendChild(d);
      dust++;
      const dx = (Math.random() - 0.5) * 26, dy = 18 + Math.random() * 26, r = Math.random() * 180;
      const a = d.animate([
        { transform: `translate(${x}px, ${y}px) rotate(0)`, opacity: 1 },
        { transform: `translate(${x + dx}px, ${y + dy}px) rotate(${r}deg) scale(.4)`, opacity: 0 },
      ], { duration: 400, easing: "cubic-bezier(.55,0,.9,.45)" });
      a.onfinish = a.oncancel = () => { d.remove(); dust--; };
    }
  }

  const scratcher = window.FKScratch ? window.FKScratch.create(canvas, {
    icon: pick.dataset.icon, n: 8,
    brush: (W, dpr) => 68 * dpr,
    soft: 8,
    buzz: () => (reduce() ? null : { ms: 8, every: 120 }),
    onStroke: spawnDust,
    onDone: reveal,
  }) : null;
  if (!scratcher) {
    // No canvas: the card shows its foil face as a static picture and the
    // button reveals the film.
    canvas.remove();
    card.classList.add("is-static");
    hint.textContent = "Tryck på knappen för att skrapa";
  }
  autoBtn.hidden = false;

  function reveal() {
    const hadFocus = document.activeElement === autoBtn;
    card.classList.add("is-done");
    demo.classList.add("is-revealed");
    live.textContent = "Kvällens film: Looper";
    again.hidden = false;
    if (hadFocus) again.focus({ preventScroll: true });
  }
  autoBtn.addEventListener("click", () => {
    if (scratcher) scratcher.auto(reduce() ? 0 : 900);
    else reveal();
  });
  again.addEventListener("click", () => {
    const hadFocus = document.activeElement === again;
    autoArmed = false; // don't let the scroll scratch it again right away
    card.classList.remove("is-done");
    demo.classList.remove("is-revealed");
    live.textContent = "";
    again.hidden = true;
    if (scratcher) scratcher.reset();
    if (hadFocus) autoBtn.focus({ preventScroll: true });
  });

  // ---- Mobile sticky bar: after the hero, never over the scratch or the close ----
  const sticky = lp.querySelector(".lp-sticky");
  const hero = lp.querySelector(".lp-hero");
  const close = lp.querySelector(".lp-close");
  let heroGone = false, closeIn = false, peakSeen = false;
  function stickyState() {
    const overPeak = rolling ? front === 2 : peakSeen;
    const on = heroGone && !closeIn && !overPeak;
    sticky.classList.toggle("is-on", on);
    sticky.inert = !on;
  }
  if ("IntersectionObserver" in window) {
    new IntersectionObserver(([e]) => { heroGone = !e.isIntersecting; stickyState(); }).observe(hero);
    new IntersectionObserver(([e]) => { closeIn = e.isIntersecting; stickyState(); }).observe(close);
    new IntersectionObserver(([e]) => { peakSeen = e.isIntersecting; stickyState(); }).observe(demo);
  }

  // ---- Modes: static stack or scroll roll ----
  let rolling = false;
  let rollTop = 0, span = 1, vh = 1;

  function measure() {
    vh = window.innerHeight;
    rollTop = roll.getBoundingClientRect().top + window.scrollY;
    span = Math.max(1, roll.offsetHeight - vh);
    measureCard();
  }

  // Phones with the browser's toolbars often have only 560–720px of height.
  // Rather than giving up the roll there, shrink each stub's demo (never the
  // text) just enough to fit, down to 55%. The scratcher maps pointer
  // positions from the canvas's rendered size, so scaling keeps it exact.
  const MIN_FIT = 0.55;
  // A stub's visible content extent, counting a scaled demo at its drawn size
  // (offsets are layout boxes; `scale` does not change them).
  function extent(s) {
    let top = Infinity, bottom = -Infinity;
    for (const c of s.children) {
      let t = c.offsetTop, h = c.offsetHeight;
      const z = parseFloat(c.style.scale) || 1;
      if (z !== 1) { t += (h * (1 - z)) / 2; h *= z; }
      top = Math.min(top, t);
      bottom = Math.max(bottom, t + h);
    }
    return { top, bottom };
  }
  // Keep content clear of the step label at the top and inside the padding.
  function bounds(s) {
    const cs = getComputedStyle(s);
    return { minTop: parseFloat(cs.paddingTop) - 8, maxBottom: s.clientHeight - parseFloat(cs.paddingBottom) + 8 };
  }
  // The peak scales only its artwork (board and card), never the scratch
  // controls or any text; the other demos are artwork throughout.
  const fitTarget = (s) => s.querySelector(".db-stage") || s.querySelector(".demo");
  function clearFit() {
    stubs.forEach((s) => {
      const d = fitTarget(s);
      if (d) { d.style.removeProperty("scale"); d.style.marginTop = ""; d.style.marginBottom = ""; }
    });
  }
  function fitDemos() {
    clearFit();
    stubs.forEach((s) => {
      const d = fitTarget(s);
      if (!d) return;
      const h = d.offsetHeight;
      let z = 1;
      // Two passes: the centred layout shifts once the demo gives space back.
      for (let i = 0; i < 3; i++) {
        const { top, bottom } = extent(s);
        const { minTop, maxBottom } = bounds(s);
        const over = Math.max(0, bottom - maxBottom) + Math.max(0, minTop - top);
        if (over <= 0) break;
        z = Math.max(MIN_FIT, z - (over + 6) / h);
        d.style.scale = z.toFixed(3);
        const give = (h * (1 - z)) / 2;
        d.style.marginTop = (-give).toFixed(1) + "px";
        d.style.marginBottom = (-give).toFixed(1) + "px";
        if (z === MIN_FIT) break;
      }
    });
  }

  // Every stub's content must fit its stage; on short or zoomed screens the
  // roll would clip the explanation, so it stays a stack.
  function fits() {
    return stubs.every((s) => {
      const { top, bottom } = extent(s);
      const { minTop, maxBottom } = bounds(s);
      return top >= minTop - 1 && bottom <= maxBottom + 1;
    });
  }

  let staticAt = ""; // the window size at which the roll did not fit
  const winSize = () => window.innerWidth + "x" + window.innerHeight;
  function toStatic() {
    if (!reduce()) staticAt = winSize();
    rolling = false;
    inertSet = false;
    roll.classList.remove("is-rolling");
    lp.classList.remove("lp-motion");
    clearFit();
    clearWritten();
    coverNow();
    stubs.forEach((s) => { s.inert = false; s.style.visibility = ""; s.removeAttribute("tabindex"); });
    peak.classList.add("is-scratch", "is-live");
    peak.setAttribute("aria-labelledby", "st-3"); // both headings show in the stack
    s0.classList.add("is-stamped");
    demo.classList.add("is-lifting");
    ui.inert = false;
    set(demo, "--lift", 1);
    stickyState();
  }
  function toRolling() {
    roll.classList.add("is-rolling");
    lp.classList.add("lp-motion");
    measure();
    fitDemos();
    if (!fits()) { toStatic(); return; }
    rolling = true;
    stubs.forEach((s) => s.setAttribute("tabindex", "-1"));
    if (cover === 0) preCover();
    update();
  }
  function chooseMode() {
    if (manualStatic) { if (rolling || !roll.classList.contains("is-ready")) toStatic(); }
    else if (reduce()) { if (rolling || !roll.classList.contains("is-ready")) toStatic(); }
    else toRolling();
    roll.classList.add("is-ready");
  }

  // ---- Keyboard and screen readers: the whole story as a plain stack ----
  // The roll keeps all but the front stub inert, so sequential reading only
  // reaches one step; this button switches to the linear stack for good.
  let manualStatic = false;
  const showAll = roll.querySelector(".roll-show-all");
  showAll.hidden = false;
  showAll.addEventListener("click", () => {
    manualStatic = true;
    toStatic();
    const h = stubs[0].querySelector("h2");
    h.setAttribute("tabindex", "-1");
    h.scrollIntoView({ block: "start" });
    h.focus({ preventScroll: true });
  });

  // ---- Keyboard: a visible route to the live scratch ----
  const skip = roll.querySelector(".roll-skip:not(.roll-show-all)");
  skip.addEventListener("click", (e) => {
    const target = card.classList.contains("is-done") ? again : autoBtn;
    if (rolling) {
      e.preventDefault();
      if (cover !== 2) coverNow(); // the route must land on a live card at once
      // The hold: the card is lifted and live, the stub not yet tearing.
      const p = START[2] + WEIGHT[2] * 0.42;
      window.scrollTo({ top: rollTop - vh * 0.25 + (p / TOTAL) * span, behavior: "instant" });
      update();
    }
    requestAnimationFrame(() => target.focus({ preventScroll: rolling }));
  });

  // ---- The roll ----
  const s0 = stubs[0];
  const ddCards = [...stubs[1].querySelectorAll(".dd-card")];
  const scores = [...stubs[4].querySelectorAll(".dr-score")];
  let front = 0, inertSet = false;

  let raf = 0;
  function update() {
    raf = 0;
    if (!rolling) return;
    const p = clamp((window.scrollY - rollTop + vh * 0.25) / span) * TOTAL;
    const t = [];

    stubs.forEach((s, i) => {
      const local = (p - START[i]) / WEIGHT[i];
      // Stubs well before or after their turn keep their last state.
      if (local < -0.4 && written.has(s) && i !== 2) { t[i] = 0; return; }
      let q, ti;
      if (i === 2) {
        q = clamp(local);
        if (local > -0.1) startCover();
        // Only a deliberate fling past the scratch hold cuts the cover short;
        // an ordinary scroll waits for it (the lift starts once it is done).
        if (cover !== 2 && local > 0.42) coverNow();
        set(peak, "--pulse", cover === 2 ? bump(ramp(local, 0.1, 0.2)) : 0);
        const lift = cover === 2 ? ease(ramp(local, 0.18, 0.32)) : 0;
        set(demo, "--lift", lift);
        demo.classList.toggle("is-lifting", lift > 0);
        const ph = cover === 2 ? ramp(local, 0.24, 0.32) : 0;
        set(peak, "--ph", ph);
        const named = ph > 0.5 ? "st-3b" : "st-3";
        if (peak.getAttribute("aria-labelledby") !== named) peak.setAttribute("aria-labelledby", named);
        peak.classList.toggle("is-scratch", ph > 0.5);
        if (local < 0.5) autoArmed = true;
        if (scratcher && autoArmed && !scratcher.done && lift >= 1) {
          if (local >= 0.8) scratcher.auto(0);
          else if (local > 0.6) scratcher.autoTo(ramp(local, 0.6, 0.8));
        }
        const held = scratcher && !scratcher.done && autoArmed;
        ti = held ? 0 : ramp(local, 0.82, 1);
        const isLive = lift > 0.98 && ti === 0;
        peak.classList.toggle("is-live", isLive);
        ui.inert = !isLive;
      } else if (i === stubs.length - 1) {
        q = clamp(local);
        ti = 0;
      } else {
        q = clamp(local / DEMO);
        ti = ramp(local, DEMO, 1);
      }
      t[i] = ti;
      set(s, "--q", q);
      set(s, "--t", ti);
      s.style.visibility = ti >= 1 ? "hidden" : "visible";

      if (i === 0) {
        const m = ease(ramp(q, 0.6, 0.82));
        set(s, "--m", m);
        set(s, "--ml", bump(m));
        s.classList.toggle("is-stamped", q >= 0.86);
      } else if (i === 1) {
        // Lists drop in; Du's three fly to the top row, Filmkompis's to the
        // bottom, the shared one flips and lands on Du's; the draw fills the
        // ledig ruta.
        set(s, "--a", ease(ramp(q, 0, 0.12)));
        ddCards.forEach((c, k) => {
          const a0 = k < 3 ? 0.12 + k * 0.05 : 0.32 + (k - 3) * 0.05;
          const f = ease(ramp(q, a0, a0 + 0.1));
          set(c, "--f", f);
          set(c, "--h", bump(f));
          if (k === 5) set(c, "--fl", ease(ramp(f, 0.3, 0.75)));
        });
        set(s, "--chip", ramp(q, 0.5, 0.55));
        set(s, "--free", ramp(q, 0.5, 0.56));
        set(s, "--c1", ease(ramp(q, 0.52, 0.66)));
        const spin = ramp(q, 0.66, 0.8);
        set(s, "--coin", spin > 0 && spin < 1 ? Math.max(0.08, Math.abs(Math.cos(spin * Math.PI * 5))) : 1);
        set(s, "--hop", bump(spin));
        set(s, "--c2", ease(ramp(q, 0.8, 0.92)));
        set(s, "--res", ramp(q, 0.92, 1));
      } else if (i === 3) {
        set(s, "--press", bump(ramp(q, 0.04, 0.14)));
        set(s, "--cover", ease(ramp(q, 0.14, 0.26)));
        set(s, "--out", ease(ramp(q, 0.26, 0.4)));
        const inn = ease(ramp(q, 0.4, 0.56));
        set(s, "--in", inn);
        set(s, "--lift4", bump(inn));
        set(s, "--stamp", ease(ramp(q, 0.56, 0.66)));
      } else if (i === 4) {
        [[0.1, 0.22], [0.5, 0.62], [0.7, 0.82]].forEach(([a, b2], k) => set(scores[k], "--r", ease(ramp(q, a, b2))));
        set(s, "--w", ramp(q, 0.22, 0.24) * (1 - ramp(q, 0.48, 0.5)));
      }
    });

    // Only the front stub (the first not torn halfway) takes focus and
    // clicks; when the focused stub tears, focus moves to the new front.
    let f = stubs.findIndex((_, i) => t[i] < 0.5);
    if (f < 0) f = stubs.length - 1;
    if (f !== front) {
      const had = stubs[front].contains(document.activeElement);
      front = f;
      stubs.forEach((s, i) => { s.inert = i !== front; });
      if (had) stubs[front].focus({ preventScroll: true });
    } else if (!inertSet) {
      inertSet = true;
      stubs.forEach((s, i) => { s.inert = i !== front; });
    }
    stickyState();
  }
  function schedule() { if (rolling && !raf) raf = requestAnimationFrame(update); }
  window.addEventListener("scroll", schedule, { passive: true });

  // Sizes are cached; they are re-read only when something resizes. A
  // resize (or text zoom) may also change whether the roll fits.
  let resizeRaf = 0;
  function onResize() {
    if (resizeRaf) return;
    resizeRaf = requestAnimationFrame(() => {
      resizeRaf = 0;
      if (reduce() || manualStatic) return;
      if (rolling) {
        measure();
        fitDemos();
        if (!fits()) { toStatic(); return; }
        if (scratcher && !scratcher.started && !scratcher.done) scratcher.repaint();
        update();
      } else if (winSize() !== staticAt) {
        toRolling(); // the window changed: try the roll again
      }
    });
  }
  window.addEventListener("resize", onResize);
  if ("ResizeObserver" in window) {
    const ro = new ResizeObserver(onResize);
    ro.observe(hero);
    stubs.forEach((s) => ro.observe(s.querySelector(".stub-text")));
  }

  reduceMQ.addEventListener("change", () => {
    if (reduce()) {
      coverNow();
      card.querySelectorAll(".ds-dust").forEach((d) => d.remove());
      dust = 0;
      toStatic();
    } else if (!manualStatic) {
      toRolling();
    }
  });

  chooseMode();
})();
