---
name: Global namespace deletion is per-cluster
description: >-
  Deleting a replicated namespace is a local operation on each
  cluster, unlike the metadata updates that replicate
type: project
---

# Global namespace deletion is per-cluster

Namespace *metadata updates* replicate across an XDC group;
namespace *deletion* does not. Removing a global namespace
from the pair therefore means deleting it on cluster-a **and**
on cluster-b. A delete on one side leaves the peer holding a
replica, and the peer's replica is enough to make
`temporal operator namespace list` still show it.

Two rules govern whether a given side accepts the delete:

- A namespace that is **passive** on the addressed cluster is
  refused: `namespace X is passive in current cluster
  cluster-b: remove cluster cluster-b from cluster list or
  make namespace active in this cluster and retry`.
- A namespace whose `ReplicationConfig.Clusters` does **not**
  contain the addressed cluster is an orphaned local row, and
  deletes without any promotion.

Promoting the peer to clear the passive check is a trap: the
promotion is a metadata update, so it replicates back and
re-registers the namespace on the side just cleaned. Two
clusters can be bounced back and forth indefinitely this way.
Shrinking `--cluster` to a single name is the move that stops
replication, because the replication targets are read from the
namespace's own cluster list.

**Why:** cleaning up a throwaway global namespace looks like a
one-command operation and is not. The failure is silent — the
namespace reappears on a side already cleaned, which reads as
a deletion that did not take.

**How to apply:** for a throwaway namespace, shrink the
cluster list to the peer's name on one side first, which
orphans the local row and stops replication, then delete on
each cluster. Verify with
`temporal operator namespace list` against **both**
`{{.CLUSTER_A_ADDRESS}}` and `{{.CLUSTER_B_ADDRESS}}`; a
single-cluster check cannot see the leftover replica. Never
re-add the peer to the cluster list while cleaning up.
