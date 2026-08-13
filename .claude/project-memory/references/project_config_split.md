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
  must agree on: `numHistoryShards`,
  `failoverVersionIncrement`, `enableGlobalNamespace`, the
  persistence layout, the dynamic config and the resource
  requests.
- `helm/temporal/values-cluster-{a,b}.yaml` — a cluster's
  own identity only: `currentClusterName`,
  `masterClusterName` and that cluster's single
  `clusterInformation` entry. Helm deep-merges the two.
- `helm/traefik/values.yaml`, `helm/cloudnative-pg/values.yaml`
  — fully shared, no per-cluster variant.
- `k8s/database.yaml` — applied identically to both sides.
- `k8s/routing/` — applied identically to both sides. Both
  routes match any authority, so the manifests carry nothing
  cluster-specific and the project needs no Kustomize.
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
resolved deterministically. Conversely
`initialFailoverVersion` must be **unique** per cluster
(1 for cluster-a, 2 for cluster-b), since it is the stamp
that attributes a conflicting history to a cluster, and
`masterClusterName` must name the cluster itself — see
[Temporal XDC bootstrap constraints](project_xdc_bootstrap.md).

**How to apply:** before adding a Temporal value, decide
which of the two files it belongs in. If in doubt it
belongs in the shared one. Never duplicate a value into
both per-cluster files — that is how the two sides drift
apart silently. A routing manifest that has to differ
between the clusters is a signal to question the
requirement before reaching for an overlay mechanism.
