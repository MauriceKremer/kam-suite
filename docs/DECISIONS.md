# Decisions

Repository-wide decisions. Component decisions stay in their component logs
([kamstack/docs/DECISIONS.md](../kamstack/docs/DECISIONS.md),
[kammon/docs/DECISIONS.md](../kammon/docs/DECISIONS.md)).

## MONO-01: One repository, three modules

**Outcome.** `kam`, `kammon` and `kamstack` live in one repository as separate
Go modules tied together by `go.work`.

**Why.** The three are released together and depend on each other's contract.
One repository makes the matched pair, the API contract and the release
procedure visible in one place, while separate modules keep the dependency
boundaries that already existed.

## MONO-02: One tag, one release

**Outcome.** A single `vX.Y.Z` tag builds `kam`, `kammon` and `kamstack` and
publishes one GitHub release.

**Why.** The pair is only useful when the versions match. Three tags invited
drift and made the release script wait for two other builds.

## MONO-03: The tag is the pin

**Outcome.** `kamstack` no longer carries `stack.yml`, and the KAM API copy no
longer carries `KAM_COMMIT`. The release tag names the exact source of every
component, and the release manifest is generated from that release's own
archives.

**Why.** With one tag there is nothing left to pin. A generated pin file was
another thing to keep in sync; the tag cannot drift from the build it names.

## MONO-04: Shared docs at the root, component docs in the modules

**Outcome.** The Pages landing page, manuals and the KAM API contract live in
root `docs/`. Feature plans, requirements and decision logs stay under
`<component>/docs/`.

**Why.** Published documentation has one destination. Component plans answer
questions about one module and belong beside its code.

## MONO-05: GoReleaser, with the existing asset contract

**Outcome.** `.goreleaser.yaml` builds the three binaries and their archives.
The workflow keeps the stable `kamstack_linux_<arch>` assets, `SHA256SUMS`,
`install.sh` and `manifest.json` that `kamstack update` already reads.

**Why.** One build definition replaces three near-identical release workflows.
Keeping the asset names and manifest shape avoids changing the updater.

## MONO-06: No shared Go module

**Outcome.** The modules do not import each other. Shared behaviour is copied
when it is small, or documented as a contract.

**Why.** The independence of `kam` and `kammon` is a design rule, not an
accident. A shared module would make it easy to couple them, and the amount of
genuinely shared code is small.

## MONO-07: The binary names stay

**Outcome.** The repository is `kam-suite`; the binaries remain `kam`, `kammon`
and `kamstack`.

**Why.** Existing units, scripts, documentation and muscle memory use those
names. Renaming the repository does not require renaming the commands.

## MONO-08: Requirement ids for shared documentation

**Outcome.** Shared documentation gets a `DOC` component with areas `MAN`
(manuals) and `PUB` (the published landing page): `DOC-MAN-01`, `DOC-PUB-01`.
[CONVENTIONS.md](CONVENTIONS.md) lists the component.

**Why.** The manuals describe KAM, KAMmon and kamstack at once, so any single
component prefix would be wrong. The id shape stays the same.

## MONO-09: Where translated manuals live

**Outcome.** English stays at `docs/manuals/*.html`. Translations live in
`docs/manuals/<code>/` and reach the shared `manuals.css`, `manuals.js` and
`fonts/` by relative path.

**Why.** Eight published pages keep their URLs, so no redirect stubs and no
broken share links, and one stylesheet still serves every tree.

## MONO-10: What gets translated

**Outcome.** The three reader manuals — KAM Suite, KAM and KAMmon. The five
reference pages and the API contract stay English, and a translated guide says
so where it links to them.

**Why.** 830 lines of beginner prose is maintainable four times; 2,572 lines of
API reference is not, and an English reference beside a translated guide is
normal for hobbyist software.

## MONO-11: How the trees are maintained

**Outcome.** Hand-maintained copies, chrome included. A generator is adopted
only when a third language lands or when a chrome change has to be made twice.

**Why.** A generator now means a build step, generated HTML in git and a tool
nobody else has used; the duplication is eight small files per language.

## MONO-12: What keeps translations honest

**Outcome.** `scripts/check-manuals-lang.sh` runs in CI and fails on an extra
file, a missing anchor, a dead or tree-leaving link, or a wrong `html lang`. It
cannot check prose.

**Why.** Only mechanical rot is checkable. This is the manuals' equivalent of
KAMmon's used-key test: it fails the pull request that staled a translation.

## MONO-13: How a reader finds their language

**Outcome.** A switcher in each manual's chrome plus `hreflang` alternates. The
choice is remembered in `localStorage` as `kam-manual-lang`, the way
`manuals.js` remembers `kam-theme`, and the landing page's manual links follow it
so the next manual a reader opens is in that language. No page ever redirects on
load.

**Why.** The manuals are static files with no server to ask, and a reader who
arrives from a search result must land on the page it named, not be bounced to
another language.

## MONO-14: Browser tests as a development dependency

**Outcome.** `e2e/` holds Playwright tests in TypeScript, one project (Chromium),
run against `kammon -demo` and kept out of the release build. They cover what
only the browser decides: the live-refresh pause, the editor's unsaved-changes
and long-timeout notes, and the sign-in and role pages they run through. CI runs
them as their own job. The three Go modules keep no Node dependency, and
`kam`, `kammon` and `kamstack` build and ship exactly as before.

**Why.** The client-side behaviour is the one layer a Go test cannot reach. What
exists today asserts that the markup carries the hooks the scripts need — the
`id="pause"`, the `?v=` cache-buster, the JSON island — which proves the script
was served, not that it works. The demo node makes a browser test honest and
deterministic: a fake KAM with a seeded clock, fixed users and fixed scripts, so
a failure is a regression and never a wait for traffic.

The alternatives were worse. A manual demo checklist rots silently and is the
thing this replaces. Driving Chromium from Go needs a driver dependency anyway,
and writes the tests in a language the repository does not otherwise use.
Deleting the static scripts in favour of server-rendered markup would remove the
pause and the unsaved note, which the requirements ask for (MON-AU-14, MON-OV-11).
The cost is a second toolchain in CI, accepted at one browser and four tests.
