---
name: Both clusters are created and deleted in parallel
description: >-
  `task up` and `task down` act on the two clusters
  concurrently through Task's deps, the shared network's
  creation being safe to call from both chains
type: project
---

# Both clusters are created and deleted in parallel

`task up` calls `clusters-create`, whose only content is
`deps: [a:create, b:create]`. Task runs deps concurrently, so
the two `create` chains — kind, network attach, Flux install,
Flux bootstrap, Flux reconciliation — overlap. `task down`
calls `clusters-delete`, the same shape built from
`deps: [a:delete, b:delete]`.

**Why:** the two clusters are independent until `xdc-ready`.
Nothing in one cluster's creation reads anything from the
other: peering, namespace creation and failover are the only
cross-cluster operations, and they all come later. The
wall-clock cost of `task up` is dominated by the two Flux
reconciliations, which overlap this way.

The one shared resource is the container network, and
`net-ensure`, the step of the `create` chain that provides
it, is safe to call from both at once. Its `status:` guard
and its `network create` are two steps, so both callers can
find the network missing and both go on to create it; the
create falls back to an existence check, a network that
exists being the end state asked for. `clusters-create` is
therefore sound on its own, as is any other parallel path.

`task up` calls `a:net-ensure` before `clusters-create`
anyway, the same way `up-dev` does before starting the
registry. On that path it is about the output rather than
correctness: the network being there already, both
concurrent copies no-op on their `status:` guard and no
refused create is reported.

Deletion needs no such step up front: `kind delete cluster`
removes only its own cluster's node containers, and the
network is removed after `clusters-delete` by `net-delete`.

**How to apply:** `net-ensure` stays part of the per-cluster
`create` chain in `taskfiles/cluster.yml`, so deploying a
single cluster on its own still works. Everything after
creation — `xdc-ready`, `xdc-connect`, `namespace-create`,
`demo-up`, `info` — is genuinely ordered and stays serial in
`cmds`, and so does the rest of `down`: `deps` complete
before their caller moves on, so `demo-down-best-effort`
still runs first and `registry-down` still precedes
`net-delete`.
