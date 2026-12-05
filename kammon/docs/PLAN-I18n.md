# Plan: KAMmon multi-language UI

**Status:** Built (2026-12-05): the mechanism, the selector, the shell and page sweeps and the nl, de, fr and es catalogs. Only the native-reader review of each translation is left.
**Scope:** The KAMmon web UI becomes available in English, Dutch, German, French and Spanish at launch, with a documented path for community languages. Each visitor picks a language in the UI (a browser cookie); a node can set its own default in `kammon.yml`; an unset default follows the visitor's browser language. Requirements get ids in [requirements/I18n.md](requirements/I18n.md); decisions D73..D77 below go into [DECISIONS.md](DECISIONS.md) (D72 was taken by the message.view audit record, 2026-12-05).

## Goal

Every screen KAMmon serves (login, shell, all pages, admin forms, flash and error messages, staleness indicators, chart labels, aria-labels) renders in the chosen language. A language selector in the topbar (and on the login page) lets every visitor — including anonymous ones — pick from the shipped languages; the choice lives in a cookie exactly like the theme cookie. A node without an explicit default follows the visitor's browser language. English stays the source of truth; any missing translation falls back to English. The mechanism is compile-time Go string maps — no new dependency, no build step, no locale machinery.

## Language set (evidence: meshcore-info.eu group directory, 78 groups / 28 countries)

| Tier | Languages | Rationale |
|---|---|---|
| Launch | en (source), nl, de, fr, es | as requested. DE is by far the largest community (dozens of groups); NL, FR, ES are the requested set and each has active national groups. All four need only the vendored *latin* font subset, which is already in `web/static/fonts`. |
| Proposed next (catalog not written yet; `language:` rejects these codes until it is) | it, pl, cs, pt-BR | **it** — MeshCore Italia runs a national mesh and guides. **pl** — MeshCore Polska (6 200+ FB members) already translates the official MeshCore app, so translators demonstrably exist. **cs** — MeshCore ČR wiki + Telegram + national analyser. **pt-BR** — MeshCore Brasil actively requests localizations (precedent: WadaMesh added pt-BR on their ask). it and pt-BR are pure latin; pl and cs need a vendored *latin-ext* font subset (small, one extra woff2 per family). |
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
| D77 | Test enforcement | Every non-English catalog must hold exactly the keys the code looks up — collected from the templates' `tr "…"` literals and the Go sources' `Lookup("…")` and one/other key literals — plus the catalogs must match each other; each language renders a smoke page in `-demo` tests; HTML `lang` follows the resolved language; the `Accept-Language` parser and the cookie→config→header→en precedence matrix are tested directly. A key composed at run time is untranslatable by construction, so the code must pass literal keys | Comparing catalogs to each other misses a key that is absent everywhere, and a runtime-built key can never be found: both were live defects this rule now catches. English wording changes surface as a key no longer looked up |

## Slices

Build in vertical slices: test first, check the screen in demo mode, tick the box.

### 0. Requirements and decisions

- [x] Write [requirements/I18n.md](requirements/I18n.md) with `MON-L10n-1..n`: language setting, fallback rule, coverage of admin pages, untranslated-data rule.
- [x] Record D73..D77 in [DECISIONS.md](DECISIONS.md).
- [x] Link this plan from [PLAN.md](PLAN.md); add one rule to `skills/kammon-ui-style.md`: *new UI strings are written as English text and translated in the same slice as the feature*.

**Done when:** ids and boundaries are agreed before any template changes.

### 1. Mechanism, no visible change (all English)

- [x] `config`: optional `language:` field; validation accepts shipped language codes, and absence/empty means *follow the visitor's browser* (resolution D73).
- [x] `internal/i18n`: `Lookup(lang, text)` + per-language plural helper; `tr` template func wired into the server's func map; `Resolve(r)` implementing the precedence chain with an `Accept-Language` q-value parser and a per-request test matrix (cookie × config × header).
- [x] Completeness tests per D77 (key-set equality, non-empty values) plus the D73 precedence matrix and `Accept-Language` parser tests; the language route's access level verified for anonymous visitors.
- [x] JS island: one `<script type="application/json" id="i18n">` with the handful of client strings ('Copied', 'Copy failed', …); `detail.js`, `live.js`, `editor.js` read it; the static JS files gain no language of their own.

