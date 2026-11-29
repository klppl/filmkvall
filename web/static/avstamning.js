// Fas 2: shared films, hidden proposals per slot, and the public draw.
(function () {
  "use strict";
  const { api, bapi, page, h, svg, ICON, toast, haptic, sheet, confirmSheet, poster, sub, searchBox, mount, reducedMotion } = window.FK;

  mount(async (app) => {
    let st = await api("GET", bapi("/state"));
    if (st.phase === "collect") {
      app.replaceChildren(h("div.note", h("strong", "Inte än. "), "Avstämningen börjar när båda har låst sina listor."),
        h("p", { style: "margin-top:16px" }, h("a.btn-ghost", { href: page("samla") }, "Till min lista")));
      return;
    }
    let r = await api("GET", bapi("/recon"));
    let seenDraws = r.draws.length;
    render(false);

    function render(animate) {
      const kids = [];
      // Shared films (allowed to be shown to both).
      kids.push(h("section",
        h("h2.h2", r.shared.length === 0 ? "Inga gemensamma val" : r.shared.length === 1 ? "Ni valde 1 film gemensamt" : "Ni valde " + r.shared.length + " filmer gemensamt"),
        r.shared.length
          ? h("div.shared-row", r.shared.map((c) => h("figure", poster(c, "thumb"), h("figcaption", c.title))))
          : h("p.muted", "Era huvudlistor hade ingen film gemensamt, så brädet byggdes direkt.")));

      if (r.phase === "reconcile") {
        kids.push(proposalsSection());
      }
      if (r.draws.length) kids.push(drawsSection(animate));
      if (r.phase === "board") {
        kids.push(h("section.note", h("strong", "Brädet är klart. "), (r.size || 50) + " dolda filmer väntar.",
          h("div", { style: "margin-top:14px" }, h("a.btn", { href: page("bradet") }, "Till skrapbrädet"))));
      }
      app.replaceChildren(...kids);
    }

    function proposalsSection() {
      const open = r.open_slots;
      const filled = open.filter((s) => r.mine[s]).length;
      const head = h("div",
        h("h2.h2", r.round > 1 ? "Omgång " + r.round + ": " + open.length + " plats" + (open.length === 1 ? "" : "er") + " kvar" : open.length + " lediga platser"),
        h("p.lede", { style: "margin-top:0" }, r.submitted
          ? "Dina förslag är inskickade. Lottningen sker när båda har skickat in. Sidan uppdateras av sig själv."
          : "För varje gemensam film blir en plats ledig. Föreslå en ny film per plats, från dina bubblare eller via sök. Ni ser inte varandras förslag förrän båda har skickat in."));
      const slots = h("div.slots", open.map((slot, i) => {
        const c = r.mine[String(slot)];
        const el = h("div.slot" + (c ? ".is-filled" : ""),
          h("span.slot-num", String(i + 1)),
          c ? h("div", h("div.row-title", c.title), h("div.row-sub", sub(c))) : h("span.slot-empty-label", "Ingen film vald"));
        if (!r.submitted) {
          el.append(c
            ? h("button.btn-quiet", { type: "button", onclick: () => pick(slot, i + 1) }, "Byt")
            : h("button.btn-ghost", { type: "button", onclick: () => pick(slot, i + 1) }, "Välj"));
        } else {
          el.append(h("span.chip.chip-sage", "Inskickad"));
        }
        return el;
      }));
      const kids = [head, slots];
      if (!r.submitted) {
        const btn = h("button.btn", { type: "button", disabled: filled < open.length }, "Skicka in förslag");
        btn.addEventListener("click", submit);
        kids.push(h("div.lockbar", btn, h("span.muted", { style: "font-size:14px" }, filled + " av " + open.length + " valda. Du kan inte ändra efter inskick.")));
      }
      return h("section", kids);
    }

    function pick(slot, label) {
      const s = sheet({ label: "Välj film för plats " + label });
      const err = h("p.alert", { hidden: true, role: "alert" });
      const choose = async (c) => {
        err.hidden = true;
        try {
          r = await api("PUT", bapi("/recon/proposals/" + slot), { tmdb_id: c.tmdb_id });
          haptic(10);
          s.close();
          render(false);
        } catch (e) {
          err.textContent = e.message;
          err.hidden = false;
          throw e;
        }
      };
      const cands = r.candidates;
      s.body.append(h("h2.h2.sheet-title", "Plats " + label), err);
      if (cands.length) {
        s.body.append(h("h3.h3", { style: "margin:16px 0 10px" }, "Dina bubblare"),
          h("div.grid-cards", cands.map((c) => {
            const b = h("button.pcard", { type: "button" }, poster(c), h("span.pcard-title", c.title), h("span.pcard-sub", c.year || ""));
            b.addEventListener("click", () => choose(c).catch(() => {}));
            return b;
          })));
      }
      const sb = searchBox({ placeholder: "Sök en annan film…", actionLabel: "Föreslå ", isAdded: () => false,
        onPick: async (c) => { await choose(c); } });
      s.body.append(h("h3.h3", { style: "margin:22px 0 10px" }, "Eller sök"), sb.root);
      if (!cands.length) setTimeout(() => sb.input.focus(), 50);
    }

    async function submit() {
      const ok = await confirmSheet("Skicka in?", "Dina förslag låses. När båda har skickat in lottas varje plats.", "Skicka in");
      if (!ok) return;
      try {
        r = await api("POST", bapi("/recon/submit"));
        haptic([15, 30, 15]);
        const fresh = r.draws.length > seenDraws;
        seenDraws = r.draws.length;
        render(fresh);
      } catch (e) { toast(e.message, "error"); }
    }

    function side(card, who, win, right) {
      return h("div.draw-side" + (win ? ".is-win" : "") + (right ? ".right" : ""),
        poster(card, "thumb"),
        h("div", h("div.draw-who", who), h("div.draw-title", card ? card.title : "–")));
    }

    function drawsSection(animate) {
      const rounds = {};
      for (const d of r.draws) (rounds[d.round] = rounds[d.round] || []).push(d);
      const out = [h("h2.h2", "Lottningen")];
      for (const [round, list] of Object.entries(rounds)) {
        if (Object.keys(rounds).length > 1) out.push(h("h3.h3", { style: "margin:18px 0 10px" }, "Omgång " + round));
        out.push(h("div.draws", list.map((d, i) => {
          let label;
          if (d.outcome === "same") label = h("span.chip.chip-foil", "Samma film!");
          else if (d.outcome === "auto") label = h("span.chip", "Den andra fanns redan i potten");
          else if (d.outcome === "reopen") label = h("span.chip.chip-ember", "Båda fanns redan – ny omgång");
          else label = h("span.chip", d.won_by === "me" ? "Lotten föll på dig" : "Lotten föll på " + (r.other_name || "den andra"));
          const el = h("div.draw" + (animate ? ".is-new" : ""),
            { style: animate && !reducedMotion() ? "animation-delay:" + i * 0.18 + "s" : null },
            side(d.mine, "Du", d.won_by === "me" || d.won_by === "both", false),
            h("span.draw-vs", "vs"),
            side(d.theirs, r.other_name || "Den andra", d.won_by === "them" || d.won_by === "both", true));
          return h("div", el, h("div", { style: "margin:6px 0 0 4px" }, label));
        })));
      }
      out.push(h("p.muted", { style: "font-size:14px;margin-top:12px" }, "Förlorarna i lottningen hamnar bland bubblarna."));
      return h("section", out);
    }

    // Poll while waiting on the other person.
    setInterval(async () => {
      if (r.phase !== "reconcile" || !r.submitted) return;
      try {
        const n = await api("GET", bapi("/recon"));
        if (n.draws.length !== r.draws.length || n.phase !== r.phase || n.round !== r.round) {
          r = n;
          const fresh = r.draws.length > seenDraws;
          seenDraws = r.draws.length;
          render(fresh);
          if (fresh) haptic([20, 40, 20]);
        }
      } catch (e) { /* keep polling */ }
    }, 8000);
  });
})();
