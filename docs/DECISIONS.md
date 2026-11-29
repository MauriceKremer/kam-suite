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
