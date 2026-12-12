# AGENTS.md

This is the single source of working rules for the `kam-suite` repository. It
covers KAM, KAMmon and kamstack together. Read the section that matches your
task, then open the component docs it points to.

## What this repository is

`kam-suite` is one repository holding three matched Go modules around a
MeshCore radio node:

- **KAM** does the radio work: KISS framing, decoding, SQLite persistence, room
  servers, Starlark automation and a local REST API.
- **KAMmon** is a web monitor and client of KAM's REST API. KAM never depends on
  KAMmon.
- **kamstack** installs, controls and updates a paired KAM + KAMmon node on a
  Raspberry Pi. It is the only place where the two are described as a pair.

The three build from one tag and ship in one GitHub release. The binary names
stay `kam`, `kammon` and `kamstack`.

## Layout

| Path | Purpose |
|---|---|
| `kam/` | KAM module (`kam.bytecoder.nl`), its feature plans and manuals source |
| `kammon/` | KAMmon module (`kammon.bytecoder.nl`), design, requirements and plan |
| `kamstack/` | kamstack module (`kamstack.bytecoder.nl`), distribution plan and decisions |
| `docs/` | Shared, published documentation: Pages landing page, manuals, KAM API contract |
| `skills/` | Agent skills: kamstack operations, release work and the component style guides |
| `scripts/` | Shared scripts: `install.sh`, `release.sh`, `prepare-release.sh`, git hooks |
| `e2e/` | KAMmon's browser tests: Playwright against `kammon -demo` (MONO-14) |
| `go.work` | Go workspace that ties the three modules together |
| `.goreleaser.yaml` | The one release build: three binaries, archives, checksums |
| `.github/workflows/` | Root CI, release and Pages workflows |
| `AGENTS.md` | This file |

Component plans and decisions stay inside their module:

| Component | Read before changing code |
|---|---|
| KAM | [kam/AGENTS.md](kam/AGENTS.md) pointer, [kam/docs/](kam/docs/) |
| KAMmon | [kammon/AGENTS.md](kammon/AGENTS.md) pointer, [kammon/docs/DESIGN.md](kammon/docs/DESIGN.md), [kammon/docs/requirements/](kammon/docs/requirements/) |
| kamstack | [kamstack/AGENTS.md](kamstack/AGENTS.md) pointer, [kamstack/docs/DESIGN.md](kamstack/docs/DESIGN.md) |

## Build and test

```sh
go work sync
go build all
go vet ./kam/... ./kammon/... ./kamstack/...
go test -race ./kam/... ./kammon/... ./kamstack/...
gofmt -l kam kammon kamstack

cd e2e && npm ci && npx playwright install chromium && npx playwright test
```

The browser tests are the only Node toolchain in the repository, they are not
part of any release build, and they change nothing about how the three modules
build.

`go build ./...` from the repository root does not work because the root is not
a module. Use `go build all`, or name the modules explicitly. Run a single
module's tests from its directory when iterating.

## Shared philosophy

All three components are for enthusiasts: pragmatism and easy setup come before
strict design and security hardening.

- Choose the simplest thing that works. One YAML config, sane defaults, one
  static binary, no new dependency unless it clearly pays off.
- Secrets written by hand (passwords, channel keys) are plain text in the YAML
  files by design. Do not add secrets files, environment-variable plumbing or
  file-permission checks unless asked.
- Keep cheap correctness safeguards: input validation, bounded queues and
  memory, HTML escaping, never logging secrets. Skip hardening aimed at a threat
  model beyond a hobbyist's local node.
- Write docs for beginners, in plain words. Record decisions as an id, an
  outcome and the reason.
- Honest labels: say what a number actually means.

## KAM rules

KAM is a single-process Go service with one static binary. SQLite (WAL) is the
embedded store; `kam.yml` stays authoritative for node, radio and channel
settings.

- **Bounded, non-blocking persistence.** A burst of RF traffic must never stall
  packet ingestion. Subscribers enqueue into bounded queues and drop (counted)
  rather than block.
