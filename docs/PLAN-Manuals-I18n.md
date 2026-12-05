# Plan: Multi-language manuals

**Status:** Built (2026-12-05): the chrome, the switcher, the four trees, the landing page and the CI check. Open: the native-reader review of each translation (DOC-MAN-08) and the demo read of every page.
**Scope:** The reader manuals in `docs/manuals/` become available in Dutch, German, French and Spanish, alongside the English originals. Published by the same GitHub Pages workflow that uploads `docs/` today. Requirement ids `DOC-MAN-*` (see slice 0); decisions MONO-08..MONO-13 in [DECISIONS.md](DECISIONS.md). The KAMmon UI's own translation is a separate, finished piece of work: [kammon/docs/PLAN-I18n.md](../kammon/docs/PLAN-I18n.md).

## Goal

A reader whose language is Dutch, German, French or Spanish finds the three manuals a beginner actually reads — KAM Suite, KAM and KAMmon — in that language, with working navigation, working anchors and working cross-links. The English pages keep their current URLs. Technical references stay English, and say so.

## The corpus, measured

| Manual | Lines | Translate? | Why |
|---|---|---|---|
| `KAMSuite.html` | 254 | yes | The suite overview: the first thing anyone reads |
| `KAM.html` | 339 | yes | The beginner's guide to the radio side |
| `KAMmon.html` | 236 | yes | The monitor's guide |
| `Architecture.html` | 496 | no | Implementation reference for tinkerers |
| `FeatureStarlark.html` | 634 | no | Scripting reference |
| `FeatureRoomServer.html` | 559 | no | Reference |
| `FeatureKissModem.html` | 488 | no | Reference |
| `FeatureMonitorApi.html` | 395 | no | Reference; the API contract in [kam-api/](kam-api/) stays English too |

### Maintainers

DOC-MAN-08 asks for a named native maintainer and a read-through before a tree is
released. Neither exists yet, so the table says so instead of inventing a name.

| Code | Language | Pages | Maintainer | Native read-through |
|---|---|---|---|---|
| `nl` | Dutch | KAM Suite, KAM, KAMmon | unassigned | pending |
| `de` | German | KAM Suite, KAM, KAMmon | unassigned | pending |
| `fr` | French | KAM Suite, KAM, KAMmon | unassigned | pending |
| `es` | Spanish | KAM Suite, KAM, KAMmon | unassigned | pending |

**830 lines translate; 2,572 stay English.** Translating API reference prose four times is work nobody maintains, and an English reference next to a translated guide is the norm for hobbyist software. Every translated guide links to the English reference pages and says they are English.

## Boundaries

- **English keeps its paths.** `docs/manuals/KAM.html` stays where it is, so every share link, bookmark and the KAMmon sidebar link (D38) keeps working. Translations live in `docs/manuals/{nl,de,fr,es}/`.
- **One tree per language, hand-maintained.** No generator, no build step, no new dependency: Pages already uploads `docs/` wholesale, so a subdirectory is a published tree. The chrome (head, sidebar, switcher) is duplicated in every file; that cost is accepted and recorded (MONO-11), with a generator named as the escape hatch if a third language lands.
- **Anchors are identical to English.** `#installation` is `#installation` in every language, so deep links and cross-manual links survive translation. Slice 3 enforces it.
- **Translated guides link into their own tree**, and to `../Architecture.html` (and the other reference pages) when the target is English-only. A *navigation* link never goes into another language's tree; a `<link rel="alternate" hreflang>` is the one exception, because naming the other languages of a page is its job (the check knows this).
- **Never translated**: code blocks, command names, configuration keys (`hostaddress`, `kammon.yml`, `kam.yml`), API paths, file names, units, product names (KAM, KAMmon, kamstack, MeshCore, LoRa, KISS, Starlark), and the vendored font files.
- **The style guide travels with the translation.** [skills/kam-manuals-style.md](../skills/kam-manuals-style.md) governs tone, reading level, spacing and typography in every language: beginner-first, glossary term expanded on first use, plain words. A translated manual must not invent new markup, new CSS or new layout.
- **No JavaScript-only navigation.** The switcher is a plain `<select>` that navigates; the sidebar stays server-rendered HTML so it works with scripts disabled, as `manuals.js` already assumes.

## Decisions to record

