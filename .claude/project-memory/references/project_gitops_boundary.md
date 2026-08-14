---
name: Operations outside GitOps
description: >-
  XDC peering and namespace failover are Task operations,
  never declared in the reconciled artifact
type: project
---

# Operations outside GitOps

Three operations belong to `Taskfile.yml` and must not be
declared in the reconciled artifact:

- **`task xdc-connect`** — `temporal operator cluster
  upsert` on each side. Peering is a cross-cluster
  operation: it needs both frontends reachable and an
  address that belongs to the *other* cluster, which no
  single cluster's desired state can express.
- **`task namespace-create`** — the global namespace is
  created once against cluster-a and propagates from there,
  so it is not a per-cluster resource either.
- **`task failover`** — promoting a cluster raises the
  namespace failover version. That is runtime metadata, not
  configuration.

**Why:** a failover is a deliberate *divergence* from the
declared state. Anything in the artifact that carried the
active cluster — a Job, a namespace manifest — would have
Flux reconcile the cluster back to the pre-failover state,
silently undoing the behaviour the project exists to
demonstrate. Peering has a weaker but similar problem: as a
Job it would shell out to the Temporal CLI, gaining a
reconciliation loop and losing the retry semantics the
convergence windows require.

**How to apply:** keep these three operations in the root
Taskfile. When tempted to declare namespace state
declaratively, note that the gates and retries they rely on
are documented in [Temporal XDC bootstrap
constraints](project_xdc_bootstrap.md) — a reconciler with a
fixed interval is not a substitute for them.