- **One transmit scheduler owns the radio.** Every outbound packet goes through
  the `TxScheduler`: one frame at a time, waits for `TxDone`, priority-ordered,
  inside a duty-cycle/airtime budget.
- **Commit-before-ACK** for room posts: write with `synchronous=FULL`, then ACK.
- **Best-effort optional components.** Automation and rooms failing or disabled
  never stop radio ingestion and persistence.
- **Extensibility through seams.** Per-payload parsers and subscription seams
  (`SubscribeGroupText`, `SubscribePackets`).
- **The API transport is capability-free.** `internal/api` imports only the
  standard library and `internal/models`; capabilities arrive through
  consumer-defined interfaces. A guard test enforces this.
- **Graceful, ordered shutdown:** intake stops first, workers flush, then SQLite
  and the serial port close.
- KAM's code and docs never mention KAMmon.

Read [kam/docs/APP_STRUCTURE.md](kam/docs/APP_STRUCTURE.md),
[kam/docs/SYSTEM_DESIGN.md](kam/docs/SYSTEM_DESIGN.md),
[kam/docs/APIdetails.md](kam/docs/APIdetails.md) and
[kam/docs/DECISIONS.md](kam/docs/DECISIONS.md) before changing KAM's runtime or
API. The API contract source of truth is
[kam/docs/FeatureKamApi.md](kam/docs/FeatureKamApi.md).

## KAMmon rules

- **KAM is open, KAMmon is a client.** Never import KAM code (`kam/internal/`).
  Talk REST only.
- **One poller writes the store; pages read the store, never KAM.** A page view
  never waits on KAM. Admin actions are the only calls from a request to KAM,
  one per action, never retried.
- **Memory only, hard-bounded.** No database, no files. A restart backfills from
  KAM's event ring.
- **Minimal tech:** standard-library Go, `yaml.v3` as the only dependency,
  vendored htmx (no CDN), server-rendered `html/template`, server-drawn SVG,
  one CSS file.
- **The server decides access.** Every route is registered with a required
  role; change-routes are not served to viewers at all.
- **Radio text is untrusted.** Escape it; `template.HTML` only for the
  numbers-only SVG chart (test-enforced).
- Contract changes land in KAM first, then
  [docs/kam-api/](docs/kam-api/) and `kammon/testdata/kam/` are refreshed in the
  same slice.

Read [kammon/docs/DESIGN.md](kammon/docs/DESIGN.md),
[kammon/docs/CONTEXT.md](kammon/docs/CONTEXT.md) and the requirement files under
[kammon/docs/requirements/](kammon/docs/requirements/) before changing KAMmon.
UI work follows [skills/kammon-ui-style.md](skills/kammon-ui-style.md).

## kamstack rules

- **The pair exists only here.** Everything about running KAM and KAMmon
  together lives in this module.
- **systemd owns the services.** Never supervise a process, collect or rotate
  logs. `kamstack` starts, stops and reports; `journalctl` keeps the logs.
- **Never destroy data.** Update never touches `/etc/kamstack/*` or the database
  contents, and never deletes `kam.db`. Back up while stopped, swap,
  health-check, roll back on failure.
- **By-id serial paths only.** Write `/dev/serial/by-id/...` into `kam.yml`.
- **Checksums only, no signing.** No auto-update timer until it is asked for.

Read [kamstack/docs/DESIGN.md](kamstack/docs/DESIGN.md) and
[kamstack/docs/DECISIONS.md](kamstack/docs/DECISIONS.md). Operational procedures
are in [skills/](skills/).

## Skills

| Skill | Use when |
|---|---|
| [skills/kamstack-setup.md](skills/kamstack-setup.md) | Installing or reconfiguring a node |
| [skills/kamstack-status.md](skills/kamstack-status.md) | Checking what is running |
| [skills/kamstack-logs.md](skills/kamstack-logs.md) | Following the service logs |
| [skills/kamstack-usb.md](skills/kamstack-usb.md) | Choosing or re-picking the radio |
| [skills/kamstack-doctor.md](skills/kamstack-doctor.md) | Collecting a bug-report health report |
| [skills/kamstack-update.md](skills/kamstack-update.md) | Checking for and applying updates |
| [skills/kamstack-rollback.md](skills/kamstack-rollback.md) | Going back to the previous binaries |
| [skills/release.md](skills/release.md) | Cutting a release |
| [skills/kam-manuals-style.md](skills/kam-manuals-style.md) | Editing manuals in `docs/manuals/` |
| [skills/kammon-ui-style.md](skills/kammon-ui-style.md) | Changing KAMmon's UI |

