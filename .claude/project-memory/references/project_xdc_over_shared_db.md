---
name: XDC replication, not shared-database failover
description: >-
  The HA mechanism this project demonstrates, and the
  alternative that is rejected
type: project
---

# XDC replication, not shared-database failover

The active/passive story this project demonstrates is
Temporal **multi-cluster replication** (XDC, also called
Global Namespaces) — the OSS mechanism behind Temporal
Cloud's HA Namespaces.

The rejected alternative is **shared database, cold
standby** — a single PostgreSQL shared by both clusters,
cluster-b scaled to zero, failover by scaling it up and
moving traffic. That is infrastructure failover, not
Temporal replication: it demonstrates nothing about
Temporal itself.

**Why:** XDC is the actual Temporal HA capability. Its
defining properties are what the demo has to make
visible: the unit of replication is the *namespace*, not
the cluster; each cluster owns independent persistence;
replication is asynchronous, so an unplanned failover has
a lag window; and failover is a metadata update on the
namespace, not a data movement.

**How to apply:** keep the demo centred on the namespace
being global and on `temporal operator namespace update
--active-cluster`. A change that makes the two clusters
share state at the storage layer contradicts the whole
premise. Neither cluster is "the passive one" by
configuration — that role is per-namespace, which is why
`bootstrap/fluxcd/cluster-b/cluster-config.yaml` holds two
keys, its name and its failover version, and nothing
marking it standby.
