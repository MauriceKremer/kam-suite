# Manuals: Languages

The three reader manuals — KAM Suite, KAM and KAMmon — are published in Dutch,
German, French and Spanish beside the English originals. The five reference pages
and the API contract stay English, and every translated guide says so. That is 830
lines of beginner prose to maintain four times over, against 2,572 lines of API
reference that nobody would keep current in four languages.

## Languages

| Code | Language | Pages | Maintainer | Native read-through |
|---|---|---|---|---|
| `nl` | Dutch | KAM Suite, KAM, KAMmon | unassigned | pending |
| `de` | German | KAM Suite, KAM, KAMmon | unassigned | pending |
| `fr` | French | KAM Suite, KAM, KAMmon | unassigned | pending |
| `es` | Spanish | KAM Suite, KAM, KAMmon | unassigned | pending |

A language ships complete or not at all, with a named native maintainer
(DOC-MAN-08). No translation has had that read-through yet, so the table says
`unassigned` rather than inventing a name.

## Where the files live

English keeps its paths: `docs/manuals/KAMSuite.html`, `KAM.html`,
`KAMmon.html`, so share links, bookmarks and KAMmon's sidebar link (D38) keep
working. Translations live in `docs/manuals/{nl,de,fr,es}/`, sharing the root
`manuals.css`, `manuals.js` and `fonts/` by relative path. GitHub Pages uploads
`docs/` wholesale, so a subdirectory is a published tree and no build step is
involved.

The trees are hand-maintained copies, chrome included (MONO-11). A generator is
the escape hatch if a third translation lands or a chrome change starts hurting
twice.

Anchors are identical to English: `#installation` is `#installation` in every
tree, so deep links and cross-manual links survive translation. A translated
guide links into its own tree, and to an English reference page only when the
link carries `data-english-only` and the text beside it says the page is English
(DOC-MAN-05, DOC-MAN-10). Navigation never crosses into another language's tree;
`<link rel="alternate" hreflang>` is the one exception, because naming a page's
other languages is its job.

## Reading a translated page

A `<select>` in every manual's sidebar lists the languages that have the page
being read. Changing it remembers the choice in `localStorage` under
`kam-manual-lang`, the way `manuals.js` already remembers `kam-theme`, and
applies it to the next manual opened. Languages without that page are omitted
rather than linked dead.

Nothing redirects on load. A reader arriving from a search result lands on the
page the result names, in the language it names.

The sidebar stays server-rendered HTML and the switcher is a plain `<select>` that
navigates, so navigation works with scripts disabled. Translated chrome words —
"Contents", "On this page", "Manuals", the skip link, the theme and language
labels — live in each tree.

## What fails CI

`scripts/check-manuals-lang.sh` runs in CI beside the API-contract diff step. For
every language directory under `docs/manuals/` it asserts:

- the file set is a subset of English and holds no extra files,
- every `id="…"` in the English page exists in the translated page,
- every relative `href` resolves to a file that exists and does not leave the
  tree, except a deliberate English page marked `data-english-only`,
- `<html lang>` matches the directory name.

Prose quality is not checkable. The check catches mechanical rot: an English
section a translation never gained, an anchor renamed on one side, a link that
points into a tree without that file.

## Adding a language

One branch, one pull request. Copy a tree, translate the three manuals page by
page.

1. Keep the furniture: same section order, heading hierarchy, `id` attributes,
   `<pre>` and `<code>` blocks, and the `../manuals.css` and `../manuals.js`
   links. A skipped section fails the anchor check before a reader finds it.
2. Never translate the contracts: commands, configuration keys, API paths, file
   names, units, and the names KAM, KAMmon, kamstack, MeshCore, LoRa, KISS,
   Starlark, SQLite.
3. Link into your own tree; mark an English reference link with
   `data-english-only="true"` on the same line and say in your language that the
   page is English.
4. Set `<html lang>`, translate `<title>` and `<meta name="description">`, add
   `hreflang` alternates for every language the page now has, and add the tree to
   the switcher with native names in its options.
5. Follow [skills/kam-manuals-style.md](../../skills/kam-manuals-style.md) in
   your language: beginner first, terms expanded on first use, plain verbs,
   varied sentence length, no new markup and no new CSS.
6. Run `./scripts/check-manuals-lang.sh`; it must print `ok`.
7. Read it aloud as a native reader and fix wording, not layout. Text that reads
   like translated English syntax is not finished.
8. Check the fonts. The vendored faces (`hanken-grotesk`, `roboto-mono`,
   `syncopate`) are latin-only, so a language with `ł ą ę ř ě ů` needs a latin-ext
   subset from the same Fontsource package. Dutch, German, French and Spanish do
   not.
9. Record it: a row in the language table above naming the maintainer, the
   language in every tree's switcher and in `docs/index.html`, and the language
   line in [README.md](../../README.md).

## Requirements

| ID | Requirement |
|---|---|
| DOC-MAN-01 | The reader manuals exist per language in `docs/manuals/<code>/`, with English at the current paths (MONO-09). |
| DOC-MAN-02 | A translated page carries the same section order and anchor ids as its English original. |
| DOC-MAN-03 | `html lang` matches the directory, and each page names its language versions with `rel="alternate" hreflang`. |
| DOC-MAN-04 | A switcher in the manual chrome lists the languages that have the page being read; the choice is remembered per browser and applies to the next manual opened. No page redirects on load. |
| DOC-MAN-05 | A translated guide links into its own tree, and to English reference pages only where it marks them as English (`data-english-only`). |
| DOC-MAN-06 | Never translated: code blocks, commands, configuration keys, API paths, file names, units, and the product names. |
| DOC-MAN-07 | A translated manual follows the manuals style guide in its own language: beginner-first, terms expanded on first use, plain words, no new markup or CSS. |
| DOC-MAN-08 | Each translated tree is read by a native speaker before release, and the language table names a maintainer for it. |
| DOC-MAN-09 | CI fails when a tree has an extra file, misses an anchor, points at a missing file, leaves its tree without the English marker, or declares the wrong `lang` (MONO-12). |
| DOC-MAN-10 | Reference sections that exist only in English say so, in the reader's language, where the link is. |

Decisions: MONO-08..MONO-13 in [../DECISIONS.md](../DECISIONS.md).