## Conventions

- [docs/BRANCHING.md](docs/BRANCHING.md): trunk-based branches and Conventional
  Commits.
- [docs/CONVENTIONS.md](docs/CONVENTIONS.md): requirement ids, Go style,
  documentation rules and the dependency policy.
- [docs/RELEASING.md](docs/RELEASING.md): one tag, one release.

Short version:

- Branch from `main`, use `feat/<component>/<slug>`, `fix/<component>/<slug>`,
  `docs/<slug>` or `chore/<slug>`, and merge by squash-merged PR.
- Commit as `feat(mon): add adverts map`; scope is `kam`, `mon`, `dst`, `docs`
  or `release`.
- Keep `main` releasable, protected and CI-checked.

## Dependency policy

- Standard library first; prefer an existing dependency over a new one.
- A new external dependency needs a decision record in
  [docs/DECISIONS.md](docs/DECISIONS.md) stating the problem, the alternatives
  and why the standard library or an existing dependency is not enough.
- No CGO unless a hardware requirement makes it unavoidable, and document it.
- Keep modules independent. Shared code goes into a new small module only if a
  decision record justifies it.

## Agent rules

- Do not add absolute GitHub URLs to sibling repositories. Use relative paths.
  The components now live in one repository.
- Do not duplicate instructions across files. Update this file and link to the
  component docs.
- Do not rename `kam`, `kammon` or `kamstack` binaries.
- When you change the layout, update this file, `README.md` and
  [docs/RELEASING.md](docs/RELEASING.md).
- Every operational procedure an agent should follow gets a file in `skills/`.
- Cite requirement ids (`KAM-...`, `MON-...`, `DST-...`) in commits and tests
  where they exist.
- Never commit databases, binaries, local configs or room keys. They are in
  `.gitignore` for a reason.

## Writing Style & Natural Cadence

Write in clear, direct, and varied human prose rather than smooth, formulaic "AI-default" patterns.

### 1. Ban Overused AI Vocabulary & Transitions
- Avoid cliché AI transitions and filler phrases such as: *delve, tapestry, testament, landscape, game-changer, in today's fast-paced world, it's important to note, at the end of the day, crucial, pivotal, robust, seamless, holistic, leverage, unlock, unleash*.
- Avoid repetitive contrast templates like *"It's not just about X—it's about Y"* or *"Not only X, but also Y"* when a plain statement works better.
- Cut throat-clearing intros and symmetrical wrap-ups that restate what was just said. Start with the point and stop when the point is made.

### 2. Vary Sentence Length and Structure (Burstiness)
- Mix short, blunt sentences with longer, detailed ones so rhythm stays uneven and natural.
- Do not make every paragraph the same length or follow a rigid *Topic sentence -> Three supporting points -> Neat summary* mold.
- Use active voice and concrete verbs instead of padding sentences with nominalizations (*utilization* -> *use*, *facilitate* -> *help*, *make a decision* -> *decide*).

### 3. Keep Word Choice Grounded and Specific
- Favor plain, everyday words over inflated or corporate jargon unless technical accuracy requires the term.
- Anchor claims in concrete examples, specific trade-offs, edge cases, or real constraints rather than abstract generalities.
- Do not force artificial enthusiasm, exclamation marks, or upbeat cheerleading.

### 4. Avoid Mechanical Formatting Cliches
- Do not bold every bullet point lead-in or turn every section into an identical checklist or numbered triad unless structure genuinely helps scanning.
- Vary how you open sections and paragraphs; avoid repeating the exact same phrasing across consecutive items.
- Let minor imperfections in pacing or phrasing exist where they sound natural, while keeping facts, logic, and clarity sharp.
