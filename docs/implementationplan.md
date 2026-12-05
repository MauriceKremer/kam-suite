# Conversion Plan: `kam-suite` Monorepo

## 0. Goals

- Combine `kam`, `kammon` and `kamstack` into one repository (`kam-suite`) while keeping each component as its own Go module.
- Make one tag produce one release containing all three binaries.
- Consolidate shared docs, Pages content and release automation at the root.
- Remove cross-repo references; let a single root `AGENTS.md` describe the whole system.
- Turn kamstack’s operational procedures into documented “skills”.
- Define naming, branching, coding and dependency conventions for feature work.

Non-goals: renaming the `kamstack` binary (keep `kamstack`; rename only the repository/workspace if desired), rewriting application code, changing the KAM API.

---

## 1. Check out the repositories

```bash
mkdir -p ~/work/kam-migration && cd ~/work/kam-migration

git clone https://github.com/MauriceKremer/kam.git
git clone https://github.com/MauriceKremer/kammon.git
git clone https://github.com/MauriceKremer/kamstack.git

# Optional: verify clean state
for r in kam kammon kamstack; do
  git -C "$r" status --short
  git -C "$r" log -1 --oneline
done
```

Recommended: preserve history with `git subtree` rather than copying files. If history is not required, skip to §3.

```bash
mkdir kam-suite && cd kam-suite
git init
git commit --allow-empty -m "chore: initialise kam-suite monorepo"

git subtree add --prefix kam      ../kam      main
git subtree add --prefix kammon   ../kammon   main
git subtree add --prefix kamstack ../kamstack main
```

If `main` is not the default branch, substitute the correct branch.

---

## 2. Target layout

```text
kam-suite/
├── AGENTS.md                     # single source of truth for agents/contributors
├── README.md                     # project overview, quick start
├── LICENSE                       # one root licence (verify compatibility)
├── go.work                       # use ./kam ./kammon ./kamstack
├── go.work.sum
├── .gitignore                    # root ignores, no per-repo duplicates
├── .goreleaser.yaml              # one release config for all binaries
├── .github/
│   └── workflows/
│       ├── ci.yml
│       ├── release.yml
│       └── pages.yml
├── docs/                         # shared, published docs
│   ├── index.html                # GitHub Pages landing page
│   ├── manuals/                  # user manuals (from all repos)
│   ├── kam-api/                  # shared KAM API contract
│   ├── BRANCHING.md
│   ├── CONVENTIONS.md
│   └── RELEASING.md
├── skills/                       # agent skills for kamstack operations
│   ├── kamstack-setup.md
│   ├── kamstack-doctor.md
│   ├── kamstack-update.md
│   ├── kamstack-usb.md
│   └── release.md
├── scripts/
│   ├── install.sh                # published release asset
│   └── release.sh                # thin wrapper around GoReleaser (optional)
├── kam/
│   ├── go.mod
│   ├── cmd/...
│   ├── docs/                     # KAM-specific plans/features only
│   └── ...
├── kammon/
│   ├── go.mod
│   ├── cmd/kammon
│   ├── docs/                     # KAMmon-specific plans/features only
│   └── ...
└── kamstack/
    ├── go.mod
    ├── main.go
    ├── docs/                     # kamstack-specific plans/features only
    ├── stack.yml                 # optionally generated; see §7
    └── ...
```

Keep component-specific `docs/PLAN.md`, `docs/requirements/`, `docs/DECISIONS.md` inside their component folders. Move only **shared** material (manuals, Pages `index.html`, KAM API contract, branching/conventions/releasing docs) to root `docs/`.

---

## 3. Clean the component folders

After the subtree/copy step:

1. Remove per-repo VCS and CI metadata:
   ```bash
   rm -rf kam/.git kammon/.git kamstack/.git
   rm -rf kam/.github kammon/.github kamstack/.github
   ```
2. Remove per-repo `AGENTS.md` files once the root `AGENTS.md` exists. If you want thin pointers, replace them with a one-line file: `See ../../AGENTS.md`.
3. Remove duplicated release automation:
   - `kamstack/scripts/release.sh` → move to root `scripts/release.sh` or delete in favour of GoReleaser.
   - Per-repo release workflows → replace with root `.github/workflows/release.yml`.
   - Per-repo Pages workflows → replace with root `pages.yml`.
