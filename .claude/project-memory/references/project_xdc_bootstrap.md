---
name: Temporal XDC bootstrap constraints
description: >-
  Startup and ordering constraints that govern how the two
  Temporal clusters are configured and peered
type: project
---

# Temporal XDC bootstrap constraints

Three constraints in Temporal's XDC bootstrap path shape
how this project is configured. All three are load-bearing;
each one, if broken, produces a failure that looks unrelated
to its cause.

**Each cluster names itself in `masterClusterName`.**
`cluster.NewMetadata` panics with `Master cluster is not
specified in cluster info` unless `masterClusterName` is
present in the cluster information the server loads, and a
server loads that information from its *own* database while
explicitly ignoring remote entries found in static config
(`ApplyClusterMetadataConfigProvider` logs "All remote
cluster settings under ClusterMetadata.ClusterInformation
config will be ignored"). Before peering has happened, a
cluster therefore knows only itself. Temporal's own XDC
sample configs (`config/development-cluster-{a,b,c}.yaml`)
each set `masterClusterName` to that cluster's own name, and
`GetMasterClusterName()` has no callers in the server, so the
value is startup-validated and otherwise inert.

**A freshly registered peer is not immediately a valid
`--cluster` argument.** The frontend validates namespace
cluster names against an in-memory copy of the cluster
metadata refreshed every
`system.clusterMetadataRefreshInterval` (1 minute by
default), so `namespace create --global` right after
`cluster upsert` fails with `Invalid cluster name`.
`temporal operator cluster list` reads the database
directly and cannot probe that cache.

**`cluster upsert` needs the peer's NodePort already
programmed.** kube-proxy programs a NodePort
asynchronously, so an upsert issued straight after the
replication Service is created fails with `connection
refused` on the peer address.

**Why:** these are the three failures a from-scratch
`task up` hits, and none of them is diagnosable from its
error message alone. The first is a configuration
constraint; the other two are convergence windows, which
is why the deployment gates and retries rather than
assuming ordering.

**How to apply:** keep `masterClusterName` bound to the
cluster's own name through the substituted `${cluster_name}`
variable. Do not remove the readiness gate
before `xdc-connect`, the retry around `namespace-create`,
the peer-visibility wait that closes `namespace-create`, or
the peer wait in `failover` — and do not replace any of them
with a fixed sleep. Namespace metadata itself also replicates
asynchronously, so both a creation and a failover look
divergent for a few seconds before the two sides converge —
that is the mechanism working, not a fault. Every one of
those gates is bounded at 60s with a 2s interval, and the
two namespace-metadata waits report the lagging side and let
the pipeline continue, because the write they follow has
already succeeded.

A peer that answers and a peer that is down are distinct
outcomes for the `failover` wait: three consecutive
unreachable probes end it successfully, since a cluster that
is down converges only once it returns, while any answer
resets that count so a blip cannot cut a planned failover
short. `task status` follows the same principle — an
unreachable cluster is reported as a status line, both sides
are always described, and the task succeeds as long as one
side answers, which keeps it usable during an outage and safe
to call at the end of `failover`. See also [Shared vs
per-cluster configuration split](project_config_split.md).
