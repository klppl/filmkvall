// The canvas scratch card, shared by the board's scratch dialog and the
// landing page's demo card. FKScratch.drawFoil paints the foil layer (the
// same gradient, brushed metal, grain, frame and genre icon everywhere);
// FKScratch.create wires pointer scratching, the cleared-share check and an
// optional scripted scratch along an S-path for "Skrapa åt mig".
(function () {
  "use strict";

  function drawFoil(ctx, W, H, dpr, icon, n) {
    ctx.globalCompositeOperation = "source-over";
    const g = ctx.createLinearGradient(0, 0, W, H);
    [[0, "#8d6c33"], [0.2, "#e9cd86"], [0.34, "#f8e7b5"], [0.52, "#c9a254"], [0.7, "#f1d998"], [1, "#9a7639"]]
      .forEach(([o, c]) => g.addColorStop(o, c));
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, W, H);
    // brushed metal
    ctx.save();
    ctx.globalAlpha = 0.07;
    ctx.strokeStyle = "#fff";
    ctx.lineWidth = dpr;
    for (let x = -H; x < W; x += 4 * dpr) { ctx.beginPath(); ctx.moveTo(x, 0); ctx.lineTo(x + H * 0.45, H); ctx.stroke(); }
    ctx.restore();
    // grain
    for (let i = 0; i < 2600; i++) {
      ctx.fillStyle = Math.random() < 0.5 ? "rgba(60,40,10,.18)" : "rgba(255,248,225,.22)";
      ctx.fillRect(Math.random() * W, Math.random() * H, dpr, dpr);
    }
    // frame
    ctx.strokeStyle = "rgba(60,40,10,.35)";
    ctx.lineWidth = 1.5 * dpr;
    const m = 12 * dpr;
    ctx.beginPath();
    if (ctx.roundRect) ctx.roundRect(m, m, W - 2 * m, H - 2 * m, 10 * dpr); else ctx.rect(m, m, W - 2 * m, H - 2 * m);
    ctx.stroke();
    // genre icon
    const ic = window.GENRE_ICONS[icon] || window.GENRE_ICONS.film;
    const size = W * 0.44;
    ctx.save();
    ctx.translate(W / 2 - size / 2, H * 0.43 - size / 2);
    ctx.scale(size / 24, size / 24);
    ctx.lineWidth = 1.25;
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = "rgba(255,246,220,.6)";
    ctx.translate(0, 0.25);
    ic.d.forEach((d) => ctx.stroke(new Path2D(d)));
    ctx.translate(0, -0.25);
    ctx.strokeStyle = "#2e2210";
    ic.d.forEach((d) => ctx.stroke(new Path2D(d)));
    ctx.restore();
    // number + label
    ctx.fillStyle = "rgba(40,28,10,.72)";
    ctx.font = "800 " + Math.round(Math.min(34 * dpr, W * 0.12)) + 'px "Big Shoulders", sans-serif';
    ctx.textBaseline = "top";
    ctx.textAlign = "left";
    if ("letterSpacing" in ctx) ctx.letterSpacing = "0px";
    ctx.fillText(String(n).padStart(2, "0"), 24 * dpr, 22 * dpr);
    ctx.font = "700 " + 15 * dpr + 'px "Big Shoulders", sans-serif';
    ctx.textAlign = "center";
    if ("letterSpacing" in ctx) ctx.letterSpacing = 4 * dpr + "px";
    ctx.fillText("SKRAPA HÄR", W / 2, H - 44 * dpr);
    ctx.font = "600 " + 12 * dpr + 'px "Big Shoulders", sans-serif';
    ctx.fillText(ic.label.toUpperCase(), W / 2, H * 0.43 + size / 2 + 14 * dpr);
  }

  // The scripted scratch path, in a 200×300 box (the card's 2:3).
  const S_PATH = [[18, 40], [182, 62], [22, 98], [178, 124], [20, 160], [184, 188], [24, 222], [180, 250], [30, 280]];
  const S_LEN = S_PATH.slice(1).reduce((n, p, i) => n + Math.hypot(p[0] - S_PATH[i][0], p[1] - S_PATH[i][1]), 0);
  function pointAt(f) {
    let left = Math.max(0, Math.min(1, f)) * S_LEN;
    for (let i = 1; i < S_PATH.length; i++) {
      const a = S_PATH[i - 1], b = S_PATH[i];
      const len = Math.hypot(b[0] - a[0], b[1] - a[1]);
      if (left <= len) return [a[0] + (b[0] - a[0]) * (left / len), a[1] + (b[1] - a[1]) * (left / len)];
      left -= len;
    }
    return S_PATH[S_PATH.length - 1];
  }

  // create wires scratching on canvas. Options:
  //   icon, n          what drawFoil paints
  //   brush(W, dpr)    stroke width in canvas pixels (default 14% of width)
  //   soft             soft edge width in CSS px (default 0)
  //   threshold        cleared share that counts as done (default .55)
  //   buzz             {ms, every}: vibrate while scratching (null: never)
  //   onStart()        first touch of the foil
  //   onStroke(x, y)   each stroke segment, in CSS px within the canvas
  //   onDone()         threshold reached (once, until reset)
  function create(canvas, o) {
    o = Object.assign({ icon: "film", n: 1, threshold: 0.55, soft: 0, buzz: { ms: 4, every: 110 } }, o);
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    let W = 0, H = 0, dpr = 1, done = false, started = false, autoAt = 0;
    let drawing = false, last = null, moves = 0, lastBuzz = 0;

    function size() {
      // Layout size, not the transformed box: the landing card may be
      // scaled down while it lifts off the board.
      const w = canvas.offsetWidth, ht = canvas.offsetHeight;
      if (!w) return false;
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      W = canvas.width = Math.round(w * dpr);
      H = canvas.height = Math.round(ht * dpr);
      return true;
    }
    async function paint() {
      if (!size()) return;
      try { await document.fonts.load('800 20px "Big Shoulders"'); } catch (e) { /* fallback font */ }
      drawFoil(ctx, W, H, dpr, o.icon, o.n);
    }
    function stroke(a, b) {
      ctx.globalCompositeOperation = "destination-out";
      ctx.strokeStyle = "#000"; // opaque, or the foil's last (translucent) stroke style only half-erases
      ctx.lineCap = "round";
      ctx.lineJoin = "round";
      const w = o.brush ? o.brush(W, dpr) : W * 0.14;
      const line = (width, alpha) => {
        ctx.globalAlpha = alpha;
        ctx.lineWidth = width;
        ctx.beginPath();
        ctx.moveTo(a.x, a.y);
        ctx.lineTo(b.x + 0.01, b.y);
        ctx.stroke();
      };
      // A soft edge: a fainter, wider pass under the full stroke.
      if (o.soft) line(w + o.soft * 2 * dpr, 0.35);
      line(w, 1);
      ctx.globalAlpha = 1;
      if (o.onStroke) o.onStroke(b.x / dpr, b.y / dpr);
    }
    function cleared() {
      if (!W) return 0;
      const d = ctx.getImageData(0, 0, W, H).data;
      let clear = 0, total = 0;
      for (let i = 3; i < d.length; i += 4 * 23) { total++; if (d[i] < 32) clear++; }
      return clear / total;
    }
    function begin() {
      if (started) return;
      started = true;
      if (o.onStart) o.onStart();
    }
    function finish() {
      if (done) return;
      done = true;
      drawing = false;
      if (o.onDone) o.onDone();
    }
    const pt = (e) => {
      const r = canvas.getBoundingClientRect();
      return { x: (e.clientX - r.left) * (W / r.width), y: (e.clientY - r.top) * (H / r.height) };
    };
    canvas.addEventListener("pointerdown", (e) => {
      if (done || !W) return;
      e.preventDefault();
      canvas.setPointerCapture(e.pointerId);
      drawing = true;
      last = pt(e);
      begin();
      stroke(last, last);
    });
    canvas.addEventListener("pointermove", (e) => {
      if (!drawing || done) return;
      const p = pt(e);
      stroke(last, p);
      last = p;
      const now = performance.now();
      if (o.buzz && now - lastBuzz > o.buzz.every) {
        try { if (navigator.vibrate) navigator.vibrate(o.buzz.ms); } catch (err) { /* ignore */ }
        lastBuzz = now;
      }
      if (++moves % 8 === 0 && cleared() >= o.threshold) finish();
    });
    const stop = () => { drawing = false; if (!done && W && cleared() >= o.threshold) finish(); };
    canvas.addEventListener("pointerup", stop);
    canvas.addEventListener("pointercancel", stop);

    // autoTo scratches along the S-path up to f (0..1). It only moves
    // forward; the whole path clears well past the threshold.
    function autoTo(f) {
      if (done || !W || f <= autoAt) return;
      begin();
      const steps = Math.max(1, Math.ceil((f - autoAt) * 40));
      let prev = pointAt(autoAt);
      for (let i = 1; i <= steps; i++) {
        const p = pointAt(autoAt + ((f - autoAt) * i) / steps);
        stroke({ x: (prev[0] / 200) * W, y: (prev[1] / 300) * H }, { x: (p[0] / 200) * W, y: (p[1] / 300) * H });
        prev = p;
      }
      autoAt = f;
      if (f >= 1 || cleared() >= o.threshold) finish();
    }

    paint();
    return {
      get done() { return done; },
      get started() { return started; },
      cleared,
      finish,
      autoTo,
      // auto runs the scripted scratch over ms (instantly when ms is 0).
      auto(ms) {
        if (done) return;
        if (!ms) { autoTo(1); finish(); return; }
        const from = autoAt, t0 = performance.now();
        const tick = (now) => {
          const k = Math.min(1, (now - t0) / ms);
          autoTo(from + (1 - from) * (1 - Math.pow(1 - k, 2)));
          if (k < 1 && !done) requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      },
      async reset() {
        done = false; started = false; autoAt = 0; drawing = false;
        await paint();
      },
      repaint: paint,
    };
  }

  window.FKScratch = { drawFoil, create };
})();