**Done when:** tests green and `-demo` output is unchanged in English; a temporary `language: nl` with two dummy strings renders them on the login page and shell.

### 2. Shell sweep

- [x] Language selector (D73): a `POST /language` form — select of shipped languages plus submit — in the topbar and on the login page, registered at the lowest access level so anonymous visitors can use it. `kammon_lang` cookie follows the theme-cookie pattern; `<html lang>` follows the resolved language.
- [x] layout, login, sidebar partials (nodeblock, serverstats, stalebar), nav titles in `view.go`, role labels, theme toggle, sign out, skip link.
- [x] `view.go` activity indicators and their tooltip sentences; `format.go` `ago()`/size wording.

**Done when:** shell paths contain no literal UI English outside `tr` calls; English renders byte-identical; string-asserting tests re-pointed.

### 3. Pages sweep

- [x] Overview, Traffic, Channels, Message, Adverts, Rooms, Web users, Audit, audit-version, Automations — headings, tables, buttons, empty states, flash messages, form labels, confirmation dialogs, chart labels, aria-labels.
- [x] Keep every slice's own tests passing by asserting on keys/catalog entries instead of literals.

**Done when:** `grep` over templates and `internal/web`, `internal/view` finds no untranslated UI literals; English output unchanged.

### 4. Dutch

- [x] `nl.go` complete: 514 keys.
- [ ] Demo-mode screen check of every page; watch table column clipping and button widths with longer words.
- [ ] Read-through by a second Dutch speaker.

**Done when:** every page screenshot-read in `language: nl` looks right; key-set test passes.

### 5. German, French, Spanish

- [x] `de.go`, `fr.go`, `es.go` complete: 514 keys each, in that order (German community is the biggest).
- [ ] Demo-mode screen check per language; the longer German and French words clip table columns first.
- [ ] Native-reader review per language; fix French singular/plural wording per D75.

**Done when:** all four non-English catalogs pass key-set equality and the per-language smoke renders.

### 6. Community language playbook

