---
name: Database in-cluster, one CNPG per cluster
description: >-
  Each kind cluster runs its own CloudNativePG operator and
  its own PostgreSQL instance
type: project
---

# Database in-cluster, one CNPG per cluster

Each kind cluster runs its own CloudNativePG operator and
its own single-instance PostgreSQL, both declared in
`k8s/database.yaml` and applied identically to both sides.

**Why:** topological realism. Each cluster is a
self-contained region, and pods reach the database through
the ordinary `temporal-postgresql-rw` service with no
cross-network plumbing. The rejected option is an external
PostgreSQL run outside Kubernetes through Docker Compose.

The trade-off is accepted: a kind PVC is a hostPath inside
the node container, so `kind delete cluster` destroys that
cluster's data. The demo can therefore show a cluster being
*lost*, but not being rebuilt and resynchronising from its
peer. An external Compose PostgreSQL would have decoupled
persistence lifetime from cluster lifetime and kept that
scenario; the simpler topology is preferred.

**How to apply:** keep persistence independent per cluster —
XDC requires it (see [XDC replication, not shared-database
failover](project_xdc_over_shared_db.md)). If the
rebuild-and-resync scenario is ever wanted, revisit the
external-Compose option rather than trying to persist kind
volumes.