| ID | Decision | Outcome | Why |
|---|---|---|---|
| MONO-08 | Requirement ids for shared docs | A new `DOC` component with areas `MAN` and `PUB`: `DOC-MAN-01`, `DOC-PUB-01`. [CONVENTIONS.md](CONVENTIONS.md) gains the component and the area list | The manuals describe all three components at once, so `KAM-`, `MON-` and `DST-` prefixes would all be wrong. The scheme stays one shape |
| MONO-09 | Where translations live | English stays at `docs/manuals/*.html`; translations at `docs/manuals/{nl,de,fr,es}/*.html`, sharing the root `manuals.css`, `manuals.js` and `fonts/` by relative path | No URL churn for the eight published pages and no redirect stubs; one stylesheet and one script for all trees |
| MONO-10 | What gets translated | The three reader manuals; the five reference pages stay English and every translated guide says so | 830 lines of beginner prose is maintainable four times; 2,572 lines of API reference is not, and English references are normal |
| MONO-11 | How the trees are maintained | Hand-maintained copies, chrome included. Adopt a generator only when a third translation lands, or when a chrome change hurts twice | A generator now means a build step, generated HTML in git and a tool nobody else has used; the duplication is 8 small files per language |
| MONO-12 | What keeps translations honest | A CI check: same file set per language, every English anchor id present, every internal link resolves and stays in its own tree or names a root English page, no `<html lang>` mismatch. No check for prose quality | Only mechanical rot is checkable. This is the manuals' equivalent of KAMmon's used-key test: it fails when English gains a section the translation lacks |
| MONO-13 | Finding a language | A switcher in each manual's chrome, plus `hreflang` alternates and `lang` per tree. The choice is remembered in `localStorage` under `kam-manual-lang`, the way `manuals.js` remembers `kam-theme`, and defaults to the browser's language when there is no choice | Same model as the KAMmon selector: per browser, no server, no account; the manuals are static files with no server to ask |

## Slices

Vertical slices: change one thing, check it in a browser, tick it.

### 0. Scope, ids and decisions

