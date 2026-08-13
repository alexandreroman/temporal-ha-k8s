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
- **Helm + kubectl** — imperative deployment, no GitOps
- **Task** — task runner (`Taskfile.yml`)

## Build & run

```sh
task up                      # both clusters, connected, namespace created
task status                  # replication state on both sides
task failover TO=cluster-b   # promote cluster-b to active
task down                    # tear everything down
```

## Modules

- `bootstrap/kind/` — kind topology, one file per cluster
  (they differ only in host ports)
- `helm/` — chart values; `temporal/values.yaml` is shared
  by both clusters, `temporal/values-cluster-{a,b}.yaml`
  carry only a cluster's own identity
- `k8s/database.yaml` — namespace and CNPG cluster, applied
  identically to both sides
- `k8s/routing/` — Gateway, routes and the replication
  NodePort, applied identically to both sides; no route
  matches on a hostname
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
  per cluster. Adding a Temporal value means deciding
  whether it is shared or per-cluster.
- The repo ships no application code and no GitOps
  tooling, both deliberately. Do not add a worker or
  reintroduce Flux without asking.