4. Move shared docs:
   - `kammon/docs/kam-api/` → `docs/kam-api/`
   - `kammon/docs/index.html` (or equivalent Pages entry) → `docs/index.html`
   - Any manuals under `kam/docs`, `kammon/docs`, `kamstack/docs` that are user-facing → `docs/manuals/`
5. Move `kamstack/install.sh` → `scripts/install.sh` and update release config to publish it.
6. Delete generated artefacts, local configs and binaries:
   ```bash
   find . -name 'kammon.local.yml' -o -name '*.prev' -o -name 'kam.db*' -delete
   ```
   Keep sample configs (`kammon.yml`, `kam.yml`) and test fixtures.
7. Consolidate `.gitignore` entries at root; remove per-repo `.gitignore` files or keep only module-specific exceptions.
8. Verify one licence applies to all three components. If licences differ, keep per-component `LICENSE` files and document this in root `README.md`.

---

## 4. Root `AGENTS.md`

Create one root `AGENTS.md` that replaces all cross-repo references. Suggested sections:

1. **What this repository is** — KAM + KAMmon + kamstack as a matched stack.
2. **Layout** — table of top-level folders and what lives where.
3. **Build and test** — commands for each module and for the whole workspace:
   ```bash
   go work sync
   go build ./...
   go test -race ./...
   go vet ./...
   gofmt -l .
   ```
   Note that `go build ./...` from root builds all modules because of `go.work`.
4. **Where plans and requirements live** — `kam/docs/PLAN.md`, `kammon/docs/PLAN.md`, `kamstack/docs/PLAN.md`; shared docs in `docs/`.
5. **Skills** — pointer to `skills/` for operational procedures.
6. **Conventions** — link to `docs/BRANCHING.md` and `docs/CONVENTIONS.md`, or inline the short version.
7. **Release** — link to `docs/RELEASING.md`; one tag, GoReleaser.
8. **Dependency policy** — stdlib first; new dependency requires a decision record.
9. **Agent rules** — no cross-repo URLs, no duplicated instructions, update root docs when layout changes.

Do not duplicate the full manual in `AGENTS.md`; link to `docs/` and `skills/`.

---

## 5. Consolidate documentation

- `docs/index.html`: the GitHub Pages landing page. Update links to point to `docs/manuals/...` and to the single release page.
- `docs/manuals/`: all user-facing manuals. Keep filenames stable where possible to avoid breaking external links.
- `docs/kam-api/`: the shared API contract. Replace `kammon/docs/kam-api/KAM_COMMIT` with either:
  - the current monorepo commit hash generated at release time, or
  - remove it and document that the contract is versioned with the monorepo tag.
- Component `docs/` keep only component-specific plans, requirements and decisions. Remove references such as “see the kammon repo”; replace with relative paths inside the monorepo.

Root `README.md` should contain:
- one-paragraph overview,
- quick start (`go run`, Pi install),
- link to `docs/index.html`, `docs/manuals/`, `AGENTS.md`, `docs/RELEASING.md`,
- note that `kamstack` remains the operational binary and is not renamed.

---

## 6. Convert kamstack functions into skills

Create `skills/` at the root. Each skill is a short Markdown file describing when and how to use a kamstack capability. Keep implementation in `kamstack/`; the skill is the documented procedure for humans and agents.

Suggested format:

```markdown
---
name: kamstack-doctor
description: Produce a bug-report health report for a KAM/KAMmon node.
---

# When to use
Use when a node misbehaves, after an update, or before opening an issue.

# Command
sudo kamstack doctor

# Expected result
A readable report of versions, paths, units, HTTP status, disk and journal.

# Follow-up
Attach the output to the issue. Do not delete kam.db.
```

Skills to create from existing kamstack commands:

| Skill | kamstack command |
|---|---|
| `kamstack-setup.md` | `kamstack setup` |
| `kamstack-status.md` | `kamstack status` |
| `kamstack-logs.md` | `kamstack logs -f` |
| `kamstack-usb.md` | `kamstack usb` |
| `kamstack-doctor.md` | `kamstack doctor` |
| `kamstack-update.md` | `kamstack update --check` / `kamstack update` |
| `kamstack-rollback.md` | manual `.prev` rollback |
| `release.md` | tag + GoReleaser |

Reference these from `AGENTS.md` and from `docs/manuals/`. This removes the need to repeat operational steps in multiple READMEs.

