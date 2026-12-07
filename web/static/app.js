// Shared helpers: API, DOM builder, toasts, sheets, search, haptics.
(function () {
  "use strict";

  // Board pages live under /b/{id}/; their API under /api/b/{id}/.
  const boardMatch = location.pathname.match(/^\/b\/(\d+)\//);
  const boardBase = boardMatch ? "/b/" + boardMatch[1] : "";
  const page = (p) => boardBase + "/" + p; // page("bradet") -> /b/3/bradet
  const bapi = (p) => "/api" + boardBase + p; // bapi("/list") -> /api/b/3/list

  async function api(method, url, body) {
    const opt = { method, headers: { Accept: "application/json" }, credentials: "same-origin" };
    if (body !== undefined) {
      opt.headers["Content-Type"] = "application/json";
      opt.body = JSON.stringify(body);
    }
    let res;
    try {
      res = await fetch(url, opt);
    } catch (e) {
      throw new Error("Ingen kontakt med servern.");
    }
    if (res.status === 401) {
      location.href = "/login";
      throw new Error("Inte inloggad.");
    }
    let data = null;
    try { data = await res.json(); } catch (e) { /* empty */ }
    if (!res.ok) throw new Error((data && data.error) || "Något gick fel.");
    return data;
  }

  // h("div.class#id", {attrs}, ...children)
  function h(sel, attrs, ...kids) {
    const m = sel.match(/^([a-z0-9]+)?((?:[.#][\w-]+)*)$/i);
    const el = document.createElement((m && m[1]) || "div");
    if (m && m[2]) {
      for (const part of m[2].match(/[.#][\w-]+/g)) {
        if (part[0] === ".") el.classList.add(part.slice(1));
        else el.id = part.slice(1);
      }
    }
    if (attrs && (typeof attrs !== "object" || attrs instanceof Node || Array.isArray(attrs))) {
      kids.unshift(attrs);
      attrs = null;
    }
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === false || v == null) continue;
      if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (k === "html") el.innerHTML = v;
      else if (v === true) el.setAttribute(k, "");
      else el.setAttribute(k, v);
    }
    for (const kid of kids.flat(Infinity)) {
      if (kid == null || kid === false) continue;
      el.appendChild(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }

  function svg(paths, cls) {
    const ns = "http://www.w3.org/2000/svg";
    const s = document.createElementNS(ns, "svg");
    s.setAttribute("viewBox", "0 0 24 24");
    s.setAttribute("aria-hidden", "true");
    if (cls) s.setAttribute("class", cls);
    for (const d of [].concat(paths)) {
      const p = document.createElementNS(ns, "path");
      p.setAttribute("d", d);
      s.appendChild(p);
    }
    return s;
  }

  const ICON = {
    plus: "M12 5v14M5 12h14",
    check: "M5 12.5l4.5 4.5L19 7.5",
    x: "M6 6l12 12M18 6L6 18",
    grip: ["M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01"],
    trash: ["M5 7h14M10 7V4.5h4V7M7 7l1 13h8l1-13"],
    search: ["M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 1 0 0-13z", "M15.5 15.5L20 20"],
    dice: ["M5 5h14v14H5z", "M9 9h.01M15 9h.01M12 12h.01M9 15h.01M15 15h.01"],
    swap: ["M4 8h13l-3-3M20 16H7l3 3"],
    play: ["M8 5.5v13l10-6.5z"],
    eye: ["M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z", "M12 9a3 3 0 1 0 0 6 3 3 0 1 0 0-6z"],
    up: "M12 19V5M6 11l6-6 6 6",
    down: "M12 5v14M6 13l6 6 6-6",
  };

  function toast(msg, kind) {
    const box = document.querySelector(".toasts");
    if (!box) return;
    const t = h("div.toast" + (kind === "error" ? ".is-error" : ""), msg);
    box.appendChild(t);
    setTimeout(() => t.remove(), kind === "error" ? 4200 : 2800);
  }

  function haptic(pattern) {
    try { if (navigator.vibrate) navigator.vibrate(pattern); } catch (e) { /* ignore */ }
  }

  const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  // Bottom sheet built on <dialog>. Returns {dialog, body, close}.
  function sheet(opts) {
    opts = opts || {};
    const body = h("div.sheet-body");
    const close = () => { if (d.open) d.close(); };
    const d = h("dialog.sheet" + (opts.cls ? "." + opts.cls : ""), { "aria-label": opts.label || "Dialog" },
      h("button.icon-btn.sheet-close", { type: "button", "aria-label": "Stäng", onclick: close }, svg(ICON.x)),
      h("div.sheet-scroll", { tabindex: "-1", autofocus: true }, h("div.sheet-grip"), body));
    d.addEventListener("click", (e) => { if (e.target === d) close(); });
    d.addEventListener("close", () => { d.remove(); if (opts.onClose) opts.onClose(); });
    document.body.appendChild(d);
    d.showModal();
    return { dialog: d, body, close };
  }

  // Promise-based confirm in our own style (no browser dialogs).
  function confirmSheet(title, text, okLabel, danger) {
    return new Promise((resolve) => {
      let answered = false;
      const s = sheet({ cls: "confirm", label: title, onClose: () => { if (!answered) resolve(false); } });
      s.body.append(
        h("h2.h2.sheet-title", title),
        h("p.overview", text),
        h("div.detail-actions",
          h("button" + (danger ? ".btn-ghost.btn-danger" : ".btn"), { type: "button", onclick: () => { answered = true; s.close(); resolve(true); } }, okLabel),
          h("button.btn-ghost", { type: "button", onclick: () => { answered = true; s.close(); resolve(false); } }, "Avbryt")));
    });
  }

  function poster(card, cls) {
    if (card && card.poster) return h("img" + (cls ? "." + cls : ""), { src: card.poster, alt: "", loading: "lazy", decoding: "async" });
    return h("div.thumb.thumb-empty" + (cls ? "." + cls : ""), svg(["M5 4h14v16H5z", "M5 9h14"]));
  }

  function sub(card) {
    const bits = [];
    if (card.year) bits.push(card.year);
    if (card.original_title) bits.push(card.original_title);
    return bits.join(" · ");
  }

  // Search-as-you-type box. opts: {placeholder, onPick(card) -> Promise, isAdded(card)}
  function searchBox(opts) {
    const input = h("input.input", { type: "search", placeholder: opts.placeholder || "Sök film…", autocomplete: "off",
      enterkeyhint: "search", "aria-label": opts.placeholder || "Sök film" });
    const list = h("ul.results", { "aria-live": "polite" });
    const root = h("div.search", svg(ICON.search, "search-icon"), input, list);
    let timer, seq = 0;
    async function run() {
      const q = input.value.trim();
      const my = ++seq;
      if (q.length < 2) { list.replaceChildren(); return; }
      list.replaceChildren(h("li.results-empty", "Söker…"));
      try {
        // On a board page the server also checks results against the board's genre lock.
        const data = await api("GET", "/api/search?q=" + encodeURIComponent(q) + (boardMatch ? "&b=" + boardMatch[1] : ""));
        if (my !== seq) return;
        render(data.results);
      } catch (e) {
        if (my === seq) list.replaceChildren(h("li.results-empty", e.message));
      }
    }
    function render(results) {
      if (!results.length) { list.replaceChildren(h("li.results-empty", "Inga träffar.")); return; }
      list.replaceChildren(...results.map((c) => {
        if (c.blocked) {
          return h("li.result.is-blocked", poster(c, "thumb"),
            h("div.result-meta", h("div.result-title", c.title), h("div.result-sub", sub(c)), h("div.result-blocked", c.blocked)),
            h("span"));
        }
        const added = opts.isAdded ? opts.isAdded(c) : false;
        const btn = h("button.add-btn", { type: "button", "aria-label": (added ? "Tillagd: " : (opts.actionLabel || "Lägg till ")) + c.title, disabled: added },
          svg(added ? ICON.check : ICON.plus));
        btn.addEventListener("click", async () => {
          btn.disabled = true;
          try {
            await opts.onPick(c);
            btn.replaceChildren(svg(ICON.check));
            haptic(10);
          } catch (e) {
            btn.disabled = false;
            toast(e.message, "error");
          }
        });
        return h("li.result", poster(c, "thumb"),
          h("div.result-meta", h("div.result-title", c.title), h("div.result-sub", sub(c))), btn);
      }));
    }
    input.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(run, 260); });
    input.addEventListener("keydown", (e) => { if (e.key === "Enter") { clearTimeout(timer); run(); } });
    return { root, input, clear() { input.value = ""; list.replaceChildren(); } };
  }

  function fmtDate(s) {
    if (!s) return "";
    const d = new Date(s.replace(" ", "T") + "Z");
    return d.toLocaleDateString("sv-SE", { day: "numeric", month: "short", year: "numeric" });
  }

  // Ratings are 1 to 10 in half points; shown with a decimal comma ("8,5").
  function fmtScore(n) {
    return Number(n).toLocaleString("sv-SE", { maximumFractionDigits: 1 });
  }

  // The 1–10 buttons plus a "+½" toggle that adds half a point to the chosen
  // number (not past 10). pick(score) sends the new score.
  function scoreRow(mine, label, pick) {
    const whole = Math.floor(mine), half = mine - whole === 0.5;
    const row = h("div.score-row", { role: "group", "aria-label": label });
    for (let i = 1; i <= 10; i++) {
      const b = h("button.score", { type: "button", "aria-pressed": String(whole === i), "aria-label": "Betyg " + i }, String(i));
      b.addEventListener("click", () => pick(i));
      row.append(b);
    }
    const hb = h("button.score.score-half", { type: "button", "aria-pressed": String(half),
      "aria-label": half ? "Ta bort halva poängen, betyg " + fmtScore(whole) : "Lägg till en halv poäng" + (whole ? ", betyg " + fmtScore(whole + 0.5) : ""),
      title: "Halv poäng" }, "+½");
    if (!whole || whole === 10) hb.disabled = true;
    hb.addEventListener("click", () => pick(half ? whole : whole + 0.5));
    row.append(hb);
    return row;
  }

  function mount(fn) {
    const app = document.getElementById("app");
    if (!app) return;
    Promise.resolve(fn(app)).catch((e) => {
      app.replaceChildren(h("p.alert", e.message));
    }).finally(() => app.removeAttribute("aria-busy"));
  }

  window.FK = { api, bapi, page, h, svg, ICON, toast, haptic, reducedMotion, sheet, confirmSheet, poster, sub, searchBox, fmtDate, fmtScore, scoreRow, mount };
})();
