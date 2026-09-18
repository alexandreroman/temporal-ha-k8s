---
name: Single node per cluster with a pinned XDC address
description: >-
  Each kind cluster is one node, joined to a shared container
  network at a chosen address for replication
type: project
---

# Single node per cluster with a pinned XDC address

Each kind cluster is a **single node**. With no worker
declared, kind removes the control-plane `NoSchedule` taint,
so the whole stack schedules there. Both clusters share a
dedicated container network — `temporal-xdc` on subnet
`10.99.0.0/24` for a single stack on a machine — and each node
is given an explicitly chosen address by
`task <cluster>:net-attach`: host part `.101` for cluster-a and
`.111` for cluster-b, whatever the subnet.

**Why the pinned address:** each Temporal cluster must be
configured with a *stable* address for its peer, and kind
cannot pin node IPs. Discovering the peer at deploy time and
templating it in would make the configuration
non-declarative; pinning keeps the peer endpoint a constant
readable straight out of the root `Taskfile.yml`. The
alternatives were worse: pods cannot resolve container names
(kind's CoreDNS does not forward to the runtime's embedded
DNS), and reaching the host through the bridge gateway is not
portable across Docker Desktop and Podman.

**Why one node:** the whole stack requests well under a core,
so extra nodes bought nothing, and one node per cluster keeps
the attach step a single command with no taint reasoning to
carry. The cost is that the control-plane shares a node with
the workload — acceptable here, and a deliberate departure
from the usual rule never to place workloads on a
control-plane.

Attachment happens **after** cluster creation, so the node
has already registered with its address on kind's own network
and the extra interface does not change the node IP
Kubernetes knows about. kube-proxy matches NodePorts on any
local address, so it picks the interface up without a
restart.

**How to apply:** `XDC_NETWORK`, `XDC_SUBNET`,
`CLUSTER_A_XDC_IP` and `CLUSTER_B_XDC_IP` in the root
`Taskfile.yml` are the single source of truth — the two
addresses are passed in as `XDC_IP` and used both to attach the
node and to register the peer. All four are per workspace, the
subnet included, since a container runtime refuses a network
overlapping an existing subnet; see [Per-workspace isolation of
everything the host sees](project_per_workspace_isolation.md).

Adding worker nodes would mean attaching every one of them,
since a pod could then land on a node with no route to the
peer, and would re-taint the control-plane.
