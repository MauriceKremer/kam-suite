(function () {
  // Keep the theme shared between the app and the manuals: one cookie drives both.
  // The app pages also set the attribute server-side; this only fills the gap.
  if (!document.documentElement.getAttribute("data-theme")) {
    var m = document.cookie.match(/(?:^|;\s*)kammon_theme=(dark|light)(?:;|$)/);
    if (m) document.documentElement.setAttribute("data-theme", m[1]);
  }
  var button = document.getElementById("theme-toggle");
  if (!button) return;
  function current() {
    var set = document.documentElement.getAttribute("data-theme");
    if (set) return set;
    return window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  function label(theme) {
    // The icon shows the mode in effect; the name carries it for a screen reader
    // (the sprite lives in web/static/icons.md).
    var icon = '<svg class="icon" aria-hidden="true"><use href="/static/icons.svg#' +
      (theme === "light" ? "sun" : "moon") + '"></use></svg>';
    if (button.innerHTML !== icon) {
      button.innerHTML = icon;
    }
    var text = theme === "light"
      ? (window.i18n && window.i18n("lightMode", "Light mode"))
      : (window.i18n && window.i18n("darkMode", "Dark mode"));
    button.setAttribute("aria-label", text);
    button.title = text;
    button.setAttribute("aria-pressed", String(theme === "light"));
  }
  label(current());
  button.addEventListener("click", function () {
    var next = current() === "light" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", next);
    document.cookie = "kammon_theme=" + next + "; Path=/; Max-Age=31536000; SameSite=Lax";
    label(next);
  });
})();