---

## 7. Release automation with GoReleaser

Create root `.goreleaser.yaml` with three builds:

```yaml
version: 2

builds:
  - id: kam
    dir: kam
    main: ./cmd/kam          # adjust to actual main package
    binary: kam
    goos: [linux]
    goarch: [amd64, arm64, arm]
    goarm: [7]

  - id: kammon
    dir: kammon
    main: ./cmd/kammon
    binary: kammon
    goos: [linux]
    goarch: [amd64, arm64, arm]
    goarm: [7]

  - id: kamstack
    dir: kamstack
    main: .
    binary: kamstack
    goos: [linux]
    goarch: [amd64, arm64, arm]
    goarm: [7]
```

Add:
- `archives` for `kam_<version>_linux_<arch>.tar.gz`, `kammon_...`, `kamstack_...`.
- `checksum` → `SHA256SUMS`.
- `release.extra_files` → `scripts/install.sh`, `manifest.json` (if generated).
- A small `tools/manifest` step (existing in kamstack) can run as a GoReleaser `before` hook or a separate workflow step to generate `manifest.json` with the same version for all three binaries.

Release flow:

1. Merge to `main`; CI passes.
2. Tag once:
   ```bash
   git tag -a v0.9.0 -m "kam-suite v0.9.0"
   git push origin v0.9.0
   ```
3. `release.yml` triggers GoReleaser, which builds all three binaries and publishes one GitHub Release.
4. On each Pi:
   ```bash
   sudo kamstack update --check
   sudo kamstack update
   ```

`kamstack/stack.yml` can remain temporarily as a generated pin file, but simplify it to one version:

```yaml
version: v0.9.0
components:
  kam: v0.9.0
  kammon: v0.9.0
```

Better long-term: remove `stack.yml` and have `kamstack` read `manifest.json` from its own release, because the monorepo tag already guarantees the pair. If you keep `stack.yml`, generate it during release and never edit it by hand.

CI workflows:

- `ci.yml`: on push/PR, `go work sync`, `go build ./...`, `go test -race ./...`, `go vet ./...`, `gofmt -l .`.
- `release.yml`: on tag `v*`, run GoReleaser.
- `pages.yml`: on changes under `docs/`, deploy `docs/` to GitHub Pages.

Remove all per-component release and Pages workflows.

---

## 8. Naming and coding conventions for feature development

Document these in `docs/CONVENTIONS.md` and summarise in `AGENTS.md`.

### Requirement and feature IDs

Use a stable, component-prefixed scheme:

```text
<COMPONENT>-<AREA>-<NN>
```

Examples:
- `KAM-API-01`
- `MON-AD-01` (KAMmon Adverts)
- `DST-REL-01` (kamstack distribution/release)

Rules:
- `COMPONENT` is `KAM`, `MON` or `DST`.
- `AREA` is a short uppercase area (`API`, `AD`, `AUD`, `REL`, `USB`, …).
- `NN` is a zero-padded sequence within the area.
- Requirement files live in the component’s `docs/requirements/` and use the ID in the filename: `MON-AD-01-adverts-page.md`.
- One requirement per file; link decisions from `docs/DECISIONS.md`.

### Branching pattern

Use trunk-based development with short-lived branches:

```text
main
feat/<component>/<short-slug>       # e.g. feat/mon/adverts-map
fix/<component>/<short-slug>        # e.g. fix/dst/readwrite-paths
docs/<short-slug>
chore/<short-slug>
release/vX.Y.Z                      # only if a release needs stabilisation
hotfix/vX.Y.Z                       # branched from the release tag
```

Rules:
- `main` is always releasable and protected.
- Feature branches branch from `main`, live less than a few days, and merge via squash-merge PR.
- PR title follows Conventional Commits: `feat(mon): add adverts map`.
- Required checks: CI, `go vet`, `gofmt`, tests.
- Release tags are created on `main` after CI passes.
- No long-lived `develop` branch.

### Commit messages

Use Conventional Commits:

```text
feat(mon): add adverts map
fix(dst): let kammon write its config dir
docs(kam): document API contract
chore(release): v0.9.0
```

Scope is the component (`kam`, `mon`, `dst`, `docs`, `release`).

### Go coding conventions

