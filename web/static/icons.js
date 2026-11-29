// Original genre icon set for the scratch layer (24×24 grid, stroked).
// The same path data draws inline SVG on tiles and Path2D on the canvas.
window.GENRE_ICONS = {
  scifi: { label: "Science fiction", d: [
    "M12 2.5c3 2.2 4.5 5.6 4.5 9.5v4.5h-9V12c0-3.9 1.5-7.3 4.5-9.5z",
    "M12 8.2a1.8 1.8 0 1 0 0 3.6 1.8 1.8 0 1 0 0-3.6z",
    "M7.5 13.5 5 16v3.5l2.5-1.5M16.5 13.5 19 16v3.5l-2.5-1.5",
    "M10.3 19.2c.3 1.1.9 1.9 1.7 2.3.8-.4 1.4-1.2 1.7-2.3"] },
  horror: { label: "Skräck", d: [
    "M6 20.5V10a6 6 0 0 1 12 0v10.5l-2-1.5-2 1.5-2-1.5-2 1.5-2-1.5z",
    "M9.5 10v1.6M14.5 10v1.6",
    "M10.3 15.2c1.1-.8 2.3-.8 3.4 0"] },
  comedy: { label: "Komedi", d: [
    "M12 3.5c1.2 0 1.9 1 1.9 2.6V12h-3.8V6.1c0-1.6.7-2.6 1.9-2.6z",
    "M10.1 12c-2.2 0-4.3 1.6-5.4 4.8 1.9-.7 3.5-.5 4.8.6",
    "M13.9 12c2.2 0 4.3 1.6 5.4 4.8-1.9-.7-3.5-.5-4.8-.6",
    "M10.1 12c-.3 3.2.3 6.1 1.9 8.5 1.6-2.4 2.2-5.3 1.9-8.5",
    "M12 3.5V2"] },
  drama: { label: "Drama", d: [
    "M12 3c3 4.2 5.2 7.3 5.2 10.5a5.2 5.2 0 0 1-10.4 0C6.8 10.3 9 7.2 12 3z",
    "M9.6 14.2a2.6 2.6 0 0 0 1.9 2.6"] },
  thriller: { label: "Thriller", d: [
    "M12 7.5a6.6 6.6 0 1 0 0 13.2 6.6 6.6 0 1 0 0-13.2z",
    "M10 3h4M12 3v4.5",
    "M12 14.1l3-2.6",
    "M18.2 6.6l1.6 1.6"] },
  crime: { label: "Kriminal", d: [
    "M5.3 8.6A7.5 7.5 0 0 1 19.2 10",
    "M7 11a5 5 0 0 1 10 0v1.5",
    "M9.5 11.2a2.5 2.5 0 0 1 5 0v2.6c0 2.2-.6 4-1.7 5.6",
    "M12 11.4v2.8c0 2.4-.8 4.5-2.3 6",
    "M7 14c0 2-.5 3.6-1.4 4.8",
    "M17 15.4c-.2 1.7-.7 3.1-1.5 4.4"] },
  action: { label: "Action", d: [
    "M12 2.5l1.8 5 4.7-2.6-2.1 4.9 5.1 1.2-4.6 2.5 3 4.3-5.2-.9L14 22l-2-4.6L10 22l-.7-5.1-5.2.9 3-4.3L2.5 11l5.1-1.2L5.5 4.9l4.7 2.6z",
    "M12 10.5v3"] },
  fantasy: { label: "Fantasy", d: [
    "M4 20.5 14.5 10",
    "M14.5 10l1.8-1.8 1.4 1.4-1.8 1.8z",
    "M17.5 2.5v3.2M15.9 4.1h3.2",
    "M20.5 9v2.4M19.3 10.2h2.4",
    "M9.5 3.5v2.4M8.3 4.7h2.4"] },
  animation: { label: "Animerat", d: [
    "M15.5 5.5a3.6 3.6 0 1 0 0 7.2 3.6 3.6 0 1 0 0-7.2z",
    "M3.5 19.5c2-5.8 4.4-8.7 8.4-9.4",
    "M3 21.5h18",
    "M3.5 7.5h4.5M3 10.5h3"] },
  romance: { label: "Romantik", d: [
    "M12 20.5s-7.5-4.6-7.5-10a4 4 0 0 1 7.5-2 4 4 0 0 1 7.5 2c0 5.4-7.5 10-7.5 10z",
    "M19 2.5v3M17.5 4h3"] },
  war: { label: "Krig", d: [
    "M4 15a8 8 0 0 1 16 0",
    "M2.5 15h19",
    "M7.5 15c0 3 2 4.6 4.5 4.6s4.5-1.6 4.5-4.6",
    "M8 9.6h8M10 6.8l1 2.8M14 6.8l-1 2.8"] },
  western: { label: "Western", d: [
    "M10 21V6a2 2 0 0 1 4 0v15",
    "M10 13.5H8a2 2 0 0 1-2-2V8.5",
    "M14 11h2a2 2 0 0 0 2-2V6.5",
    "M4.5 21h15"] },
  mystery: { label: "Mysterium", d: [
    "M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18z",
    "M12 7.5a2.6 2.6 0 0 0-1.3 4.9L9.9 16.8h4.2l-.8-4.4A2.6 2.6 0 0 0 12 7.5z"] },
  film: { label: "Film", d: [
    "M5 3.5h14v17H5z",
    "M8.5 3.5v17M15.5 3.5v17",
    "M5 7.5h3.5M5 12h3.5M5 16.5h3.5M15.5 7.5H19M15.5 12H19M15.5 16.5H19"] },
};

window.genreSVG = function (id, cls) {
  const ic = window.GENRE_ICONS[id] || window.GENRE_ICONS.film;
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  if (cls) svg.setAttribute("class", cls);
  for (const d of ic.d) {
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", d);
    svg.appendChild(p);
  }
  return svg;
};
