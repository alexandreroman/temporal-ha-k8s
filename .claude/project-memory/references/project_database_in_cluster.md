# Database in-cluster, one CNPG per cluster

Each kind cluster runs its own CloudNativePG operator and
its own single-instance PostgreSQL
(`k8s/database/cnpg-cluster.yaml`).

**Why:** topological realism. Each cluster is a
self-contained region, and pods reach the database through
the ordinary `temporal-postgresql-rw` service with no
cross-network plumbing. This is a deliberate departure
from an earlier intent to run PostgreSQL outside
Kubernetes through Docker Compose.

The trade-off is accepted: a kind PVC is a hostPath inside
the node container, so `kind delete cluster` destroys that
cluster's data. The demo can therefore show a cluster being
*lost*, but not being rebuilt and resynchronising from its
peer. An external Compose PostgreSQL would have decoupled
persistence lifetime from cluster lifetime and kept that
scenario; the simpler topology was preferred.

**How to apply:** do not reintroduce a shared database —
XDC requires independent persistence per cluster
(see [XDC replication, not shared-database
failover](project_xdc_over_shared_db.md)). If the
rebuild-and-resync scenario is ever wanted, revisit the
external-Compose option rather than trying to persist kind
volumes.
