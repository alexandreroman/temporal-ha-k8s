# Temporal Multi-Cluster Replication on Kubernetes

Demonstrates Temporal's multi-cluster (XDC) replication
across two Kubernetes clusters, giving active/passive high
availability with namespace failover — for testing and
development only, **not** production-ready.

See [README.md](README.md) for full documentation.

## Tech stack

- **Temporal** — multi-cluster replication (XDC), global
  namespaces, namespace failover
- **Kubernetes** (Kind) — two local single-node clusters
- **CloudNativePG** — one PostgreSQL instance per cluster;
  in XDC nothing is shared at the storage layer
- **Traefik + Gateway API** — Web UI and client gRPC
- **Flux CD** — GitOps; each cluster reconciles itself from
  an OCI config artifact. The `flux` CLI only publishes the
  artifact, it never touches a cluster
- **Task** — task runner (`Taskfile.yml`)

## Build & run

```sh
task up                      # both clusters, connected, namespace, demo app
task up-dev                  # same, from a local registry instead of GHCR
task dev-sync                # re-push the artifact and nudge both clusters
task status                  # replication state on both sides
task failover TO=cluster-b   # promote cluster-b to active
task demo-up                 # restart the demo app on http://127.0.0.1:8080
task demo-reset              # terminate the heartbeat, so a fresh one starts
task demo-down               # stop the demo app on its own
task down                    # tear everything down, demo app included
```

Every host-global value — the six published host ports, the two
kind cluster names, the XDC network and its subnet, the node and
registry addresses, the dev registry container, the demo app's
Compose project — is a var at the top of `Taskfile.yml`, holding
the fixed value a plain checkout runs on. In a Casper workspace
`task worktree-init` derives the whole set from `CASPER_PORT`
into an untracked root `.env` that `Taskfile.yml` loads, so
several workspaces run the stack side by side. The Temporal
cluster names `cluster-a`/`cluster-b` are deliberately not
derived: they have to match across the XDC pair.

## Modules

- `bootstrap/kind/` — `cluster.yaml`, the single kind topology,
  a template whose only placeholders are the two host ports;
  `kind-create` renders it per cluster into `.task/render/`
- `bootstrap/fluxcd/` — applied with `kubectl apply -k`:
  the `OCIRepository` and the four layer `Kustomization`s
  in `base/`, and one overlay per cluster carrying the
  `cluster-config` ConfigMap — the only per-cluster
  configuration in the repo. The `*-dev` overlays repoint
  the source at a local registry; `up-dev` applies an overlay
  rendered into `.task/render/` instead, carrying the registry
  address this copy of the stack uses
- `deploy/` — the content of the OCI artifact, identical on
  both clusters. Four layers reconciled in order via
  `dependsOn`: `crds` (Gateway API as a remote base),
  `infra` (CloudNativePG and Traefik), `temporal` (CNPG
  `Cluster` and the Temporal HelmRelease), `routing`
  (Gateway, routes and the replication NodePort)
- `app/` — the demo application, in Go, deployed with
  Docker Compose outside both clusters: two frontend
  instances (UI + API, one per Temporal cluster), two
  workers, and Traefik in front. It observes the failover
  through Temporal's public API and never takes part in it
- `taskfiles/cluster.yml` — the single deployment
  procedure, included twice with different vars
- `taskfiles/demo.yml` — the demo app's Compose lifecycle
- `.github/workflows/publish.yml` — pushes the OCI config
  artifact to GHCR and moves the `stable` tag that `task up`
  consumes

## Agents

Use the following agents (from the
[skillbox](https://github.com/alexandreroman/skillbox)
plugin) for all code tasks:

- **code-writer** — for ANY task that writes,
  modifies, or refactors code or YAML manifests.
  This includes one-line fixes, label changes,
  resource-limit tweaks, and annotation updates.
  Never use the Edit or Write tools directly on
  source files — always delegate to this agent.
- **code-reviewer** — for read-only code review
  before merging or when investigating issues.

## Memory

Project decisions, conventions, and context live under
`.claude/project-memory/`. Use the **project-memory**
skill (from the
[skillbox](https://github.com/alexandreroman/skillbox)
plugin) to recall relevant entries when a task would
benefit from prior context, and to persist new decisions,
references, or workflow preferences worth carrying across
conversations.

Do not eagerly load every entry at the start of a
conversation — consult `MEMORY.md` and pull specific notes
only when the current task touches them.

Never use the built-in auto-memory system
(`~/.claude/projects/.../memory/`) for project context —
it is local and not shared with the team.

Coding conventions live there too — Markdown style, version
policy, the shared vs per-cluster Temporal configuration
split, and what stays imperative in Task. Read `MEMORY.md`
before writing any file, and open the notes it points at
that the task touches.

## Conventions

Line length limits, which apply to every edit:

- Text / Markdown: 80 columns max
- Code / YAML: 120 columns max
