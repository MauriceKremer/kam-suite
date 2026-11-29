# Branching

The repository uses trunk-based development with short-lived branches. `main`
is always releasable and protected.

## Branches

```text
main
feat/<component>/<short-slug>     # feat/mon/adverts-map
fix/<component>/<short-slug>      # fix/dst/readwrite-paths
docs/<short-slug>
chore/<short-slug>
release/vX.Y.Z                    # only if a release needs stabilisation
hotfix/vX.Y.Z                     # branched from a release tag
```

`<component>` is `kam`, `mon` or `dst`.

## Rules

- Branch from `main`; merge back with a squash-merged pull request.
- Keep a feature branch alive for days, not weeks.
- PR titles follow Conventional Commits: `feat(mon): add adverts map`.
- Required checks: CI, `go vet`, `gofmt` and the test suite.
- Release tags are created on `main` after CI passes.
- There is no long-lived `develop` branch.

## Commits

Use Conventional Commits. The scope is the component or the repository area:

```text
feat(mon): add adverts map
fix(dst): let kammon write its config dir
docs(docs): describe the one-tag release
chore(release): v0.9.0
```

Scopes: `kam`, `mon`, `dst`, `docs`, `release`.
