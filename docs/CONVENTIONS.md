# Conventions

This file covers requirement ids, Go style, documentation rules and the
dependency policy for the whole repository. Component-specific conventions stay
in the component docs.

## Requirement and feature ids

Use a stable, component-prefixed scheme:

```text
<COMPONENT>-<AREA>-<NN>
```

Examples:

- `KAM-API-01` (KAM API)
- `MON-AD-01` (KAMmon adverts)
- `DST-REL-01` (kamstack distribution/release)
- `DOC-MAN-01` (shared manuals, published documentation)

Rules:

- `COMPONENT` is `KAM`, `MON`, `DST` or `DOC`. `DOC` covers shared, published
documentation that describes more than one component (MONO-08).
- `AREA` is a short uppercase area (`API`, `AD`, `AUD`, `REL`, `USB`, ...).
- `NN` is a zero-padded sequence within the area.
- Requirement files live in the component's `docs/requirements/` and use the
  id in the filename: `MON-AD-01-adverts-page.md`.
- One requirement per file; decisions are recorded in the component's decision
  log and, for repository-wide decisions, in [DECISIONS.md](DECISIONS.md).

## Go style

- Standard library first; prefer an existing dependency over a new one.
- Any new external dependency requires a decision record in
  [DECISIONS.md](DECISIONS.md) stating the problem, the alternatives and why the
  standard library or an existing dependency is insufficient.
- No CGO unless a hardware requirement makes it unavoidable; document it.
- `gofmt`, `go vet` and `go test -race` must pass.
- Package names are lowercase without underscores. Exported identifiers have
  doc comments.
- Wrap errors with `%w`; do not log and return the same error.
- Functions that do I/O take `context.Context` as the first argument.
- Config keys remain `snake_case` for compatibility; Go struct fields are
  `CamelCase` with explicit tags.
- Tests are table-driven where practical, fixtures live in `testdata/`, and unit
  tests do not touch the network.
- Keep modules independent: `kam` must not import `kammon` or `kamstack`;
  `kammon` must not import `kamstack`. Shared code goes into a new small module
  only when a decision record justifies it.
- Mark generated files and document the command that regenerates them.

## Documentation

- Shared documentation lives in root `docs/`; component design, feature docs and
  decisions live in `<component>/docs/`.
- Do not link to sibling repositories with absolute GitHub URLs. Use relative
  paths inside this repository.
- Every new feature updates its feature doc under `<component>/docs/requirements/`
  (KAM: `<component>/docs/Feature*.md`) and, if user-facing, `docs/manuals/`.
- Every operational procedure an agent should follow gets a skill in `skills/`.
- Manuals follow [skills/kam-manuals-style.md](../skills/kam-manuals-style.md).

## Commands

```sh
go work sync
go build all
go vet ./kam/... ./kammon/... ./kamstack/...
go test -race ./kam/... ./kammon/... ./kamstack/...
gofmt -l kam kammon kamstack
```
