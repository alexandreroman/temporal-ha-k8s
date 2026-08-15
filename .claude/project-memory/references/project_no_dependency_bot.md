---
name: Dependency versions are bumped by hand
description: >-
  The project runs no automated dependency-update bot;
  every pinned version is raised manually
type: project
---

# Dependency versions are bumped by hand

The project runs no automated dependency-update bot.
Every pinned version is raised by hand, and they live in
the deployment tree and in the demo application:

- one `chart.spec.version` per HelmRelease under `deploy/`
- the Gateway API release URL in
  `deploy/crds/kustomization.yaml`
- the PostgreSQL operand image in
  `deploy/temporal/cluster-postgresql.yaml`
- `FLUX_VERSION` in `taskfiles/cluster.yml`, and the action
  version in `.github/workflows/publish.yml`
- the demo application's own pins: `GO_VERSION`,
  `TAILWIND_VERSION` and the distroless base tag in
  `app/Dockerfile`, the Traefik image in `app/compose.yaml`,
  the dev registry image in `Taskfile.yml`, and the module
  dependencies in `app/go.mod`

**Why:** the whole dependency surface is a handful of
pinned versions a person reviews in one pass. A bot costs
a configuration to maintain and a stream of PRs to triage
for that, and it would have to be taught the two
constraints a human already applies: the PostgreSQL major
is held at 16, and the values an XDC group shares have to
move on both clusters together.

Chart versions sit next to the values they configure, so
`grep -rn 'version:' deploy/` is what enumerates them. The
rejected option is a single list of versions in one file,
because it separates a chart's version from the values that
have to move with it.

**How to apply:** raise versions manually, picking the
current stable release per [Use latest stable
versions](feedback_latest_stable_versions.md). Do not add
Renovate, Dependabot or any other dependency-update bot
without asking the user first — adding one means deciding
how it learns the PostgreSQL major hold, see
[CloudNativePG PostgreSQL major
version](feedback_cnpg_postgres_major.md).
