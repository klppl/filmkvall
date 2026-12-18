// Shared bubblare pool. The reserves are hidden like the board: you see how
// many there are, never which films. One is scratched forward in a swap.
(function () {
  "use strict";
  const { api, bapi, h, toast, searchBox, mount } = window.FK;

  mount(async (app) => {
    let count;
    try { count = (await api("GET", bapi("/pool"))).count; }
    catch (e) {
      app.replaceChildren(h("div.note", h("strong", "Inte än. "), "Reserverna blir gemensamma när avstämningen är klar."));
      return;
    }
    const grid = h("div.board", { role: "img" });
    const heading = h("h2.h2");
    const empty = h("div.empty", "Inga reserver än. Sök och lägg till ovan.");
    const frame = h("div.board-frame", grid);
    const sb = searchBox({
      placeholder: "Lägg till en reserv…",
      onPick: async (c) => {
        count = (await api("POST", bapi("/pool"), { tmdb_id: c.tmdb_id })).count;
        render();
        toast("”" + c.title + "” är nu en reserv. Den göms bland de andra.");
      },
    });
    app.replaceChildren(h("section", sb.root),
      h("section.section", heading,
        h("p.muted", { style: "margin:0 0 14px" }, "Reserverna är dolda. När ni byter ut en film skrapar ni fram en av dem."),
        empty, frame));
    function render() {
      heading.textContent = count === 1 ? "1 reserv" : count + " reserver";
      grid.setAttribute("aria-label", heading.textContent + ", dolda");
      grid.replaceChildren(...Array.from({ length: count }, (_, i) =>
        h("span.tile.is-hidden", { style: "cursor:default" },
          h("span.tile-num", String(i + 1).padStart(2, "0")),
          h("span.tile-icon", window.genreSVG("film")))));
      frame.hidden = !count;
      empty.hidden = !!count;
    }
    render();
  });
})();