- [x] Add `DOC-MAN-01..08` and the boundaries above to a new `docs/manuals/REQUIREMENTS.md` (the manuals are published files, not a module, so the requirement file lives beside them rather than in a component's `docs/requirements/`).
- [x] Add `DOC` to [CONVENTIONS.md](CONVENTIONS.md) with its areas; record MONO-08..MONO-13 in [DECISIONS.md](DECISIONS.md).
- [x] Link this plan from [implementationplan.md](implementationplan.md) and from the manuals skill.

**Done when:** ids and boundaries are agreed before any file is copied.

### 1. One tree, one manual, nothing else

- [x] Create `docs/manuals/nl/` and translate `KAMmon.html` into it, complete, as the proof of the shape: same anchors, same sections, `lang="nl"`, translated title, description and sidebar.
- [x] Fix what the move exposes: `../manuals.css`, `../manuals.js`, `../fonts/`, reference links to `../Architecture.html`.

**Done when:** the Dutch KAMmon page reads as a real manual, its anchors work, and the English page is untouched.

### 2. The chrome and the switcher

- [x] Add one `<select class="manual-lang">` to the sidebar of every manual (English included), listing English, Dutch, German, French and Spanish, marking the current one, and pointing at the sibling tree — English points at `../` from a subdirectory, `nl/` from the root. Only offer languages whose tree actually has that page; the rest are omitted, never dead links (MONO-12 checks this).
- [x] `manuals.js` gains the handler: on change, remember `kam-manual-lang` and navigate. On load, if there is no remembered choice and the current tree is English, offer the browser's language by… doing nothing until asked: no automatic redirect, because a reader who lands on an English page from a search result must not be bounced elsewhere.
- [x] `<link rel="alternate" hreflang="…">` for the languages a page exists in, plus `hreflang="x-default"` on the English page.
- [x] Translate the chrome words in the Dutch tree: "Contents", "On this page", "Manuals", the skip link, the theme toggle's label, the language label.

**Done when:** switching language from the English manual lands on the Dutch page of the same manual, and back; the remembered choice applies to the next manual opened.

### 3. The integrity check

- [x] `scripts/check-manuals-lang.sh` (POSIX shell, no dependency): for every language directory under `docs/manuals/`, assert the file set is a subset of English with no extra files; every `id="…"` in the English page exists in the translated page; every relative `href` resolves to a file that exists and does not leave the tree except for a deliberate root English page; `<html lang>` matches the directory name.
- [x] Wire it into [.github/workflows/ci.yml](../.github/workflows/ci.yml) beside the API-contract diff step, so a stale translation fails the PR that staled it.
- [x] Add a `data-english-only` marker for the reference links a translated guide may legitimately point at, and require the check to see it.

**Done when:** deleting one anchor from a translated page, or adding a section in English only, fails the check with a message naming the file and the anchor.

### 4. KAM Suite and KAM, Dutch

- [x] Translate `KAMSuite.html` and `KAM.html` into `nl/`.
- [x] The `docs/index.html` landing page gets the same switcher, and its manual list links into the chosen tree.
- [x] KAMmon's sidebar "Manuals" link (D38) carries the visitor's resolved language — `…/kam-suite/manuals/<code>/KAMSuite.html` when that tree exists, `…/kam-suite/manuals/KAMSuite.html` otherwise (Pages publishes `docs/`, so the manuals live under `manuals/` and no tree has an index page).

**Done when:** a Dutch reader can go from the landing page through the suite overview into KAM and KAMmon without meeting an English word except the intentional reference pages.

### 5. German, French, Spanish

- [x] `de/` first (the largest community), then `fr/`, then `es/`, the same three manuals each.
- [ ] A native reader reads each tree before it is ticked; fix wording, not layout.
- [x] Check the diacritic-heavy headings in each tree: the manuals vendor latin-only fonts (`hanken-grotesk`, `roboto-mono`, `syncopate`), so Polish and Czech need a latin-ext subset. German, French and Spanish do not.

**Done when:** all four trees pass slice 3's check and a native reader has read each.

### 6. Playbook and honesty pass

- [x] A "Adding a manual language" section: copy a tree, translate the three manuals, keep anchors, run the check, name a maintainer, add it to the switcher and the landing page.
- [x] Each translated guide gets one sentence in its own language at the top of the reference-heavy sections: these pages are English, and here is where they are.
- [x] Update `README.md` and `docs/index.html` language lines; update [skills/kam-manuals-style.md](../skills/kam-manuals-style.md) with one rule: translations keep anchors, markup and the reading level, and are reviewed by a native reader.

**Done when:** a volunteer could add Italian without asking how.

**Still open:** no translation has been read by a native speaker yet
(DOC-MAN-08), and nobody has opened the four trees in a browser to see long German
and French words against the 820px column. Both are named here rather than ticked.

## Adding a manual language

A manual language ships complete or not at all (DOC-MAN-08), with a native maintainer named in the table above. One branch, one pull request.

1. **Copy a tree.** `cp -r docs/manuals/nl docs/manuals/it`, then translate the three reader manuals page by page. English stays where it is; only the three translated pages live in the tree.
2. **Keep the furniture.** Same section order, same heading hierarchy, same `id` attributes, same `<pre>` and `<code>` blocks, same `manuals.css` and `manuals.js` links (as `../manuals.css` from inside a tree). The check fails on a missing anchor, so a section you skip will be caught before a reader finds it.
3. **Never translate the contracts.** Commands, configuration keys, API paths, file names, units, and the names KAM, KAMmon, kamstack, MeshCore, LoRa, KISS, Starlark, SQLite.
4. **Link into your own tree**, and to an English reference page only when the link carries `data-english-only="true"` on the same line — the check demands it, and it is what tells a reader the page is English. Say so in your own language next to the link (DOC-MAN-10).
5. **Set the language on the page.** `<html lang="it">`, translated `<title>`, `<meta name="description">`, `<link rel="alternate" hreflang="…">` for every language the page now has, and the switcher in the chrome with native names in its options.
6. **Write in the style guide's cadence**, in your language: beginner first, terms expanded on first use, plain verbs, varied sentence length, no new markup, no new CSS (DOC-MAN-07).
7. **Run the check.** `./scripts/check-manuals-lang.sh` must print `ok`. It cannot read your prose; it can read your anchors, links and `lang`.
8. **Read it as a native reader, aloud if possible.** Fix wording, not layout. A translated manual that reads like a translation of English syntax is not finished.
9. **Check the fonts.** The vendored fonts are latin-only, so a language with `ł ą ę ř ě ů` needs a latin-ext subset. German, French, Spanish and Dutch do not.
10. **Record it.** Add a row to the language table above, add the language to the switcher block on every translated page and to `docs/index.html`, and mention it in `README.md`.

## Effort

Mechanism (switcher, hreflang, chrome words, check script, CI step): ≈ 1–1.5 days. Translation: 830 lines of beginner prose per language — hours to two days each including a native read-through, so 3–6 days for the three remaining languages. Total ≈ 1.5 weeks, dominated by translation, which is the honest cost.

## Out of scope (named, not silent)

- Translating `Architecture.html` and the four `Feature*.html` references, and the API contract in [kam-api/](kam-api/).
- Translating code blocks, commands, configuration keys, file names, units or product names.
- A generator or any build step for the manual trees (MONO-11 names when to revisit).
- Automatic redirect from an English page to the reader's browser language: a search result must land on the page it names.
- Right-to-left layouts, and any per-account preference: the manuals are static files with no accounts.
