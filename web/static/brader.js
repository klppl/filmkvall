// /brader: the creator can delete a board after confirming.
(function () {
  "use strict";
  const { api, confirmSheet, toast } = window.FK;

  document.addEventListener("click", async (e) => {
    const btn = e.target.closest("[data-delete-board]");
    if (!btn || btn.disabled) return;
    const ok = await confirmSheet("Radera brädet?",
      "”" + btn.dataset.name + "” försvinner för er båda, med listor, lottning, rutor och reserver. Det går inte att ångra.",
      "Radera bräde", true);
    if (!ok) return;
    btn.disabled = true;
    try {
      await api("DELETE", "/api/b/" + btn.dataset.deleteBoard);
      location.href = "/brader";
    } catch (err) {
      btn.disabled = false;
      toast(err.message, "error");
    }
  });
})();
