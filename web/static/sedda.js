// Watched films with private ratings, plus the swap log.
(function () {
  "use strict";
  const { api, h, toast, poster, mount, fmtDate, fmtScore, scoreRow } = window.FK;

  mount(async (app) => {
    let seen = await api("GET", "/api/seen");
    let hist = await api("GET", "/api/history").catch(() => ({ swaps: [] }));
    const list = h("div.seen-list");
    app.replaceChildren(h("section", list),
      h("section.section", h("h2.h2", "Kvällsloggen"),
        hist.swaps.length ? h("ul.log", hist.swaps.map((e) => h("li",
          h("span.strike", e.rejected ? e.rejected.title : "?"), h("span", "→"), h("strong", e.chosen ? e.chosen.title : "?"),
          e.by ? h("span.muted", "(" + e.by + ")") : null, e.board ? h("span.muted", "· " + e.board) : null, h("time", fmtDate(e.at)))))
          : h("p.muted", "Inga byten ännu. När ni byter ut en film från brädet syns det här.")));

    function render() {
      if (!seen.items.length) {
        list.replaceChildren(h("div.empty", "Inga sedda filmer ännu. Tryck ”Vi har sett den” på en skrapad film."));
        return;
      }
      list.replaceChildren(...seen.items.map((it) => {
        const row = scoreRow(it.mine, "Ditt betyg för " + it.title + ", 1 till 10 i halva steg", async (score) => {
          try { seen = await api("PUT", "/api/seen/" + it.tmdb_id + "/rating", { score }); render(); }
          catch (e) { toast(e.message, "error"); }
        });
        const scores = it.both
          ? h("div.seen-scores", h("span.seen-score", h("b", fmtScore(it.mine)), "du"),
            h("span.seen-score", h("b", fmtScore(it.theirs)), seen.other_name || "Filmkompis"),
            h("span.seen-score", h("b", fmtScore((it.mine + it.theirs) / 2)), "snitt"))
          : h("p.muted", { style: "margin:8px 0 0;font-size:13px" }, it.mine ? (seen.other_name ? "Väntar på " + seen.other_name + "s betyg." : "Väntar på din filmkompis betyg.") : "Sätt ditt betyg – det är hemligt tills båda har betygsatt.");
        return h("article.seen-item", poster(it, "thumb"),
          h("div", h("h3.h3", it.title), h("p.muted", { style: "margin:2px 0 10px;font-size:13px" }, (it.year ? it.year + " · " : "") + "sedd " + fmtDate(it.seen_at)),
            row, scores));
      }));
    }
    render();
  });
})();
