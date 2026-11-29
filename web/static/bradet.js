// Skrapbrädet: hidden tiles (10–100, 50 by default), scratch-to-reveal, detail sheet, swap.
(function () {
  "use strict";
  const { api, bapi, page, h, svg, ICON, toast, haptic, reducedMotion, sheet, poster, sub, mount, fmtDate } = window.FK;

  mount(async (app) => {
    const boardName = app.dataset.boardName || "";
    let board = await api("GET", bapi("/board")).catch((e) => ({ error: e.message }));
    if (board.error) {
      app.replaceChildren(h("section.head", h("p.eyebrow", boardName), h("h1.h1", "Skrapbrädet")),
        h("div.note", h("strong", "Inte än. "), "Brädet byggs när avstämningen är klar."),
        h("p", { style: "margin-top:16px" }, h("a.btn-ghost", { href: page("") }, "Tillbaka")));
      return;
    }
    let busy = false;
    const grid = h("div.board", { role: "group", "aria-label": "Skrapbrädet, " + board.tiles.length + " brickor" });
    const rulesText = app.dataset.rules || "";
    const tonightBox = h("div");
    const counter = h("span");
    const slumpa = h("button.btn", { type: "button" }, svg(ICON.dice, "dice"), "Slumpa");
    slumpa.addEventListener("click", randomPick);
    const toggle = h("input", { type: "checkbox", checked: board.show_chosen_by });
    toggle.addEventListener("change", async () => {
      try { await api("PUT", "/api/settings", { show_chosen_by: toggle.checked }); }
      catch (e) { toast(e.message, "error"); toggle.checked = !toggle.checked; }
    });

    app.replaceChildren(
      h("header.board-head",
        h("h1.board-title", h("small", counter), "Skrapbrädet"),
        h("div.board-tools", slumpa)),
      rulesText ? h("p.rules-line", { style: "margin:-10px 0 18px" }, rulesText) : null,
      tonightBox,
      h("div.board-frame", grid),
      h("div.btn-row", { style: "margin-top:18px;justify-content:space-between" },
        h("label.toggle", toggle, "Visa vem som valde filmen"),
        h("div.btn-row", { style: "gap:18px" },
          h("a.btn-quiet", { href: page("avstamning") }, "Visa lottningen"),
          h("a.btn-quiet", { href: page("bubblare") }, board.pool_count + " bubblare i reserv →"))));

    function render() {
      const hidden = board.tiles.filter((t) => !t.revealed).length;
      counter.textContent = (boardName ? boardName + " · " : "") + hidden + " av " + board.tiles.length + " kvar att skrapa";
      slumpa.disabled = hidden === 0;
      grid.replaceChildren(...board.tiles.map(tileEl));
      tonightBox.replaceChildren(...(board.tonight ? [tonightCard(board.tonight)] : []));
    }

    function tileEl(t) {
      const num = String(t.n).padStart(2, "0");
      if (!t.revealed) {
        const ic = (window.GENRE_ICONS[t.icon] || window.GENRE_ICONS.film).label;
        return h("button.tile.is-hidden", { type: "button", "data-id": t.id,
          "aria-label": "Bricka " + t.n + ", dold, " + ic + ". Skrapa.", onclick: () => openScratch(t) },
        h("span.tile-num", num), h("span.tile-icon", window.genreSVG(t.icon)));
      }
      const f = t.film;
      return h("button.tile.is-revealed", { type: "button", "data-id": t.id,
        "aria-label": "Bricka " + t.n + ": " + f.title + (t.seen ? ", sedd" : ""), onclick: () => openDetail({ tile: t.id }) },
      f.poster ? h("img", { src: f.poster, alt: "", loading: "lazy", decoding: "async" }) : h("span.tile-noposter", f.title),
      h("span.tile-num", num),
      t.seen ? h("span.tile-seen", { title: "Sedd" }, svg(ICON.check)) : null);
    }

    function tonightCard(t) {
      return h("button.tonight", { type: "button", onclick: () => openDetail({ tonight: true }) },
        poster(t, "thumb"),
        h("div", h("div.tonight-label", "Kvällens film"), h("div.tonight-title", t.title),
          h("div.tonight-sub", (t.year ? t.year + " · " : "") + (t.source === "bubblare" ? "från bubblarna" : "från brädet") + " · " + fmtDate(t.at))));
    }

    async function reload() {
      board = await api("GET", bapi("/board"));
      render();
    }

    // ---- Slumpa: sweep across hidden tiles, land on the server's pick ----
    async function randomPick() {
      if (busy) return;
      busy = true;
      slumpa.disabled = true;
      try {
        const { tile_id } = await api("POST", bapi("/board/random"));
        const tile = board.tiles.find((t) => t.id === tile_id);
        const els = [...grid.querySelectorAll(".tile.is-hidden")];
        const target = grid.querySelector('[data-id="' + tile_id + '"]');
        if (!reducedMotion() && els.length > 1) {
          let delay = 45;
          for (let i = 0; i < 16; i++) {
            const el = els[Math.floor(Math.random() * els.length)];
            el.classList.add("is-sweep");
            haptic(3);
            await wait(delay);
            el.classList.remove("is-sweep");
            delay *= 1.16;
          }
        }
        target.classList.add("is-picked");
        target.scrollIntoView({ block: "center", behavior: reducedMotion() ? "auto" : "smooth" });
        haptic([12, 30, 12]);
        await wait(reducedMotion() ? 150 : 650);
        target.classList.remove("is-picked");
        openScratch(tile);
      } catch (e) {
        toast(e.message, "error");
      } finally {
        busy = false;
        slumpa.disabled = board.tiles.every((t) => t.revealed);
      }
    }

    // ---- Scratch card ----
    function openScratch(tile) {
      let revealed = null;   // {film, poster_large}
      let revealing = null;  // promise
      let done = false;
      const img = h("img", { alt: "" });
      const canvas = h("canvas", { "aria-hidden": "true" });
      const card = h("div.scratch-card", h("div.scratch-loading", "Skrapa"), img, canvas);
      const hint = h("p.scratch-hint", "Skrapa med fingret eller musen.");
      const after = h("div", { style: "display:grid;gap:10px;width:100%" });
      const all = h("button.btn-quiet", { type: "button" }, "Skrapa fram allt direkt");
      const s = sheet({ cls: "scratch", label: "Skrapa bricka " + tile.n, onClose: () => { if (revealed) reload(); } });
      s.body.append(h("div.scratch-wrap", card, hint, after, all));

      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      let W, H, dpr;

      function startReveal() {
        if (!revealing) {
          revealing = api("POST", bapi("/board/tiles/" + tile.id + "/reveal")).then((r) => {
            revealed = r;
            img.src = r.poster_large || r.film.poster || "";
            if (!img.src) card.querySelector(".scratch-loading").textContent = r.film.title;
            return r;
          }).catch((e) => {
            hint.textContent = e.message;
            hint.style.color = "#f6b8a6";
            throw e;
          });
        }
        return revealing;
      }

      async function finish() {
        if (done) return;
        done = true;
        let r;
        try { r = await startReveal(); } catch (e) { return; }
        card.classList.add("is-done");
        haptic([30, 60, 90]);
        all.remove();
        hint.replaceWith(h("h2.scratch-reveal-title", r.film.title));
        after.append(
          h("p.muted", { style: "margin:0;text-align:center" }, sub(r.film)),
          h("button.btn", { type: "button", onclick: () => { s.close(); openDetail({ tile: tile.id }); } }, "Visa detaljer"));
      }

      all.addEventListener("click", () => { startReveal().catch(() => {}); finish(); });

      requestAnimationFrame(async () => {
        const rect = canvas.getBoundingClientRect();
        dpr = Math.min(window.devicePixelRatio || 1, 2);
        W = canvas.width = Math.round(rect.width * dpr);
        H = canvas.height = Math.round(rect.height * dpr);
        try { await document.fonts.load('800 20px "Big Shoulders"'); } catch (e) { /* fallback font */ }
        drawFoil(ctx, W, H, dpr, tile.icon, tile.n);
      });

      let drawing = false, last = null, moves = 0, lastBuzz = 0;
      const pt = (e) => {
        const r = canvas.getBoundingClientRect();
        return { x: (e.clientX - r.left) * (W / r.width), y: (e.clientY - r.top) * (H / r.height) };
      };
      canvas.addEventListener("pointerdown", (e) => {
        if (done) return;
        e.preventDefault();
        canvas.setPointerCapture(e.pointerId);
        drawing = true;
        last = pt(e);
        startReveal().catch(() => {});
        scratch(last, last);
      });
      canvas.addEventListener("pointermove", (e) => {
        if (!drawing || done) return;
        const p = pt(e);
        scratch(last, p);
        last = p;
        const now = performance.now();
        if (now - lastBuzz > 110) { haptic(4); lastBuzz = now; }
        if (++moves % 8 === 0 && cleared() >= 0.55) finish();
      });
      const stop = () => { drawing = false; if (!done && cleared() >= 0.55) finish(); };
      canvas.addEventListener("pointerup", stop);
      canvas.addEventListener("pointercancel", stop);

      function scratch(a, b) {
        ctx.globalCompositeOperation = "destination-out";
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        ctx.lineWidth = W * 0.14;
        ctx.beginPath();
        ctx.moveTo(a.x, a.y);
        ctx.lineTo(b.x + 0.01, b.y);
        ctx.stroke();
      }
      function cleared() {
        if (!W) return 0;
        const d = ctx.getImageData(0, 0, W, H).data;
        let clear = 0, total = 0;
        for (let i = 3; i < d.length; i += 4 * 23) { total++; if (d[i] < 32) clear++; }
        return clear / total;
      }
    }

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
      ctx.font = "800 " + 34 * dpr + 'px "Big Shoulders", sans-serif';
      ctx.textBaseline = "top";
      ctx.fillText(String(n).padStart(2, "0"), 24 * dpr, 22 * dpr);
      ctx.font = "700 " + 15 * dpr + 'px "Big Shoulders", sans-serif';
      ctx.textAlign = "center";
      if ("letterSpacing" in ctx) ctx.letterSpacing = 4 * dpr + "px";
      ctx.fillText("SKRAPA HÄR", W / 2, H - 44 * dpr);
      ctx.font = "600 " + 12 * dpr + 'px "Big Shoulders", sans-serif';
      ctx.fillText(ic.label.toUpperCase(), W / 2, H * 0.43 + size / 2 + 14 * dpr);
    }

    // ---- Detail sheet ----
    async function openDetail(ctx) {
      const s = sheet({ label: "Filmdetaljer" });
      s.body.append(h("div.spinner"));
      let f;
      try {
        if (ctx.tonight) {
          const r = await api("GET", bapi("/tonight"));
          f = r.tonight;
        } else {
          f = await api("GET", bapi("/board/tiles/" + ctx.tile));
        }
      } catch (e) {
        s.body.replaceChildren(h("p.alert", e.message));
        return;
      }
      if (!f) { s.close(); return; }
      renderDetail(s, f, ctx);
    }

    function renderDetail(s, f, ctx) {
      const meta = [];
      if (f.year) meta.push(f.year);
      if (f.runtime) meta.push(Math.floor(f.runtime / 60) + " h " + (f.runtime % 60) + " min");
      if (f.genres && f.genres.length) meta.push(f.genres.join(", "));
      const kids = [
        h("div.detail-hero",
          f.poster ? h("img.detail-poster", { src: f.poster, alt: "Affisch: " + f.title }) : h("div.detail-poster"),
          h("div",
            ctx.tonight ? h("p.eyebrow", "Kvällens film") : null,
            h("h2.detail-title", f.title),
            f.original_title ? h("p.detail-orig", f.original_title) : null,
            h("p.detail-meta", meta.map((m) => h("span", String(m)))))),
      ];
      if (f.chosen_by) {
        kids.push(h("p.chosen", { style: "margin-top:16px" }, "Valdes av ", h("strong", f.chosen_by)));
      }
      if (f.ratings && f.ratings.length) {
        kids.push(h("section.detail-section", h("h3", "Betyg"), h("div.ratings", f.ratings.map((r) => {
          const val = r.max === 100 ? Math.round(r.value) + "" : (Math.round(r.value * 10) / 10).toLocaleString("sv-SE");
          const inner = [h("span.rating-val", val), h("span.rating-max", r.source === "tomatoes" || r.source === "popcorn" ? "%" : " / " + r.max), h("span.rating-src", r.label)];
          return r.url ? h("a.rating", { href: r.url, target: "_blank", rel: "noopener" }, inner) : h("div.rating", inner);
        }))));
      }
      if (f.overview) kids.push(h("section.detail-section", h("h3", "Handling"), h("p.overview", f.overview)));
      kids.push(providersSection(f));
      const links = h("div.btn-row");
      if (f.trailer_url) links.append(h("a.btn-ghost", { href: f.trailer_url, target: "_blank", rel: "noopener" }, svg(ICON.play), "Trailer"));
      if (f.imdb_url) links.append(h("a.btn-quiet", { href: f.imdb_url, target: "_blank", rel: "noopener" }, "IMDb"));
      links.append(h("a.btn-quiet", { href: f.tmdb_url, target: "_blank", rel: "noopener" }, "TMDB"));
      kids.push(h("section.detail-section", links));
      kids.forEach((k) => k && k.querySelectorAll && k.querySelectorAll("a.btn-ghost svg").forEach((x) => x.setAttribute("style", "width:18px;height:18px;fill:currentColor")));
      kids.push(seenSection(s, f, ctx));
      if (ctx.tile && !f.seen) {
        kids.push(h("div.detail-actions",
          h("button.btn-ghost", { type: "button", onclick: () => swapFlow(s, f, ctx.tile) }, svg(ICON.swap), "Byt ut"),
          h("p.muted", { style: "margin:0;font-size:13px;text-align:center" }, "Inte sugen? Filmen täcks över igen och en bubblare tar dess plats ikväll.")));
      }
      s.body.replaceChildren(...kids.filter(Boolean));
    }

    function providersSection(f) {
      const p = f.providers || {};
      const groups = [["Streama", p.flatrate], ["Hyr", p.rent], ["Köp", p.buy]].filter(([, l]) => l && l.length);
      const sec = h("section.detail-section", h("h3", "Se den i Sverige"));
      if (!groups.length) {
        sec.append(h("p.muted", { style: "margin:0" }, "Inga tjänster hittades för Sverige."));
        return sec;
      }
      for (const [label, list] of groups) {
        sec.append(h("div.provider-kind", label), h("div.providers", list.map((x) =>
          h("span.provider", x.logo ? h("img", { src: x.logo, alt: "" }) : null, x.name))));
      }
      if (p.link) sec.append(h("p", { style: "margin:10px 0 0;font-size:13px" }, h("a", { href: p.link, target: "_blank", rel: "noopener" }, "Alla alternativ"), h("span.muted", " · data från JustWatch")));
      return sec;
    }

    function seenSection(s, f, ctx) {
      const sec = h("section.detail-section", h("h3", "Vi har sett den"));
      if (!f.seen) {
        const b = h("button.btn-ghost", { type: "button" }, svg(ICON.eye), "Vi har sett den");
        b.addEventListener("click", async () => {
          try {
            await api("POST", "/api/seen", { tmdb_id: f.tmdb_id });
            f.seen = { mine: 0, theirs: 0, both: false };
            haptic(15);
            renderDetail(s, f, ctx);
            reload();
          } catch (e) { toast(e.message, "error"); }
        });
        sec.append(b);
        return sec;
      }
      sec.append(h("p.muted", { style: "margin:0 0 10px;font-size:14px" }, "Ditt betyg, hemligt tills båda har satt sitt:"));
      const row = h("div.score-row", { role: "group", "aria-label": "Ditt betyg 1 till 10" });
      for (let i = 1; i <= 10; i++) {
        const b = h("button.score", { type: "button", "aria-pressed": String(f.seen.mine === i), "aria-label": "Betyg " + i }, String(i));
        b.addEventListener("click", async () => {
          try {
            const r = await api("PUT", "/api/seen/" + f.tmdb_id + "/rating", { score: i });
            const me = r.items.find((x) => x.tmdb_id === f.tmdb_id);
            if (me) f.seen = { mine: me.mine, theirs: me.theirs, both: me.both };
            haptic(8);
            renderDetail(s, f, ctx);
          } catch (e) { toast(e.message, "error"); }
        });
        row.append(b);
      }
      sec.append(row);
      if (f.seen.both) {
        sec.append(h("div.seen-scores", h("span.seen-score", h("b", String(f.seen.mine)), "du"),
          h("span.seen-score", h("b", String(f.seen.theirs)), f.other_name || "den andra")));
      } else if (f.seen.mine) {
        sec.append(h("p.muted", { style: "margin:10px 0 0;font-size:14px" }, "Väntar på " + (f.other_name || "den andra") + "s betyg."));
      }
      return sec;
    }

    // ---- Byt ut ----
    async function swapFlow(s, f, tileId) {
      s.body.replaceChildren(h("div.spinner"));
      let pool;
      try { pool = (await api("GET", bapi("/pool"))).items; }
      catch (e) { s.body.replaceChildren(h("p.alert", e.message)); return; }
      let chosen = null;
      const go = h("button.btn", { type: "button", disabled: true }, "Byt till vald bubblare");
      const rnd = h("button.btn-ghost", { type: "button" }, svg(ICON.dice, "dice"), "Slumpa bubblare");
      const cards = pool.map((c) => {
        const b = h("button.pcard", { type: "button", "aria-pressed": "false" }, poster(c), h("span.pcard-title", c.title), h("span.pcard-sub", c.year || ""));
        b.addEventListener("click", () => {
          chosen = c;
          cards.forEach((x) => { x.classList.remove("is-chosen"); x.setAttribute("aria-pressed", "false"); });
          b.classList.add("is-chosen");
          b.setAttribute("aria-pressed", "true");
          go.disabled = false;
          go.textContent = "Byt till ”" + c.title + "”";
        });
        return b;
      });
      const doSwap = async (id) => {
        go.disabled = rnd.disabled = true;
        try {
          const r = await api("POST", bapi("/board/tiles/" + tileId + "/swap"), id ? { tmdb_id: id } : {});
          haptic([20, 40, 80]);
          showTonight(s, r.tonight);
          reload();
        } catch (e) {
          toast(e.message, "error");
          go.disabled = !chosen; rnd.disabled = false;
        }
      };
      go.addEventListener("click", () => chosen && doSwap(chosen.tmdb_id));
      rnd.addEventListener("click", () => doSwap(0));
      const kids = [h("h2.h2.sheet-title", "Byt ut ”" + f.title + "”"),
        h("p.overview", "”" + f.title + "” täcks över igen och flyttas till en ny dold plats. Den kan dyka upp en annan kväll. Välj en bubblare som blir kvällens film.")];
      if (!pool.length) {
        kids.push(h("div.note", { style: "margin-top:16px" }, "Det finns inga bubblare. ", h("a", { href: page("bubblare") }, "Lägg till några först.")));
      } else {
        kids.push(h("div.detail-actions", rnd), h("h3.h3", { style: "margin:22px 0 12px" }, "Eller välj själva"),
          h("div.grid-cards", cards), h("div.detail-actions", go));
      }
      kids.push(h("button.btn-quiet", { type: "button", style: "margin-top:14px", onclick: () => openDetailInto(s, tileId) }, "← Tillbaka"));
      s.body.replaceChildren(...kids);
    }

    async function openDetailInto(s, tileId) {
      try { renderDetail(s, await api("GET", bapi("/board/tiles/" + tileId)), { tile: tileId }); }
      catch (e) { s.close(); }
    }

    function showTonight(s, f) {
      s.body.replaceChildren(
        h("div.scratch-wrap",
          h("p.eyebrow", { style: "margin:8px 0 0" }, "Kvällens film"),
          h("div.scratch-card.is-done", f.poster_large ? h("img", { src: f.poster_large, alt: "" }) : null),
          h("h2.scratch-reveal-title", f.title),
          h("p.muted", { style: "margin:0;text-align:center" }, sub(f)),
          h("button.btn", { type: "button", style: "width:100%", onclick: () => { s.close(); openDetail({ tonight: true }); } }, "Visa detaljer")));
    }

    function wait(ms) { return new Promise((r) => setTimeout(r, ms)); }

    render();
  });
})();
