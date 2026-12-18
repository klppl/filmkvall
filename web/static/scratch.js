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
    ctx.fillText(typeof n === "number" ? String(n).padStart(2, "0") : String(n), 24 * dpr, 22 * dpr);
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

  // create wires scratching on canvas, or returns null when the browser has
  // no 2D canvas (callers keep their "reveal directly" button). Options:
  //   icon, n          what drawFoil paints
  //   brush(W, dpr)    stroke width in canvas pixels (default 14% of width)
  //   soft             soft edge width in CSS px (default 0)
  //   threshold        cleared share that counts as done (default .55)
  //   buzz             {ms, every}, or a function returning one or null,
  //                    read on every vibration (null: never)
  //   onStart()        first touch of the foil
  //   onStroke(x, y)   each stroke segment, in CSS px within the canvas
  //   onDone()         done: threshold reached, path finished or finish()
  function create(canvas, o) {
    o = Object.assign({ icon: "film", n: 1, threshold: 0.55, soft: 0, buzz: { ms: 4, every: 110 } }, o);
    let ctx = null;
    try { ctx = canvas.getContext("2d", { willReadFrequently: true }); } catch (e) { ctx = null; }
    if (!ctx) return null;
    // Coverage is sampled from a small copy, so a check costs the same on
    // any screen and never reads the full-resolution bitmap.
    const sample = document.createElement("canvas");
    sample.width = 40; sample.height = 60;
    const sctx = sample.getContext("2d", { willReadFrequently: true });
    let W = 0, H = 0, dpr = 1, done = false, started = false, painted = false, autoAt = 0, lastCheck = 0;
    let drawing = false, last = null, moves = 0, lastBuzz = 0, pointer = null, gen = 0;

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
    // paint draws at once (with whatever font is ready), so the layer is
    // never blank while input is live, then redraws with the display face
    // if nobody has touched it yet.
    function paint() {
      painted = false;
      if (!size()) return;
      drawFoil(ctx, W, H, dpr, o.icon, o.n);
      painted = true;
      const g = ++gen;
      if (document.fonts && document.fonts.load) {
        document.fonts.load('800 20px "Big Shoulders"').then(() => {
          if (g === gen && !started && !done) drawFoil(ctx, W, H, dpr, o.icon, o.n);
        }, () => {});
      }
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
      if (!painted || !W || !sctx) return 0;
      sctx.clearRect(0, 0, 40, 60);
      sctx.drawImage(canvas, 0, 0, 40, 60);
      const d = sctx.getImageData(0, 0, 40, 60).data;
      let clear = 0;
      for (let i = 3; i < d.length; i += 4) if (d[i] < 32) clear++;
      return clear / (40 * 60);
    }
    function release() {
      drawing = false;
      if (pointer !== null) {
        try { if (canvas.hasPointerCapture(pointer)) canvas.releasePointerCapture(pointer); } catch (e) { /* gone */ }
        pointer = null;
      }
    }
    function begin() {
      if (started) return;
      started = true;
      if (o.onStart) o.onStart();
    }
    // finish ends scratching from any path (threshold, scripted, a direct
    // reveal button): one flag, the capture released, onDone once.
    function finish() {
      if (done) return;
      done = true;
      release();
      if (o.onDone) o.onDone();
    }
    function buzz() {
      const b = typeof o.buzz === "function" ? o.buzz() : o.buzz;
      if (!b) return;
      const now = performance.now();
      if (now - lastBuzz < b.every) return;
      lastBuzz = now;
      try { if (navigator.vibrate) navigator.vibrate(b.ms); } catch (err) { /* ignore */ }
    }
    const pt = (e) => {
      const r = canvas.getBoundingClientRect();
      return { x: (e.clientX - r.left) * (W / r.width), y: (e.clientY - r.top) * (H / r.height) };
    };
    canvas.addEventListener("pointerdown", (e) => {
      if (done || !painted) return;
      e.preventDefault();
      try { canvas.setPointerCapture(e.pointerId); pointer = e.pointerId; } catch (err) { pointer = null; }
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
      buzz();
      if (++moves % 6 === 0 && cleared() >= o.threshold) finish();
    });
    const stop = () => {
      if (!drawing) return;
      release();
      if (!done && cleared() >= o.threshold) finish();
    };
    canvas.addEventListener("pointerup", stop);
    canvas.addEventListener("pointercancel", stop);
    canvas.addEventListener("lostpointercapture", () => { pointer = null; drawing = false; });

    // autoTo scratches along the S-path up to f (0..1). It only moves
    // forward; coverage is checked at most every 120 ms, and the whole
    // path always finishes.
    function autoTo(f) {
      if (done || !painted || f <= autoAt) return;
      begin();
      const steps = Math.max(1, Math.ceil((f - autoAt) * 40));
      let prev = pointAt(autoAt);
      for (let i = 1; i <= steps; i++) {
        const p = pointAt(autoAt + ((f - autoAt) * i) / steps);
        stroke({ x: (prev[0] / 200) * W, y: (prev[1] / 300) * H }, { x: (p[0] / 200) * W, y: (p[1] / 300) * H });
        prev = p;
      }
      autoAt = f;
      const now = performance.now();
      if (f >= 1) { finish(); return; }
      if (now - lastCheck > 120) {
        lastCheck = now;
        if (cleared() >= o.threshold) finish();
      }
    }

    paint();
    return {
      get done() { return done; },
      get started() { return started; },
      get painted() { return painted; },
      cleared,
      finish,
      stop: release,
      autoTo,
      // auto runs the scripted scratch over ms (instantly when ms is 0).
      auto(ms) {
        if (done) return;
        if (!ms || !painted) { if (painted) autoTo(1); finish(); return; }
        const from = autoAt, t0 = performance.now();
        const tick = (now) => {
          if (done) return;
          const k = Math.min(1, (now - t0) / ms);
          autoTo(from + (1 - from) * (1 - Math.pow(1 - k, 2)));
          if (k < 1) requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      },
      reset() {
        release();
        done = false; started = false; autoAt = 0;
        paint();
      },
      repaint() { if (!started && !done) paint(); },
    };
  }

  window.FKScratch = { drawFoil, create };
})();
