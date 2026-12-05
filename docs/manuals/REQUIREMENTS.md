# Manual Requirements: Languages

**Status:** Proposed (2026-12-05): ids and boundaries agreed before any file is copied ([PLAN-Manuals-I18n.md](../PLAN-Manuals-I18n.md) slice 0). Decisions MONO-08..MONO-13.
**Scope:** Language versions of the reader manuals in this directory: KAM Suite, KAM and KAMmon, in Dutch, German, French and Spanish. The five reference pages and the API contract stay English by decision (MONO-10).

## 1. Goals

- A reader whose language is Dutch, German, French or Spanish reads the three manuals a beginner needs in that language.
- Every English path keeps working, so share links, bookmarks and the KAMmon sidebar link (D38) never break (MONO-09).
- A translated manual is a manual: same sections, same anchors, same layout, the same reading level.
- Mechanical rot fails CI instead of being discovered by a reader (MONO-12).

## 2. Non-goals

- Translating the reference pages, the API contract or the code samples (MONO-10).
- A generator or build step for the manual trees (MONO-11).
- Redirecting a reader automatically to their browser's language: a search result must land on the page it names (MONO-13).
- Right-to-left layouts, per-account preferences, machine translation published without a native reader.

## 3. Requirements

| ID | Requirement | Level |
|---|---|---|
| DOC-MAN-01 | The reader manuals — `KAMSuite.html`, `KAM.html`, `KAMmon.html` — exist per language in `docs/manuals/<code>/`, with English at the current paths (MONO-09). | MUST |
| DOC-MAN-02 | A translated page carries the same section order and the same anchor ids as its English original; a missing anchor is a defect. | MUST |
| DOC-MAN-03 | `html lang` matches the directory, and each page names the language versions that exist for it with `rel="alternate" hreflang`. | MUST |
| DOC-MAN-04 | A language switcher in the manual chrome lists the languages that have the page being read; the choice is remembered per browser and applies to the next manual opened by pointing that page's manual links at the same tree. No page ever redirects on load. | MUST |
| DOC-MAN-05 | A translated guide links into its own tree, and to the English reference pages only where it marks them as English (`data-english-only`). | MUST |
| DOC-MAN-06 | Never translated: code blocks, commands, configuration keys, API paths, file names, units, and the product names KAM, KAMmon, kamstack, MeshCore, LoRa, KISS and Starlark. | MUST |
| DOC-MAN-07 | A translated manual follows [skills/kam-manuals-style.md](../../skills/kam-manuals-style.md) in its own language: beginner-first, terms expanded on first use, plain words, no new markup, no new CSS. | MUST |
| DOC-MAN-08 | Each translated tree is read by a native speaker before release, and the language table in [PLAN-Manuals-I18n.md](../PLAN-Manuals-I18n.md) names a maintainer for it. | MUST |
| DOC-MAN-09 | A CI check fails when a language tree has an extra file, misses an anchor, points at a file that does not exist, leaves its tree without the English marker, or declares the wrong `lang` (MONO-12). | MUST |
| DOC-MAN-10 | Reference sections that exist only in English say so, in the reader's language, where the link is. | SHOULD |
