// Copy buttons for the invite link (and the admin's one-time secrets).
(function () {
  "use strict";
  document.addEventListener("click", async (e) => {
    const btn = e.target.closest("[data-copy]");
    if (!btn) return;
    const input = btn.parentElement.querySelector("[data-invite-url]");
    if (!input) return;
    try {
      await navigator.clipboard.writeText(input.value);
    } catch (err) {
      input.select(); // fall back to a selected field the user can copy
      return;
    }
    const label = btn.textContent;
    btn.textContent = "Kopierad";
    setTimeout(() => { btn.textContent = label; }, 1800);
  });
  for (const input of document.querySelectorAll("[data-invite-url]")) {
    input.addEventListener("focus", () => input.select());
  }
})();
