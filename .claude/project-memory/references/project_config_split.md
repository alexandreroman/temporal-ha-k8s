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

- **Everything under `deploy/`** is the OCI artifact, and
  both clusters pull the same one. It is therefore
  byte-identical on the two sides, which covers all the
  values the XDC group must agree on: `numHistoryShards`,
  `failoverVersionIncrement`, `enableGlobalNamespace`, the
  persistence layout, the dynamic config, the resource
  requests, the CNPG `Cluster`, and the routing manifests.
- **`bootstrap/fluxcd/cluster-{a,b}/cluster-config.yaml`**
  is the only per-cluster configuration: a `cluster-config`
  ConfigMap holding `cluster_name` and
  `initial_failover_version`. The `temporal` Kustomization
  reads it through `postBuild.substituteFrom`, which
  substitutes `${cluster_name}` and
  `${initial_failover_version}` into the HelmRelease
  values — filling `currentClusterName`,
  `masterClusterName` and the cluster's single
  `clusterInformation` entry.
- **`taskfiles/cluster.yml`** is one deployment procedure,
  included twice with different vars.

Both routes match any authority, so the routing manifests
carry nothing cluster-specific.

**Why:** several of these values are not merely tidy to
share, they are correctness constraints. `temporal operator
cluster upsert` refuses a peer whose `numHistoryShards`
differs, because replication streams are sharded on it.
`failoverVersionIncrement` must be identical and strictly
greater than every `initialFailoverVersion`, or
failover-version arithmetic diverges and divergent histories
can no longer be resolved deterministically. Conversely
`initialFailoverVersion` must be **unique** per cluster
(1 for cluster-a, 2 for cluster-b), since it is the stamp
that attributes a conflicting history to a cluster, and
`masterClusterName` must name the cluster itself — see
[Temporal XDC bootstrap constraints](project_xdc_bootstrap.md).
Because both clusters pull one artifact, the "must be
identical" half of that list is a property of the deployment
rather than something reviewers have to check.

**How to apply:** a new Temporal value belongs in the
artifact unless it is part of a cluster's identity, in which
case it becomes a third ConfigMap key and a third
substituted variable. Two variables is the whole per-cluster
surface — adding a third is a decision, not a detail. Flux
substitutes in **strict mode**: an unresolved `${...}` fails
the entire `temporal` layer, so a literal `${...}` that must
reach a downstream tool has to be written `$${...}`. A
routing manifest that has to differ between the clusters is
a signal to question the requirement before reaching for an
overlay mechanism.