- Standard library first; prefer existing dependencies over new ones.
- Any new external dependency requires a decision record in `docs/DECISIONS.md` stating the problem, alternatives, and why stdlib or an existing dependency is insufficient.
- No CGO unless a hardware requirement makes it unavoidable; document it.
- `gofmt`, `go vet`, `go test -race ./...` must pass.
- Package names: lowercase, no underscores. Exported identifiers have doc comments.
- Error handling: wrap with `%w`; do not log and return the same error.
- Functions that do I/O take `context.Context` as the first argument.
- Config keys remain `snake_case` for compatibility; Go struct fields are `CamelCase` with explicit tags.
- Tests: table-driven where practical; keep test fixtures in `testdata/`; no network access in unit tests.
- Keep modules independent: `kam` must not import `kammon` or `kamstack`; `kammon` must not import `kamstack`; shared code goes into a new small module only if justified by a decision record.
- Generated files are marked and regenerated by a documented command.

### Documentation conventions

- Shared docs in root `docs/`; component plans in `<component>/docs/`.
- No absolute GitHub URLs to sibling repos; use relative paths.
- Every new feature updates its component `PLAN.md` and, if user-facing, `docs/manuals/`.
- Every operational procedure that agents should follow gets a skill in `skills/`.

---

## 9. Verification checklist

Status on 2026-11-29: the conversion is implemented on `main`. Locally verified
items are ticked; the remaining items need a remote push or a real Pi.

- [x] `go work sync` succeeds.
- [x] `go build all` builds `kam`, `kammon` and `kamstack`. (`go build ./...`
      from the root does not work: the root is not a module. This replaces the
      command in §4 and §7.)
- [x] `go test -race ./kam/... ./kammon/... ./kamstack/...` passes for all modules.
- [x] `go vet ./kam/... ./kammon/... ./kamstack/...` and `gofmt -l kam kammon kamstack` are clean.
- [x] Root `docs/index.html` and the manual links resolve and return 200 on the
      live site (`https://mauricekremer.github.io/kam-suite/`), 2026-11-29.
- [x] `AGENTS.md` contains no references to the old separate repositories.
- [x] No per-component `AGENTS.md` content remains; each is a one-line pointer.
- [x] `skills/` covers setup, status, logs, usb, doctor, update, rollback and release.
- [ ] `release.yml` on a real tag produces one release with three binaries,
      `SHA256SUMS`, `manifest.json` and `install.sh`. The same pipeline passes
      `goreleaser check` and `goreleaser release --snapshot --clean` locally; a
      tag push is the remaining step.
- [ ] `kamstack update --check` on a Pi reads the new manifest and reports correctly.
- [ ] `kamstack doctor` still works after the layout change (code is unchanged
      and its tests pass; needs a Pi smoke test).
- [x] Per-repo `.github` folders and release scripts are removed.
- [ ] Branch protection on `main` requires CI (GitHub repository setting).
- [x] Enable Pages with **Source: GitHub Actions** (set on 2026-11-29; the
      `Pages` workflow deployed successfully).

---

## 10. Rollout order

1. [x] Create the monorepo with subtree history.
2. [x] Add `go.work`; verify build and tests.
3. [x] Move shared docs, Pages entry, manuals and KAM API contract to root `docs/`.
4. [x] Clean component folders and remove per-repo CI/AGENTS/release scripts.
5. [x] Write root `AGENTS.md`, `README.md`, `docs/BRANCHING.md`, `docs/CONVENTIONS.md`, `docs/RELEASING.md`.
6. [x] Create `skills/` from kamstack commands.
7. [x] Add root CI, Pages and GoReleaser workflows.
8. [x] Test a pre-release tag in a fork or with `goreleaser release --snapshot`.
9. [ ] Tag the first real monorepo release.
10. [ ] Update the Pi using `kamstack update`; keep the old repos archived/read-only with a pointer to `kam-suite`.

Keep the `kamstack` binary name unchanged. The repository becomes `kam-suite`; the operational tool remains `kamstack`.

## Manual languages

Translating the reader manuals into Dutch, German, French and Spanish, with the
English pages untouched at their current URLs, is planned in
[PLAN-Manuals-I18n.md](PLAN-Manuals-I18n.md) (DOC-MAN-01..10, MONO-08..MONO-13).
Requirements: [manuals/REQUIREMENTS.md](manuals/REQUIREMENTS.md).
