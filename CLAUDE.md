# temporal-ha-k8s

Demonstrates Temporal's active/passive high availability
across two Kubernetes clusters, using multi-cluster (XDC)
replication — for testing and development only, **not**
production-ready.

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
task up                      # both clusters, connected, namespace created
task up-dev                  # same, from a local registry instead of GHCR
task dev-sync                # re-push the artifact and nudge both clusters
task status                  # replication state on both sides
task failover TO=cluster-b   # promote cluster-b to active
task down                    # tear everything down
```

## Modules

- `bootstrap/kind/` — kind topology, one file per cluster
  (they differ only in host ports)
- `bootstrap/fluxcd/` — applied with `kubectl apply -k`:
  the `OCIRepository` and the four layer `Kustomization`s
  in `base/`, and one overlay per cluster carrying the
  `cluster-config` ConfigMap — the only per-cluster
  configuration in the repo. The `*-dev` overlays repoint
  the source at a local registry
- `deploy/` — the content of the OCI artifact, identical on
  both clusters. Four layers reconciled in order via
  `dependsOn`: `crds` (Gateway API as a remote base),
  `infra` (CloudNativePG and Traefik), `temporal` (CNPG
  `Cluster` and the Temporal HelmRelease), `routing`
  (Gateway, routes and the replication NodePort)
- `taskfiles/cluster.yml` — the single deployment
  procedure, included twice with different vars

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

## Conventions

- Line length limits for readability:
  - Text / Markdown: 80 columns max
  - Code / YAML: 120 columns max
- Follow standard Markdown conventions: blank line
  before and after headings, blank line before and
  after lists, fenced code blocks with a language tag
- Always use the latest stable version of charts, images,
  and tools — verify against the official source before
  pinning. The one exception is the PostgreSQL operand,
  held at major 16 (see project memory).
- Some values are correctness constraints, not
  preferences: `numHistoryShards` and
  `failoverVersionIncrement` must be identical on both
  clusters, while `initialFailoverVersion` must be unique
  per cluster. The shared half is literal in `deploy/`,
  which both clusters pull from the same artifact; the
  unique half comes from the `cluster-config` ConfigMap
  through Flux `postBuild` substitution. Adding a Temporal
  value means deciding which of the two it is.
- Flux substitutes in strict mode: an unresolved `${...}`
  fails the whole layer, so a literal `${...}` bound for a
  downstream tool must be written `$${...}`.
- XDC peering, global-namespace creation and failover are
  imperative operations in `Taskfile.yml`. They are
  cross-cluster or act on runtime state, and declaring them
  would have Flux reconcile a failover away.
- The repo ships no application code, deliberately. Do not
  add a worker without asking.
