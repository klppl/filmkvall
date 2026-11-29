(function () {
  "use strict";

  const form = document.getElementById("name-form");
  const input = form.elements.namedItem("name");
  const save = form.querySelector("button");
  const error = document.getElementById("name-error");
  const success = document.getElementById("name-success");
  const topbarName = document.querySelector(".topbar-user .who");

  function clearFeedback() {
    error.textContent = "";
    success.textContent = "";
    input.removeAttribute("aria-invalid");
  }

  input.addEventListener("input", clearFeedback);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (save.disabled) return;
    clearFeedback();

    const name = input.value;
    const length = [...name.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, "")].length;
    if (/\p{Cc}/u.test(name)) {
      error.textContent = "Visningsnamnet får inte innehålla kontrolltecken.";
    } else if (length < 1 || length > 30) {
      error.textContent = "Visningsnamnet måste vara mellan 1 och 30 tecken.";
    }
    if (error.textContent) {
      input.setAttribute("aria-invalid", "true");
      input.focus();
      return;
    }

    save.disabled = true;
    input.readOnly = true;
    try {
      const user = await FK.api("PUT", "/api/me/name", { name });
      input.value = user.name;
      topbarName.textContent = user.name;
      success.textContent = "Visningsnamnet har sparats.";
    } catch (err) {
      error.textContent = err.message;
    } finally {
      input.readOnly = false;
      save.disabled = false;
    }
  });
  save.disabled = false;
})();
