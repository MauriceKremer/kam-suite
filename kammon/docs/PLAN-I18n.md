# Plan: KAMmon multi-language UI

**Status:** Proposed.
**Scope:** The KAMmon web UI becomes available in English, Dutch, German, French and Spanish at launch, with a documented path for community languages. Each visitor picks a language in the UI (a browser cookie); a node can set its own default in `kammon.yml`; an unset default follows the visitor's browser language. Requirements get ids in [requirements/I18n.md](requirements/I18n.md); decisions D73..D77 below go into [DECISIONS.md](DECISIONS.md) (D72 was taken by the message.view audit record, 2026-12-05).

## Goal

Every screen KAMmon serves (login, shell, all pages, admin forms, flash and error messages, staleness indicators, chart labels, aria-labels) renders in the chosen language. A language selector in the topbar (and on the login page) lets every visitor — including anonymous ones — pick from the shipped languages; the choice lives in a cookie exactly like the theme cookie. A node without an explicit default follows the visitor's browser language. English stays the source of truth; any missing translation falls back to English. The mechanism is compile-time Go string maps — no new dependency, no build step, no locale machinery.

## Language set (evidence: meshcore-info.eu group directory, 78 groups / 28 countries)

| Tier | Languages | Rationale |
|---|---|---|
| Launch | en (source), nl, de, fr, es | as requested. DE is by far the largest community (dozens of groups); NL, FR, ES are the requested set and each has active national groups. All four need only the vendored *latin* font subset, which is already in `web/static/fonts`. |
| Proposed next (`language` values ready to ship) | it, pl, cs, pt-BR | **it** — MeshCore Italia runs a national mesh and guides. **pl** — MeshCore Polska (6 200+ FB members) already translates the official MeshCore app, so translators demonstrably exist. **cs** — MeshCore ČR wiki + Telegram + national analyser. **pt-BR** — MeshCore Brasil actively requests localizations (precedent: WadaMesh added pt-BR on their ask). it and pt-BR are pure latin; pl and cs need a vendored *latin-ext* font subset (small, one extra woff2 per family). |
| Deliberately not offered | da, sv, nb, et, lv, el, ru, uk, … | Communities exist but are small or the translation surface would rot; English is fine for them. |

**Rule (D76):** a tier-2 language is added only when a named native maintainer volunteers to keep it current, and it ships complete or not at all — enforced by a test. A stale half-translation is worse than honest English.

## Boundaries

- The language is resolved per request, in this order: the visitor's `kammon_lang` cookie (when it names a shipped language) → the node's `language:` in `kammon.yml` (when set) → the best value of the browser's `Accept-Language` header among shipped languages → English. An absent or empty `language:` key therefore means *follow the visitor's browser*.
- The choice is per browser, not per account: it survives sessions and KAMmon restarts and is shared by all users of that browser. Per-account preferences would need the config-write path; not asked for.
- Keys are the English strings themselves (`{{tr "Overview"}}`). English needs no catalog; an untranslated or unknown key renders as its English text, never blank.
- Catalogs live in `internal/i18n` as Go maps, one file per language (`nl.go`, `de.go`, …), compiled into the binary.
- Dates, times, numbers, CSV export headers and radio content (node names, channel names, message text, room/script names) are **not** translated. CSV stays English so spreadsheet tooling stays predictable.
- golang.org/x/text is rejected (would need a dependency decision, and its CLDR plural machinery is overkill; see D75).
- KAM, its API and kamstack CLI text stay English. KAMmon's docs stay English; only the product UI translates.

## Decisions to record

| ID | Decision | Outcome | Why |
|---|---|---|---|
| D73 | How the language is chosen | Per request: `kammon_lang` cookie (validated, mirroring `kammon_theme`) → `language:` in `kammon.yml` when set → best shipped match from `Accept-Language` (hand-rolled q-value parser) → `en`. A small `POST /language` select in the topbar and on the login page sets the cookie; registered at the lowest access level (any visitor, anonymous included — it changes only a cookie, no store write, no KAM call, no audit entry) | The selector and browser default were asked for; an operator's explicit node default outranks sniffing, and cookie-over-config keeps one honest precedence. Mirroring the theme cookie reuses a proven pattern with zero new machinery |
| D74 | Catalog mechanism | English string as key; per-language Go maps; `tr` template func injected like the existing func map; unknown key → English | gettext-style: no key-naming bikeshed, fallback is automatic, templates stay readable |
| D75 | Plurals | Only relative times and counts pluralize; keys carry form variants (`"1 minute ago"` / `"%d minutes ago"`-style families) chosen by a tiny per-language form helper | en/nl/de/es/fr have one-vs-other; pl/cs add one/few/many — a hand-rolled switch covers it without CLDR |
| D76 | Community languages | Tier-2 list (it, pl, cs, pt-BR) ships as catalog files *only* complete; add on a native maintainer's ask | Completeness is test-enforced; translation rot is the real risk, not the mechanism |
| D77 | Test enforcement | All non-English catalogs must have identical key sets; each language renders a smoke page in `-demo` tests; HTML `lang` attribute follows the resolved language; the `Accept-Language` parser and the cookie→config→header→en precedence matrix are tested directly | Catches drift when English wording changes: rename a key, every other catalog fails the test until updated |

