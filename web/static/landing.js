// Startsidan: genre icons on tiles, copy buttons, and the scroll-driven
// ticket roll. Every stub is fully readable without this script; scrolling
// only sets --q (the step's demo, 0..1) and --t (the tear, 0..1).
(function () {
  "use strict";

  // Genre icons on the foil tiles.
  document.querySelectorAll(".lp-tile[data-icon]").forEach((el, j) => {
    if (window.genreSVG) el.appendChild(window.genreSVG(el.dataset.icon));
    el.style.setProperty("--j", String(j));
    el.style.setProperty("--dx", ((j % 5) - 2) * 24 + "px");
    el.style.setProperty("--rz", ((j * 37) % 30) - 15 + "deg");
  });

  // A poster that fails to load leaves the plain dark frame.
  document.querySelectorAll(".lp img").forEach((img) => {
    img.addEventListener("error", () => { img.style.visibility = "hidden"; }, { once: true });
  });

  // Copy buttons.
  document.querySelectorAll(".lp-copy").forEach((box) => {
    const btn = box.querySelector(".lp-copy-btn");
    if (!btn) return;
    btn.addEventListener("click", async () => {
      const src = box.dataset.copyFrom ? document.getElementById(box.dataset.copyFrom) : null;
      const text = box.dataset.copy || (src ? src.textContent : "");
      try {
        await navigator.clipboard.writeText(text);
        btn.textContent = "Kopierat";
        btn.classList.add("is-done");
        setTimeout(() => { btn.textContent = "Kopiera"; btn.classList.remove("is-done"); }, 1800);
      } catch (e) {
        btn.textContent = "Markera och kopiera";
      }
    });
  });

  // The roll.
  const roll = document.querySelector(".lp-roll");
  const stubs = roll ? [...roll.querySelectorAll(".stub")] : [];
  if (!roll || !stubs.length) return;
  const reduce = window.matchMedia("(prefers-reduced-motion: reduce)");
  const clamp = (v) => Math.min(1, Math.max(0, v));
  const DEMO = 0.62; // share of each step spent on its demo before the tear

  let raf = 0;
  function update() {
    raf = 0;
    if (reduce.matches) {
      stubs.forEach((s) => { s.style.setProperty("--q", "1"); s.style.setProperty("--t", "0"); });
      return;
    }
    const r = roll.getBoundingClientRect();
    const span = r.height - window.innerHeight;
    const p = clamp(-r.top / span) * stubs.length; // 0..5
    stubs.forEach((s, i) => {
      const local = p - i;
      const q = clamp(local / DEMO);
      s.style.setProperty("--q", q.toFixed(3));
      // The draw's coin spins as a flat disc (scaleX), so its text never mirrors.
      if (i === 1) s.style.setProperty("--coin", Math.max(0.08, Math.abs(Math.cos(q * Math.PI * 6))).toFixed(3));
      const t = i === stubs.length - 1 ? 0 : clamp((local - DEMO) / (1 - DEMO));
      s.style.setProperty("--t", t.toFixed(3));
      s.style.visibility = t >= 1 ? "hidden" : "visible";
      s.inert = t > 0.5;
    });
  }
  const schedule = () => { if (!raf) raf = requestAnimationFrame(update); };
  window.addEventListener("scroll", schedule, { passive: true });
  window.addEventListener("resize", schedule);
  reduce.addEventListener("change", schedule);
  update();
})();
