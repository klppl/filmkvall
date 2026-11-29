// Startsidan: the ticket roll. Every stub is readable without this script.
// Scrolling sets each stub's --q (its demo, 0..1) and --t (the tear, 0..1)
// plus a few named phases per demo. Step 3 is the peak: a time-based deal,
// a tile that lifts into a scratch card, and a real scratch (FKScratch,
// shared with the board) with "Skrapa åt mig" as the keyboard route.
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
  const set = (el, k, v) => el.style.setProperty(k, typeof v === "number" ? v.toFixed(3) : v);

  // Genre icons on the foil tiles.
  document.querySelectorAll(".lp-tile[data-icon]").forEach((el, j) => {
    if (window.genreSVG) el.appendChild(window.genreSVG(el.dataset.icon));
    el.style.setProperty("--rz", ((j * 37) % 30) - 15 + "deg");
  });

  // A poster that fails to load leaves the plain dark frame.
  lp.querySelectorAll("img").forEach((img) => {
    img.addEventListener("error", () => { img.style.visibility = "hidden"; }, { once: true });
  });

  const roll = lp.querySelector(".lp-roll");
  const stubs = roll ? [...roll.querySelectorAll(".stub")] : [];
  if (!roll || stubs.length !== 4) return;
  if (!reduce()) lp.classList.add("lp-motion");

  // Each stub's share of the roll; the peak gets the extra hold.
  const WEIGHT = [1, 1.15, 1.6, 0.75];
  const START = WEIGHT.map((_, i) => WEIGHT.slice(0, i).reduce((a, b) => a + b, 0));
  const TOTAL = WEIGHT.reduce((a, b) => a + b, 0);
  const DEMO = 0.7; // share of a plain stub spent on its demo before the tear

  // ---- Step 3: board, lift, scratch ----
  const peak = stubs[2];
  const demo = peak.querySelector(".demo-board");
  const grid = demo.querySelector(".db-grid");
  const pick = grid.querySelector(".db-pick");
  const card = demo.querySelector(".ds-card");
  const canvas = card.querySelector("canvas");
  const autoBtn = demo.querySelector(".ds-auto");
  const again = demo.querySelector(".ds-again");
  const live = demo.querySelector(".ds-live");
  let dealt = false, autoArmed = true, lastW = 0, dust = 0;

  if (!reduce()) grid.classList.add("is-waiting");

  function deal() {
    if (dealt) return;
    dealt = true;
    grid.classList.remove("is-waiting");
    if (reduce() || !grid.animate) return;
    const tiles = [...grid.querySelectorAll(".lp-tile")];
    const gx = grid.offsetWidth / 2, gy = grid.offsetHeight + 60;
    tiles.forEach((el, j) => {
      const dx = gx - (el.offsetLeft + el.offsetWidth / 2), dy = gy - (el.offsetTop + el.offsetHeight / 2);
      const rz = el.style.getPropertyValue("--rz") || "0deg";
      el.animate([
        { transform: `translate(${dx}px, ${dy}px) rotate(${rz}) scale(.55)`, opacity: 0 },
        { transform: `translate(${dx * 0.5}px, ${dy * 0.5}px) rotate(calc(${rz} * .5)) scale(.85)`, opacity: 1, offset: 0.4 },
        { transform: "translate(0, 4px) rotate(0) scale(1.02)", offset: 0.82 },
        { transform: "none", opacity: 1 },
      ], { duration: 260, delay: j * 35, easing: "cubic-bezier(.3,.7,.4,1)", fill: "backwards" });
      const ic = el.querySelector("svg");
      if (ic) ic.animate([{ opacity: 0 }, { opacity: 0, offset: 0.8 }, { opacity: 1 }], { duration: 260, delay: j * 35, fill: "backwards" });
    });
    setTimeout(() => {
      grid.classList.add("is-glint");
      setTimeout(() => grid.classList.remove("is-glint"), 1000);
    }, tiles.length * 35 + 240);
  }

  // Where the picked tile sits relative to the card's own place: the card
  // starts there, at tile size, and grows into the centre (FLIP).
  function measure() {
    const tx = grid.offsetLeft + pick.offsetLeft + pick.offsetWidth / 2;
    const ty = grid.offsetTop + pick.offsetTop + pick.offsetHeight / 2;
    const cx = card.offsetLeft + card.offsetWidth / 2, cy = card.offsetTop + card.offsetHeight / 2;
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
      a.onfinish = () => { d.remove(); dust--; };
    }
  }

  const scratcher = window.FKScratch ? window.FKScratch.create(canvas, {
    icon: pick.dataset.icon, n: 8,
    brush: (W, dpr) => 68 * dpr,
    soft: 8,
    buzz: reduce() ? null : { ms: 8, every: 120 },
    onStroke: spawnDust,
    onDone: reveal,
  }) : null;
  if (!scratcher) autoBtn.hidden = true;

  function reveal() {
    card.classList.add("is-done");
    demo.classList.add("is-revealed");
    live.textContent = "Kvällens film: Looper";
    const hadFocus = document.activeElement === autoBtn;
    again.hidden = false;
    if (hadFocus) again.focus();
  }
  autoBtn.addEventListener("click", () => scratcher && scratcher.auto(reduce() ? 0 : 900));
  again.addEventListener("click", async () => {
    autoArmed = false; // don't let the scroll scratch it again right away
    card.classList.remove("is-done");
    demo.classList.remove("is-revealed");
    live.textContent = "";
    again.hidden = true;
    autoBtn.focus();
    if (scratcher) await scratcher.reset();
  });

  // ---- Mobile sticky bar: after the hero, never over the scratch or the close ----
  const sticky = lp.querySelector(".lp-sticky");
  const hero = lp.querySelector(".lp-hero");
  const close = lp.querySelector(".lp-close");
  let heroGone = false, closeIn = false, peakFront = false;
  function stickyState() {
    const on = heroGone && !closeIn && !peakFront;
    sticky.classList.toggle("is-on", on);
    sticky.inert = !on;
  }
  if ("IntersectionObserver" in window) {
    new IntersectionObserver(([e]) => { heroGone = !e.isIntersecting; stickyState(); }).observe(hero);
    new IntersectionObserver(([e]) => { closeIn = e.isIntersecting; stickyState(); }).observe(close);
  }

  // ---- The roll ----
  const s0 = stubs[0], s1 = stubs[1], s3 = stubs[3];
  const count = s1.querySelector(".dd-count");
  const scores = [...s3.querySelectorAll(".dr-score")];

  function finalState() {
    stubs.forEach((s) => { set(s, "--q", 1); set(s, "--t", 0); s.style.visibility = "visible"; s.inert = false; });
    count.textContent = "9";
    deal();
    set(demo, "--lift", 1);
    set(peak, "--ph", 1);
    peak.classList.add("is-scratch", "is-live");
    demo.classList.add("is-lifting");
  }

  let raf = 0;
  function update() {
    raf = 0;
    if (reduce()) { finalState(); return; }
    if (card.offsetWidth && card.offsetWidth !== lastW) { lastW = card.offsetWidth; measure(); if (scratcher && !scratcher.done && !scratcher.started) scratcher.repaint(); }
    const r = roll.getBoundingClientRect();
    const vh = window.innerHeight;
    const span = r.height - vh;
    const p = clamp((-r.top + vh * 0.25) / span) * TOTAL;

    stubs.forEach((s, i) => {
      const local = (p - START[i]) / WEIGHT[i];
      let q, t;
      if (i === 2) {
        q = clamp(local);
        if (local > -0.15) deal();
        set(peak, "--pulse", bump(ramp(local, 0.04, 0.16)));
        const lift = ease(ramp(local, 0.14, 0.3));
        set(demo, "--lift", lift);
        demo.classList.toggle("is-lifting", lift > 0);
        const ph = ramp(local, 0.2, 0.3);
        set(peak, "--ph", ph);
        peak.classList.toggle("is-scratch", ph > 0.5);
        if (local < 0.5) autoArmed = true;
        if (scratcher && autoArmed && !scratcher.done) {
          if (local >= 0.8) scratcher.auto(0);
          else if (local > 0.6) scratcher.autoTo(ramp(local, 0.6, 0.8));
        }
        const held = scratcher && !scratcher.done && autoArmed;
        t = held ? 0 : ramp(local, 0.82, 1);
        peak.classList.toggle("is-live", lift > 0.98 && t === 0);
        peakFront = local > -0.1 && local < 0.9;
      } else if (i === stubs.length - 1) {
        q = clamp(local);
        t = 0;
      } else {
        q = clamp(local / DEMO);
        t = ramp(local, DEMO, 1);
      }
      set(s, "--q", q);
      set(s, "--t", t);
      s.style.visibility = t >= 1 ? "hidden" : "visible";
      s.inert = t > 0.5;

      if (i === 0) {
        const m = ease(ramp(q, 0.6, 0.82));
        set(s, "--m", m);
        set(s, "--ml", bump(m));
      } else if (i === 1) {
        set(s, "--a", ease(ramp(q, 0, 0.14)));
        set(s, "--fm", ease(ramp(q, 0.12, 0.26)));
        set(s, "--chip", ramp(q, 0.24, 0.3));
        const b = ramp(q, 0.34, 0.5);
        set(s, "--b", b);
        set(s, "--c1", ease(ramp(q, 0.52, 0.6)));
        const spin = ramp(q, 0.6, 0.76);
        set(s, "--coin", spin > 0 && spin < 1 ? Math.max(0.08, Math.abs(Math.cos(spin * Math.PI * 5))) : 1);
        set(s, "--hop", bump(spin));
        const c2 = ease(ramp(q, 0.78, 0.9));
        set(s, "--c2", c2);
        set(s, "--res", ramp(q, 0.88, 0.96));
        count.textContent = String(Math.round(clamp(b * 1.6 - 0.54) * 8) + (c2 > 0.7 ? 1 : 0));
      } else if (i === 3) {
        set(s, "--press", bump(ramp(q, 0.04, 0.14)));
        set(s, "--cover", ease(ramp(q, 0.12, 0.22)));
        set(s, "--out", ease(ramp(q, 0.22, 0.34)));
        set(s, "--in", ease(ramp(q, 0.3, 0.44)));
        [[0.55, 0.62], [0.66, 0.73], [0.78, 0.85]].forEach(([a, b], k) => set(scores[k], "--r", ease(ramp(q, a, b))));
      }
    });
    stickyState();
  }
  const schedule = () => { if (!raf) raf = requestAnimationFrame(update); };
  window.addEventListener("scroll", schedule, { passive: true });
  window.addEventListener("resize", () => { lastW = 0; schedule(); });
  reduceMQ.addEventListener("change", () => { lp.classList.toggle("lp-motion", !reduce()); schedule(); });
  update();
})();