## Slices

Build in vertical slices: test first, check the screen in demo mode, tick the box.

### 0. Requirements and decisions

- [ ] Write [requirements/I18n.md](requirements/I18n.md) with `MON-L10n-1..n`: language setting, fallback rule, coverage of admin pages, untranslated-data rule.
- [ ] Record D73..D77 in [DECISIONS.md](DECISIONS.md).
- [ ] Link this plan from [PLAN.md](PLAN.md); add one rule to `skills/kammon-ui-style.md`: *new UI strings are written as English text and translated in the same slice as the feature*.

**Done when:** ids and boundaries are agreed before any template changes.

### 1. Mechanism, no visible change (all English)

- [ ] `config`: optional `language:` field; validation accepts shipped language codes, and absence/empty means *follow the visitor's browser* (resolution D73).
- [ ] `internal/i18n`: `Lookup(lang, text)` + per-language plural helper; `tr` template func wired into the server's func map; `Resolve(r)` implementing the precedence chain with an `Accept-Language` q-value parser and a per-request test matrix (cookie × config × header).
- [ ] Completeness tests per D77 (key-set equality, non-empty values) plus the D73 precedence matrix and `Accept-Language` parser tests; the language route's access level verified for anonymous visitors.
- [ ] JS island: one `<script type="application/json" id="i18n">` with the handful of client strings ('Copied', 'Copy failed', …); `detail.js`, `live.js`, `editor.js` read it; the static JS files gain no language of their own.

**Done when:** tests green and `-demo` output is unchanged in English; a temporary `language: nl` with two dummy strings renders them on the login page and shell.

### 2. Shell sweep

- [ ] Language selector (D73): a `POST /language` form — select of shipped languages plus submit — in the topbar and on the login page, registered at the lowest access level so anonymous visitors can use it. `kammon_lang` cookie follows the theme-cookie pattern; `<html lang>` follows the resolved language.
- [ ] layout, login, sidebar partials (nodeblock, serverstats, stalebar), nav titles in `view.go`, role labels, theme toggle, sign out, skip link.
- [ ] `view.go` activity indicators and their tooltip sentences; `format.go` `ago()`/size wording.

**Done when:** shell paths contain no literal UI English outside `tr` calls; English renders byte-identical; string-asserting tests re-pointed.

### 3. Pages sweep

- [ ] Overview, Traffic, Channels, Message, Adverts, Rooms, Web users, Audit, audit-version, Automations — headings, tables, buttons, empty states, flash messages, form labels, confirmation dialogs, chart labels, aria-labels.
- [ ] Keep every slice's own tests passing by asserting on keys/catalog entries instead of literals.

**Done when:** `grep` over templates and `internal/web`, `internal/view` finds no untranslated UI literals; English output unchanged.

### 4. Dutch

- [ ] `nl.go` complete; translate in one sitting, review by a second Dutch reader.
- [ ] Demo-mode screen check of every page; watch table column clipping and button widths with longer words.

**Done when:** every page screenshot-read in `language: nl` looks right; key-set test passes.

### 5. German, French, Spanish

- [ ] `de.go`, `fr.go`, `es.go` in that order (German community is the biggest).
- [ ] Native-reader review per language before ticking; fix French singular/plural wording per D75.

**Done when:** all four non-English catalogs pass key-set equality and the per-language smoke renders.

### 6. Community language playbook

- [ ] One short section in this plan (or the UI style skill): how to add a language — copy `nl.go` as a starting point, translate, vendor latin-ext fonts if needed, pass the tests, name a maintainer, add it to the README language list.
- [ ] Ship `language` validation aware of the tier-2 list so `it`, `pl`, `cs`, `pt-BR` only pass validation once their catalog exists (fail-closed, fallback `en`).

**Done when:** a volunteer could add Italian by following the playbook without asking how.

## Effort estimate

Mechanism (including selector, parser and precedence tests) ≈ 1–1.5 days; the extraction sweep ≈ 2–3 days (several hundred strings plus test fallout); each extra language ≈ 0.5–1 day including review. Total ≈ a week of focused work for the five launch languages.

## Out of scope (named, not silent)

- Per-account language preference (the cookie is per browser), RTL scripts, automatic locale number/date formatting, translating KAM or kamstack CLI output, machine-translation of radio content.
