// Fas 1: private list with search, drag-and-drop ordering and lock.
(function () {
  "use strict";
  const { api, bapi, page, h, svg, ICON, toast, haptic, confirmSheet, poster, sub, searchBox, mount } = window.FK;

  mount(async (app) => {
    let state = await api("GET", bapi("/state"));
    let data = await api("GET", bapi("/list"));
    const MAIN = data.main_size;
    const quotaBox = h("div.quotas", { "aria-label": "Brädets genrekrav för din huvudlista" });

    const search = searchBox({
      placeholder: "Sök film att lägga till…",
      isAdded: (c) => data.items.some((i) => i.tmdb_id === c.tmdb_id),
      onPick: async (c) => {
        data = await api("POST", bapi("/list"), { tmdb_id: c.tmdb_id });
        renderList();
        toast("”" + c.title + "” tillagd");
      },
    });
    const searchCol = h("section.samla-search", { "aria-label": "Sök" }, search.root);
    const listCol = h("section.samla-list", { "aria-label": "Din lista" });
    app.replaceChildren(searchCol, listCol);

    function progress() {
      const n = Math.min(data.items.length, MAIN);
      return [
        h("div.progress", h("span.progress-count.num", String(data.items.length)), h("span.progress-of", "/ " + MAIN),
          h("span.muted", data.items.length >= MAIN ? (data.items.length > MAIN ? "+ " + (data.items.length - MAIN) + " bubblare" : "fullt") : "kvar: " + (MAIN - data.items.length))),
        h("div.progress-bar", { role: "progressbar", "aria-valuemin": "0", "aria-valuemax": String(MAIN), "aria-valuenow": String(n), "aria-label": "Huvudlistan" },
          h("i", { style: "width:" + (n / MAIN) * 100 + "%" })),
      ];
    }

    const lockBtn = h("button.btn", { type: "button" }, "Lås min lista");
    lockBtn.addEventListener("click", lock);
    const lockHint = h("span.muted", { style: "font-size:14px" });
    function lockState() {
      const can = data.items.length >= MAIN && quotasMet();
      lockBtn.disabled = !can;
      lockHint.textContent = can ? "Låsningen är slutgiltig." : data.items.length < MAIN
        ? "Du kan låsa när du har minst " + MAIN + " filmer." : "Din huvudlista uppfyller inte brädets genrekrav än.";
    }

    // Quota meters: only ever about the caller's own main list.
    function quotasMet() { return (data.quotas || []).every((q) => q.have >= q.min); }
    function renderQuotas() {
      const qs = data.quotas || [];
      quotaBox.hidden = !qs.length;
      quotaBox.replaceChildren(...qs.map((q) => {
        const met = q.have >= q.min;
        const p = Math.min(1, q.have / q.min) * 100;
        return h("span.quota" + (met ? ".is-met" : ""), { title: "Minst " + q.min + " " + q.name + " bland dina " + MAIN + " översta" },
          h("i.quota-ring", { style: "--p:" + p + "%" }), q.name, h("b", Math.min(q.have, 999) + "/" + q.min));
      }));
    }

    function row(item, idx) {
      const locked = data.locked;
      const li = h("li.row" + (idx < MAIN ? ".is-main" : ""), { "data-id": item.tmdb_id },
        h("span.row-num", String(idx + 1)),
        poster(item, "thumb"),
        h("div", h("div.row-title", item.title), h("div.row-sub", sub(item))));
      if (!locked) {
        const handle = h("button.icon-btn.handle", { type: "button", "aria-label": "Flytta " + item.title + " (pil upp/ner)" }, svg(ICON.grip));
        handle.addEventListener("pointerdown", (e) => startDrag(e, li));
        handle.addEventListener("keydown", (e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            move(item.tmdb_id, e.key === "ArrowUp" ? -1 : 1);
          }
        });
        const del = h("button.icon-btn", { type: "button", "aria-label": "Ta bort " + item.title }, svg(ICON.trash));
        del.addEventListener("click", async () => {
          try {
            data = await api("DELETE", bapi("/list/" + item.tmdb_id));
            renderList();
          } catch (err) { toast(err.message, "error"); }
        });
        li.append(del, handle);
      } else {
        li.append(h("span"), h("span"));
      }
      return li;
    }

    let ul;
    function renderList(focusId) {
      ul = h("ol.list", { "aria-label": "Din rangordnade lista" });
      data.items.forEach((it, i) => {
        if (i === MAIN) ul.appendChild(h("li.divider", { role: "presentation" }, "Bubblare-kandidater"));
        ul.appendChild(row(it, i));
      });
      renderQuotas();
      const kids = [h("h2.h2", "Din lista"), ...progress(), quotaBox];
      if (data.locked) {
        kids.push(h("div.note", h("strong", "Listan är låst. "),
          state.phase === "collect" ? "Avstämningen börjar när båda har låst. Den här sidan uppdateras av sig själv." : "Avstämningen är igång.",
          state.phase !== "collect" ? h("div", { style: "margin-top:12px" }, h("a.btn", { href: page("avstamning") }, "Till avstämningen")) : null));
      }
      if (!data.items.length) {
        kids.push(h("div.empty", "Listan är tom. Sök efter en film och tryck på plus."));
      } else {
        kids.push(ul);
        if (data.items.length > MAIN && !data.locked) {
          kids.push(h("p.muted", { style: "font-size:14px" }, "Filmer under strecket är dina hemliga bubblare. De visas för den andra först efter avstämningen."));
        }
      }
      if (!data.locked) {
        kids.push(h("div.lockbar", lockBtn, lockHint));
        lockState();
      }
      listCol.replaceChildren(...kids);
      searchCol.hidden = data.locked;
      if (focusId) {
        const el = ul.querySelector('[data-id="' + focusId + '"] .handle');
        if (el) el.focus();
      }
    }

    async function lock() {
      const ok = await confirmSheet("Lås listan?", "Du kan inte ändra något efter att du har låst. De " + MAIN + " översta blir dina huvudval.", "Lås", false);
      if (!ok) return;
      try {
        state = await api("POST", bapi("/list/lock"));
        data = await api("GET", bapi("/list"));
        haptic([20, 40, 20]);
        if (state.phase !== "collect") { location.href = page("avstamning"); return; }
        renderList();
        poll();
      } catch (e) { toast(e.message, "error"); }
    }

    let saveTimer;
    function saveOrder(order) {
      clearTimeout(saveTimer);
      saveTimer = setTimeout(async () => {
        try { data = await api("PUT", bapi("/list/order"), { order }); renderQuotas(); lockState(); }
        catch (e) { toast(e.message, "error"); data = await api("GET", bapi("/list")); renderList(); }
      }, 350);
    }

    function move(id, dir) {
      const i = data.items.findIndex((x) => x.tmdb_id === id);
      const j = i + dir;
      if (i < 0 || j < 0 || j >= data.items.length) return;
      const items = data.items.slice();
      [items[i], items[j]] = [items[j], items[i]];
      data = Object.assign({}, data, { items });
      renderList(id);
      saveOrder(items.map((x) => x.tmdb_id));
    }

    // Pointer-based drag (mouse + touch) on the handle.
    function startDrag(e, li) {
      if (e.button !== undefined && e.button !== 0) return;
      e.preventDefault();
      const handle = e.currentTarget;
      handle.setPointerCapture(e.pointerId);
      const rows = () => [...ul.querySelectorAll(".row")];
      let startY = e.clientY;
      let offset = 0;
      li.classList.add("is-dragging");
      haptic(8);
      const onMove = (ev) => {
        offset = ev.clientY - startY;
        li.style.transform = "translateY(" + offset + "px)";
        const r = li.getBoundingClientRect();
        const mid = r.top + r.height / 2;
        const all = rows();
        const idx = all.indexOf(li);
        const prev = all[idx - 1], next = all[idx + 1];
        if (next && mid > next.getBoundingClientRect().top + next.offsetHeight / 2) {
          const h0 = next.getBoundingClientRect().top - li.getBoundingClientRect().top;
          next.after(li);
          startY += h0; offset -= h0;
          li.style.transform = "translateY(" + offset + "px)";
          haptic(4);
        } else if (prev && mid < prev.getBoundingClientRect().top + prev.offsetHeight / 2) {
          const h0 = li.getBoundingClientRect().top - prev.getBoundingClientRect().top;
          prev.before(li);
          startY -= h0; offset += h0;
          li.style.transform = "translateY(" + offset + "px)";
          haptic(4);
        }
      };
      const onUp = () => {
        handle.removeEventListener("pointermove", onMove);
        handle.removeEventListener("pointerup", onUp);
        handle.removeEventListener("pointercancel", onUp);
        li.classList.remove("is-dragging");
        li.style.transform = "";
        const order = rows().map((r) => Number(r.dataset.id));
        const byId = new Map(data.items.map((x) => [x.tmdb_id, x]));
        const changed = order.some((id, i) => data.items[i].tmdb_id !== id);
        data = Object.assign({}, data, { items: order.map((id) => byId.get(id)) });
        renderList();
        if (changed) saveOrder(order);
      };
      handle.addEventListener("pointermove", onMove);
      handle.addEventListener("pointerup", onUp);
      handle.addEventListener("pointercancel", onUp);
    }

    let polling = false;
    function poll() {
      if (polling || !data.locked || state.phase !== "collect") return;
      polling = true;
      setInterval(async () => {
        try {
          const st = await api("GET", bapi("/state"));
          if (st.phase !== "collect") location.href = page("avstamning");
        } catch (e) { /* keep polling */ }
      }, 15000);
    }

    renderList();
    poll();
  });
})();
