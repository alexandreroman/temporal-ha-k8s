---
name: Shared vs per-cluster configuration split
description: >-
  What must be identical across the XDC group, and
  where cluster-specific identity lives
type: project
---

# Shared vs per-cluster configuration split

Configuration is shared by construction, and only a
cluster's own identity is allowed to differ:

- `helm/temporal/values.yaml` — everything the XDC group
  must agree on.
- `helm/temporal/values-cluster-{a,b}.yaml` — only
  `currentClusterName` and that cluster's
  `clusterInformation` entry. Helm deep-merges the two.
- `helm/traefik/values.yaml`, `helm/cloudnative-pg/values.yaml`
  — fully shared, no per-cluster variant.
- `k8s/database/` — applied identically, no overlay.
- `k8s/routing/base/` + thin `cluster-{a,b}` overlays that
  patch nothing but the public hostname.
- `taskfiles/cluster.yml` — one deployment procedure,
  included twice with different vars.

**Why:** several of these values are not merely tidy to
share, they are correctness constraints. `temporal
operator cluster upsert` refuses a peer whose
`numHistoryShards` differs, because replication streams
are sharded on it. `failoverVersionIncrement` must be
identical and strictly greater than every
`initialFailoverVersion`, or failover-version arithmetic
diverges and divergent histories can no longer be
resolved deterministically. `masterClusterName` must name
the same cluster on both sides. Conversely
`initialFailoverVersion` must be **unique** per cluster
(1 for cluster-a, 2 for cluster-b), since it is the stamp
that attributes a conflicting history to a cluster.

**How to apply:** before adding a Temporal value, decide
which of the two files it belongs in. If in doubt it
belongs in the shared one. Never duplicate a value into
both per-cluster files — that is how the two sides drift
apart silently.
