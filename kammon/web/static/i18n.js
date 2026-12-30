// Client strings from the server-rendered #i18n JSON island (PLAN-I18n.md, D74). The
// literal English answers stand in when the island is missing or a key is absent, so a
// script never shows a blank wording. Every consumer script calls window.i18n(key, english).
(function () {
  var messages = {};
  var island = document.getElementById("i18n");
  if (island) {
    try {
      var parsed = JSON.parse(island.textContent);
      if (parsed && typeof parsed === "object") messages = parsed;
    } catch (err) {
      messages = {};
    }
  }
  window.i18n = function (key, english) {
    var value = messages[key];
    return typeof value === "string" && value !== "" ? value : english;
  };
})();

// Picking a language applies at once (MON-L10n-5): the select submits its own form, the
// server sets the cookie and sends the visitor back to the page they were reading.
document.querySelectorAll("[data-lang-select]").forEach(function (select) {
  select.addEventListener("change", function () {
    select.form.submit();
  });
});

// The header's language menu is a details element, which stays open on an outside click.
document.addEventListener("click", function (evt) {
  document.querySelectorAll("details.lang-menu[open]").forEach(function (menu) {
    if (!menu.contains(evt.target)) menu.open = false;
  });
});
