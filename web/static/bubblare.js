// Shared bubblare pool: visible to both once the board exists.
(function () {
  "use strict";
  const { api, bapi, h, toast, poster, searchBox, mount } = window.FK;

  mount(async (app) => {
    let pool;
    try { pool = (await api("GET", bapi("/pool"))).items; }
    catch (e) {
      app.replaceChildren(h("div.note", h("strong", "Inte än. "), "Bubblarlistan blir gemensam när avstämningen är klar."));
      return;
    }
    const grid = h("div.grid-cards");
    const count = h("h2.h2");
    const sb = searchBox({
      placeholder: "Lägg till en bubblare…",
      isAdded: (c) => pool.some((p) => p.tmdb_id === c.tmdb_id),
      onPick: async (c) => {
        pool = (await api("POST", bapi("/pool"), { tmdb_id: c.tmdb_id })).items;
        render();
        toast("”" + c.title + "” är nu en bubblare");
      },
    });
    app.replaceChildren(h("section", sb.root), h("section.section", count, grid));
    function render() {
      count.textContent = pool.length === 1 ? "1 bubblare" : pool.length + " bubblare";
      grid.replaceChildren(...(pool.length ? pool.map((c) =>
        h("div.pcard", poster(c), h("span.pcard-title", c.title), h("span.pcard-sub", c.year || ""))) : [h("div.empty", "Inga bubblare än. Sök och lägg till ovan.")]));
    }
    render();
  });
})();