- [x] One short section in this plan: [Adding a community language](#adding-a-community-language) — copy `nl.go` as the starting point, translate, vendor latin-ext fonts if needed, pass the tests, name a maintainer, add it to the README language line.
- [x] Fail-closed validation for a language that has not shipped: `config` validates against `i18n.Shipped()` and per-request resolution against the `catalogs` map, so a tier-2 code (`it`, `pl`, `cs`, `pt-BR`) is rejected until its catalog file and its `shipped` entry exist, and an unknown or rejected value still falls back to `en`. No separate tier-2 list is needed; the playbook's *Register it in the two lists* step is what keeps the two sets together.

**Done when:** a volunteer could add Italian by following the playbook without asking how.

## Adding a community language

A community language ships complete or not at all, with a native maintainer named in the language table above (D76, MON-L10n-8). Do all of this in one branch and one PR.

1. **Copy the template.** `cp kammon/internal/i18n/nl.go kammon/internal/i18n/it.go`, rename `nlCatalog` to `itCatalog`, translate the values and leave the keys untouched — the keys are the English strings. `TestEveryUsedKeyIsInEveryCatalog` in `kammon/internal/i18n/i18n_test.go` walks the templates and the Go sources, collects every key the code actually looks up, and fails on a key your catalog misses, an extra key no code asks for, or an empty value (D77). A key that no code looks up any more means the English wording changed: update every catalog in one slice. `TestCatalogsMatchEnglishKeysAndAreComplete` keeps the catalogs equal to each other as a second net.
2. **Keep the verbs and the code tokens.** Format verbs (`%d`, `%s`, `%.1f%%`) stay, in whatever order your sentence needs; never drop a `%%`. Many keys are used as `{{printf (tr "…") .Value}}`, so a stray `%` in your translation renders `%!s(MISSING)` on the page — write `%%` for a literal percent sign, and check any key that already carries a verb. Words that name code or data stay verbatim: `KAM`, `KISS`, Starlark, room and script names, CSV headers, URLs.
3. **Register it.** In `kammon/internal/i18n/i18n.go`: add one line, `"it": itCatalog,` to the `catalogs` map. `Shipped()` derives from `catalogs`, so that one entry decides which template sets are built, which options the selector offers, and which values `Resolve` accepts — there is no second list to forget. Until this line exists, the language does not exist: `config` rejects `language: it` and the selector does not offer it.
4. **Plurals.** `PluralForm` answers `one`/`other` for every launch language. Polish and Czech need `one`/`few`/`many`; extend that helper and `TestPluralFormPerFamily` in the same PR (D75).
5. **Vendor the font subset if your language needs it.** The vendored fonts are latin-only, so Polish `ł ą ę` and Czech `ř ě ů` render in a system font. No latin-ext file is in the tree yet; fetch it from the same Fontsource 5.3.0 package the existing files came from:
   - `kammon/web/static/fonts/hanken-grotesk-5.3.0-latin-ext-wght-normal.woff2` (body text)
   - `kammon/web/static/fonts/roboto-mono-5.3.0-latin-ext-400-normal.woff2` (code and `.mono` lines; add `-500-normal` too if a 500-weight spot shows the fallback)

   Give each file its own `@font-face` block beside the latin block of the same family, in the font block at the top of `kammon/web/static/kammon.css` (before `:root[data-theme="light"]`): same `font-family` and `font-weight`, `src: url("/static/fonts/<file>") format("woff2")`, and extend the comment above the blocks to say latin and latin-ext. Headings use Syncopate, also latin-only: look at a diacritic-heavy heading in demo mode and add `syncopate-5.3.0-latin-ext-700-normal.woff2` the same way if those letters fall back.
6. **Bump the cache-buster.** Any change to `kammon.css` (new `@font-face` blocks included) needs a new `AssetVersion` in `kammon/internal/web/server.go`, or browsers keep serving the cached stylesheet.
7. **Update the two tests that name the shipped set.** `TestShippedIsSortedLaunchSet` in `kammon/internal/i18n/i18n_test.go`, and the unknown-language list in `TestLanguageRejectsUnknownValue` in `kammon/internal/config/config_test.go` where your code is listed until it ships.
8. **Run the checks.** `gofmt -l kammon/internal/i18n` prints nothing, then `go test ./internal/i18n/ ./internal/web/ ./internal/config/`.
9. **Read every page in your language.** `go run ./cmd/kammon -demo` and pick your language in the topbar selector — demo mode builds its own config, so `language:` in `kammon.yml` is not read there. Watch long words: table columns clip and buttons widen.
10. **Get a native reader's review** before you tick or merge anything (D76).
11. **Record it.** Add a row to the language table above — `| Community | <code> — maintained by <your name> | why the language matters |` — and remove the code from *Proposed next*. Add the code to the language line of [README.md](../README.md).

**Done when:** the tests above are green, the table names you as the maintainer, and the README lists the language.

## Effort estimate

Mechanism (including selector, parser and precedence tests) ≈ 1–1.5 days; the extraction sweep ≈ 2–3 days (several hundred strings plus test fallout); each extra language ≈ 0.5–1 day including review. Total ≈ a week of focused work for the five launch languages.

## Out of scope (named, not silent)

- Per-account language preference (the cookie is per browser), RTL scripts, automatic locale number/date formatting, translating KAM or kamstack CLI output, machine-translation of radio content.
- The **script-reference panel** on the Automations page (`automations.html`, "What a script can do"). Its prose weaves eight or more Starlark and API code tokens into every paragraph, so translating it would shave it into fragments like `", with "` and `" a "` that no translator can render. It is in-app API documentation, and KAMmon's documentation stays English. Its `<summary>` label *is* translated so the panel is findable.
- **Audit record content** — action codes, field names, the stored `Detail` sentences and target words stay English: one append-only trail is shared by every visitor and written at write time, so a record cannot claim a language. The page's chrome around it is translated.
- **Plain-text `http.Error` bodies** ("Bad request.", "Not found.") and the config layer's validation text shown in the Web users form stay English: they are transport and configuration text, not page copy.
